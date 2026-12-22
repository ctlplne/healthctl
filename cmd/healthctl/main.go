package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ctlplne/healthctl/internal/buildinfo"
	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/ehr"
	"github.com/ctlplne/healthctl/internal/provider"
	"github.com/ctlplne/healthctl/internal/server"
	"github.com/ctlplne/healthctl/internal/store"
	"golang.org/x/text/language"
)

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(buildinfo.AppVersion())
		return
	}
	if len(os.Args) == 2 && (os.Args[1] == "healthcheck" || os.Args[1] == "livecheck") {
		if !healthcheck(os.Args[1] == "livecheck") {
			os.Exit(1)
		}
		return
	}
	logger := log.New(os.Stderr, "healthctl ", log.LstdFlags|log.LUTC)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) == 2 && os.Args[1] == "hospital-entrance" {
		if err := serveEntrance(ctx); err != nil {
			logger.Fatal("hospital HTTPS entry unavailable")
		}
		return
	}
	// Secrets can arrive as files (Compose secrets) instead of environment
	// variables, so they don't appear in the container's configuration.
	// An explicitly set variable wins, so maintenance runs keep working.
	if password, ok := secretFile("PGPASSWORD"); ok && os.Getenv("PGPASSWORD") == "" {
		os.Setenv("PGPASSWORD", password)
	}
	rawKey := os.Getenv("CLINICAL_DATA_KEY")
	if rawKey == "" {
		rawKey, _ = secretFile("CLINICAL_DATA_KEY")
	}
	key, err := base64.StdEncoding.DecodeString(rawKey)
	if err != nil || len(key) != 32 {
		logger.Fatal("invalid installation data key")
	}
	if len(os.Args) == 2 && os.Args[1] == "check-rollback-scope" {
		scan, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		if store.CheckRollbackScope(scan, os.Getenv("DATABASE_URL"), key) != nil {
			logger.Fatal("cannot clear specialist history check, keep access closed and use isolated forward recovery")
		}
		fmt.Println("rollback-scope-v1-ok")
		return
	}
	open, cancel := context.WithTimeout(ctx, 20*time.Second)
	db, err := store.Open(open, os.Getenv("DATABASE_URL"), key)
	cancel()
	if err == store.ErrIncompatibleSchema {
		logger.Fatal("incompatible database history, use the matching verified build or recover an intact snapshot in isolation")
	}
	if err != nil {
		logger.Fatal("database initialization or installation key verification failed")
	}
	defer db.DB.Close()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "prepare-restore":
			if err = db.MarkRestore(ctx); err != nil {
				logger.Fatal("stop every replica and verify the restored database before preparing recovery")
			}
			return
		case "check-key":
			return
		case "recover-owner", "rotate-key":
			secret, readErr := io.ReadAll(io.LimitReader(os.Stdin, 256))
			if readErr != nil {
				logger.Fatal("could not read maintenance input")
			}
			secret = bytes.TrimSuffix(secret, []byte("\n"))
			if os.Args[1] == "rotate-key" {
				var next []byte
				next, err = base64.StdEncoding.DecodeString(string(secret))
				if err == nil {
					err = db.Rotate(ctx, next)
				}
			} else {
				err = db.RecoverOwner(ctx, secret)
			}
			if err != nil {
				logger.Fatal("maintenance failed: ", err)
			}
			logger.Print("event=maintenance_completed")
			return
		default:
			logger.Fatal("unknown operation")
		}
	}
	runtimeLock, err := db.HoldRuntime(ctx)
	if err != nil {
		logger.Fatal("cannot start during maintenance")
	}
	defer runtimeLock.Close()
	review, err := db.CheckRestore(ctx)
	if err != nil {
		logger.Fatal("could not verify installation recovery state")
	}
	if err = db.RecoverPending(ctx); err != nil {
		logger.Fatal("encounter recovery failed")
	}
	origin := os.Getenv("CLINICAL_PUBLIC_ORIGIN")
	secure := os.Getenv("CLINICAL_SECURE_COOKIE") == "true"
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !secure {
			logger.Fatal("public origin requires an HTTPS origin and secure cookies")
		}
	}
	locale, err := language.Parse(env("CLINICAL_LOCALE", "en"))
	base, _ := locale.Base()
	if err != nil || base.String() != "en" {
		logger.Fatal("CLINICAL_LOCALE must be an English locale, such as en-US or en-IN")
	}
	units := env("CLINICAL_UNITS", "as-reported")
	switch units {
	case "as-reported", "metric", "us-customary":
	default:
		logger.Fatal("CLINICAL_UNITS must be as-reported, metric or us-customary")
	}
	portal, err := server.NewEHRIntegration(ehr.Config{
		Name: os.Getenv("CLINICAL_EHR_NAME"), FHIRBase: os.Getenv("CLINICAL_EHR_FHIR_BASE"),
		AuthorizationEndpoint: os.Getenv("CLINICAL_EHR_AUTHORIZE_URL"), TokenEndpoint: os.Getenv("CLINICAL_EHR_TOKEN_URL"),
		ClientID: os.Getenv("CLINICAL_EHR_CLIENT_ID"), RedirectURI: os.Getenv("CLINICAL_EHR_REDIRECT_URI"),
		AuthorizationIssuer: os.Getenv("CLINICAL_EHR_AUTH_ISSUER"),
	})
	if err != nil {
		logger.Fatal("invalid health portal configuration: ", err)
	}
	models := provider.New()
	var plan *server.ChatGPTIntegration
	routingMode, routeFile := os.Getenv("HEALTHCTL_ROUTING_MODE"), os.Getenv("HEALTHCTL_ROUTING_FILE")
	digest, region := os.Getenv("HEALTHCTL_ROUTING_SHA256"), os.Getenv("HEALTHCTL_ROUTING_REGION")
	if origin == "" && !secure && routingMode == "" && routeFile == "" && digest == "" && region == "" {
		plan = server.NewChatGPTIntegration(db)
		models = provider.NewWithChatGPT(plan.Token)
	}
	models.ConfigureRequestLimits(db.ReserveModelRequest)
	models.ConfigureRouting(routingMode, routeFile, digest, region)
	if err := server.ValidateRegion(os.Getenv("CLINICAL_EMERGENCY_CONTACT"), os.Getenv("CLINICAL_CARE_DESTINATION")); err != nil {
		logger.Fatal(err)
	}
	logger.Printf("event=regional_settings locale=%s units=%s emergency_contact_set=%t", locale.String(), units, os.Getenv("CLINICAL_EMERGENCY_CONTACT") != "")
	retention := 0
	if v := os.Getenv("CLINICAL_PATIENT_RETENTION_DAYS"); v != "" {
		if retention, err = strconv.Atoi(v); err != nil || retention < 0 || retention > 36500 {
			logger.Fatal("CLINICAL_PATIENT_RETENTION_DAYS must be a whole number of days, or empty to keep records")
		}
	}
	app := &server.Server{DesktopArchive: os.Getenv("HEALTHCTL_DESKTOP_CONTROL") != "" || os.Getenv("HEALTHCTL_DESKTOP_ARCHIVE") == "manual-v1", Lifetime: ctx, Store: db, Models: models, ChatGPT: plan, EHR: portal, Name: env("CLINICAL_DISPLAY_NAME", "healthctl"), Emergency: os.Getenv("CLINICAL_EMERGENCY_CONTACT"), ClinicMode: os.Getenv("CLINICAL_CLINIC_MODE") == "on", ClinicName: strings.TrimSpace(os.Getenv("CLINICAL_CLINIC_NAME")), ClinicContact: strings.TrimSpace(os.Getenv("CLINICAL_CLINIC_CONTACT")), RetentionDays: retention, Scope: clinical.ScopeSettings{Children: os.Getenv("CLINICAL_SCOPE_CHILDREN") == "on", Pregnancy: os.Getenv("CLINICAL_SCOPE_PREGNANCY") == "on"}, Locale: locale.String(), Units: units, CareDestination: os.Getenv("CLINICAL_CARE_DESTINATION"), Assets: env("CLINICAL_ASSETS", "web/dist"), PublicOrigin: origin, Secure: secure, Logger: logger}
	app.ReviewPending.Store(review)
	if err = app.ConfigureIdentity(os.Getenv("HEALTHCTL_IDENTITY_FILE")); err != nil {
		logger.Fatal("identity configuration invalid. Check the mounted settings and HTTPS clinic origin.")
	}
	cfg, err := siteTLS(true)
	if err != nil {
		logger.Fatal(badTLS)
	}
	cleanup, err := setupFile(ctx, app, logger)
	if err != nil {
		logger.Fatal("cannot prepare a private setup code. Check the secret file or temporary directory.")
	}
	defer cleanup()
	if cfg != nil {
		app.CertificateExpiry = cfg.Certificates[0].Leaf.NotAfter
	}
	httpd := &http.Server{TLSConfig: cfg, Addr: env("CLINICAL_LISTEN", "127.0.0.1:8437"), Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: provider.PlanClinicalDeadline + 30*time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 16384}
	go func() {
		<-ctx.Done()
		deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		httpd.Shutdown(deadline)
	}()
	// Patient records past the retention period are removed at startup and
	// then hourly. Closed request metadata expires independently after 30 days.
	go func() {
		tick := time.NewTicker(time.Hour)
		defer tick.Stop()
		for {
			if app.ReviewPending.Load() {
				logger.Print("event=restore_review_pending")
			} else if n, err := app.SweepRetention(ctx); err != nil {
				logger.Print("event=retention_sweep_failed")
			} else if n > 0 {
				logger.Printf("event=retention_sweep removed=%d", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	logger.Print("event=server_ready")
	if folder := os.Getenv("HEALTHCTL_DESKTOP_CONTROL"); folder != "" {
		err = desktopServe(ctx, stop, httpd, folder)
	} else if cfg == nil {
		err = httpd.ListenAndServe()
	} else {
		err = httpd.ListenAndServeTLS("", "")
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatal("server stopped unexpectedly")
	}
}

// secretFile reads NAME_FILE when it is set. The value is trimmed of a final
// newline only.
func secretFile(name string) (string, bool) {
	path := os.Getenv(name + "_FILE")
	if path == "" {
		return "", false
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 4096 {
		return "", false
	}
	return strings.TrimRight(string(b), "\r\n"), true
}

// healthURL is the readiness address for the configured listen address. An
// all-interfaces address is checked on this machine's loopback address.
func healthURL(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		host, port = "", "8437"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/readyz"
}
