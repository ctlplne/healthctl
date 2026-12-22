// healthctl-local manages only native workspaces created by this launcher.
// Each invocation performs one operation, with secrets supplied on stdin.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const host = "127.0.0.1"
const marker = "healthctl-native-1"

var workspaceName = regexp.MustCompile("^native-[a-f0-9]{32}$")
var unavailable = errors.New("The private workspace could not start. Check free space and stop any previous copy. Existing data is kept.")
var invalid = errors.New("Choose a native healthctl workspace created by this app.")
var busy = errors.New("Another desktop operation is running. Try again when it finishes.")
var resources string

type workspace struct {
	root          string
	Web, Postgres int
}

func random(n int) []byte {
	value := make([]byte, n)
	if _, err := rand.Read(value); err != nil {
		panic("random source unavailable")
	}
	return value
}
func safeFolder(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && (runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0)
}
func port() (int, error) {
	l, err := net.Listen("tcp4", host+":0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
func read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
func replace(path string, value []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(value); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func openWorkspace(root, name string) (*workspace, error) {
	w := &workspace{root: filepath.Join(root, name)}
	if !workspaceName.MatchString(name) || !safeFolder(w.root) || read(w.path("format")) != marker {
		return nil, invalid
	}
	if json.Unmarshal([]byte(read(w.path("ports"))), w) != nil || w.Web < 1024 || w.Web > 65535 || w.Postgres < 1024 || w.Postgres > 65535 || w.Web == w.Postgres {
		return nil, invalid
	}
	return w, nil
}
func (w *workspace) path(key string) string { return filepath.Join(w.root, key) }
func (w *workspace) address() string        { return net.JoinHostPort(host, strconv.Itoa(w.Web)) }
func (w *workspace) url() string            { return "http://" + w.address() + "/" }
func (w *workspace) command(bin string, args ...string) *exec.Cmd {
	name := bin
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(resources, "pgsql", "bin", name)
	if bin == "healthctl" {
		path = filepath.Join(resources, name)
	}
	c := exec.Command(path, args...)
	c.Dir = w.root
	c.Env = []string{"LANG=C", "LC_ALL=C", "PATH=" + filepath.Dir(path) + string(os.PathListSeparator) + systemPath(),
		"PGHOST=" + host, "PGPORT=" + strconv.Itoa(w.Postgres), "PGDATABASE=clinicalhistory", "PGUSER=clinicalhistory", "PGSSLMODE=disable", "PGCONNECT_TIMEOUT=4"}
	for _, key := range []string{"SystemRoot", "TMPDIR", "TEMP", "TMP"} {
		if val := os.Getenv(key); val != "" {
			c.Env = append(c.Env, key+"="+val)
		}
	}
	if bin == "healthctl" {
		c.Env = append(c.Env, "PGPASSWORD_FILE="+w.path("dbkey"), "CLINICAL_LISTEN="+w.address(), "CLINICAL_ASSETS="+filepath.Join(resources, "ui"),
			"CLINICAL_DATA_KEY_FILE="+w.path("datakey"), "HEALTHCTL_DESKTOP_CONTROL="+w.root)
		if read(w.path("platform")) != "" {
			c.Env = append(c.Env, "OPENAI_API_KEY_FILE="+w.path("platform"))
		}
	} else if bin != "pg_ctl" && bin != "initdb" {
		c.Env = append(c.Env, "PGPASSFILE="+w.path("pgpass"))
	}
	return c
}
func systemPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("SystemRoot"), "System32")
	}
	return "/usr/bin:/bin"
}
func (w *workspace) database(args ...string) error {
	cmd := w.command("pg_ctl", append([]string{"-D", w.path("data"), "-w", "-t", "40"}, args...)...)
	if cmd.Run() != nil {
		return unavailable
	}
	return nil
}
func (w *workspace) dbStart() error {
	if w.database("status") == nil {
		return nil
	}
	return w.database("start", "-l", os.DevNull)
}
func (w *workspace) dbStop() error {
	if w.database("status") != nil {
		if _, err := os.Stat(w.path("data/postmaster.pid")); !os.IsNotExist(err) {
			return unavailable
		}
		return nil
	}
	return w.database("stop", "-m", "fast")
}
func (w *workspace) initialize() error {
	web, err := port()
	if err != nil {
		return unavailable
	}
	w.Web = web
	for w.Postgres == 0 || w.Web == w.Postgres {
		w.Postgres, err = port()
		if err != nil {
			return unavailable
		}
	}
	ports, _ := json.Marshal(w)
	password := hex.EncodeToString(random(32))
	for name, data := range map[string]string{"ports": string(ports), "format": marker, "dbkey": password, "pgpass": host + ":" + strconv.Itoa(w.Postgres) + ":*:clinicalhistory:" + password + "\n", "datakey": base64.StdEncoding.EncodeToString(random(32))} {
		if replace(w.path(name), []byte(data)) != nil {
			return unavailable
		}
	}
	if w.command("initdb", "-D", w.path("data"), "-U", "clinicalhistory", "--encoding=UTF8", "--locale=C", "--auth=scram-sha-256", "--pwfile="+w.path("dbkey"), "--no-instructions").Run() != nil {
		return errors.New("Could not initialize the bundled PostgreSQL database. Check available storage and reinstall the app if files are missing.")
	}
	conf := fmt.Sprintf("listen_addresses = '127.0.0.1'\nport = %d\nunix_socket_directories = ''\nlog_statement = 'none'\nlog_min_error_statement = 'panic'\n", w.Postgres)
	if replace(w.path("data/postgresql.auto.conf"), []byte(conf)) != nil || w.dbStart() != nil {
		return unavailable
	}
	if w.command("createdb", "--maintenance-db=postgres", "clinicalhistory").Run() != nil {
		return unavailable
	}
	return nil
}
func (w *workspace) ready() bool {
	if read(w.path("listening")) != w.address() {
		return false
	}
	c := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(w.url() + "readyz")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 10))
	return err == nil && res.StatusCode == 200 && string(b) == "ready\n"
}
func (w *workspace) start() error {
	if w.ready() {
		return nil
	}
	if w.dbStart() != nil {
		return unavailable
	}
	if err := replace(w.path("requested"), []byte(hex.EncodeToString(random(16)))); err != nil {
		return unavailable
	}
	_ = os.Remove(w.path("listening"))
	cmd := w.command("healthctl")
	detached(cmd)
	if cmd.Start() != nil {
		return unavailable
	}
	completed := make(chan struct{})
	go func() { _ = cmd.Wait(); close(completed) }()
	for i := 0; i < 320; i++ {
		select {
		case <-completed:
			return unavailable
		case <-time.After(125 * time.Millisecond):
			if w.ready() {
				return nil
			}
		}
	}
	_ = os.Remove(w.path("requested"))
	return unavailable
}
func (w *workspace) stopApp() error {
	if err := os.Remove(w.path("requested")); err != nil && !os.IsNotExist(err) {
		return unavailable
	}
	for i := 0; i < 128; i++ {
		if _, err := os.Lstat(w.path("listening")); os.IsNotExist(err) {
			return nil
		}
		time.Sleep(125 * time.Millisecond)
	}
	return errors.New("The local service has not stopped. Close other copies and try again.")
}
func (w *workspace) stop() error {
	if err := w.stopApp(); err != nil {
		return err
	}
	return w.dbStop()
}
func secret() ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 1026))
	b = bytes.TrimSuffix(b, []byte("\n"))
	b = bytes.TrimSuffix(b, []byte("\r"))
	if err != nil || len(b) > 1024 || bytes.ContainsAny(b, "\r\n\x00") {
		return nil, errors.New("Check the password length.")
	}
	return b, nil
}
func control(root string, args []string) error {
	if len(args) < 1 || !filepath.IsAbs(root) {
		return invalid
	}
	action := args[0]
	if action == "preflight" {
		if len(args) != 1 {
			return invalid
		}
		text, err := setupCheck(root)
		if err == nil {
			fmt.Println(text)
		}
		return err
	}
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		if action != "start" && action != "restore" && action != "check-rollback" {
			return invalid
		}
		if os.MkdirAll(root, 0700) != nil || replace(filepath.Join(root, "format"), []byte(marker)) != nil {
			return invalid
		}
	}
	if !safeFolder(root) || read(filepath.Join(root, "format")) != marker {
		return invalid
	}
	guard, err := lock(root + ".lock")
	if err != nil {
		return busy
	}
	defer guard.Close()
	active := filepath.Join(root, "active")
	var old *workspace
	if _, err = os.Stat(active); err == nil {
		if old, err = openWorkspace(root, read(active)); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return invalid
	}
	if action == "uninstall" {
		entries, err := os.ReadDir(root)
		if err != nil {
			return invalid
		}
		for _, entry := range entries {
			if entry.Name() == "active" || entry.Name() == "format" {
				continue
			}
			w, err := openWorkspace(root, entry.Name())
			if err != nil {
				return invalid
			}
			if err = w.stop(); err != nil {
				return err
			}
		}
		return os.RemoveAll(root)
	}
	var revision string
	switch action {
	case "start", "restore", "update", "check-rollback", "platform-key", "reset-password":
		if err = checkBundle(resources); err != nil {
			return err
		}
		revision, err = packagedRevision()
		if err != nil {
			return err
		}
		if old != nil && action != "restore" && action != "update" && action != "check-rollback" && !old.sameBuild(revision) {
			return updateNeeded
		}
	}
	if action == "check-rollback" {
		if len(args) != 2 || !filepath.IsAbs(args[1]) {
			return invalid
		}
		if err := reviewArchive(root, args[1]); err != nil {
			return err
		}
		fmt.Println("No saved specialist permissions were found. Use only the verified matching build and this exact backup. Review later changes and access separately.")
		return nil
	}
	var updatePass []byte
	if action == "update" {
		if len(args) != 2 || old == nil {
			return invalid
		}
		if old.sameBuild(revision) {
			return errors.New("This workspace already uses this build. Open the journal to continue.")
		}
		if strings.TrimSpace(read(old.path("data/PG_VERSION"))) != "16" {
			return errors.New("Update requires a PostgreSQL 16 workspace. Keep earlier copies closed and recover a compatible backup separately.")
		}
		if err = checkDestination(root, args[1]); err != nil {
			return err
		}
		updatePass, err = passphrase()
		if err != nil {
			return err
		}
		defer clear(updatePass)
	}
	if action == "update" || action == "restore" || (action == "start" && old == nil) {
		if availableBytes(root) < 1<<30 {
			return errors.New("Make at least 1 GiB available before setting up the workspace. Large backups need more space.")
		}
		name := "native-" + hex.EncodeToString(random(16))
		w := &workspace{root: filepath.Join(root, name)}
		if os.Mkdir(w.root, 0700) != nil {
			return unavailable
		}
		selected := false
		defer func() {
			if !selected && w.stop() == nil {
				os.RemoveAll(w.root)
			}
		}()
		if err = w.initialize(); err != nil {
			return err
		}
		if err = replace(w.path("revision"), []byte(revision)); err != nil {
			return unavailable
		}
		if action == "update" {
			if err = w.updateFrom(old, args[1], updatePass); err != nil {
				return err
			}
		}
		if action == "restore" {
			if len(args) != 2 {
				return invalid
			}
			if err = w.restore(args[1]); err != nil {
				return err
			}
		}
		if err = w.start(); err != nil {
			return err
		}
		if old != nil && action != "update" {
			if err = old.stop(); err != nil {
				return err
			}
		}
		if replace(active, []byte(name)) != nil {
			return unavailable
		}
		selected = true
		fmt.Println(w.url())
		return nil
	}
	if old == nil {
		return invalid
	}
	switch action {
	case "start":
		if err = old.start(); err != nil {
			return err
		}
		fmt.Println(old.url())
		return nil
	case "stop":
		return old.stop()
	case "delete":
		if err = old.stop(); err != nil {
			return err
		}
		if err = os.Remove(active); err != nil {
			return err
		}
		return os.RemoveAll(old.root)
	case "backup":
		if len(args) != 2 {
			return invalid
		}
		return old.backup(args[1])
	case "logs":
		if len(args) != 2 {
			return invalid
		}
		out, err := os.OpenFile(args[1], os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return errors.New("Choose a new diagnostics filename.")
		}
		defer out.Close()
		return json.NewEncoder(out).Encode(map[string]any{"format": marker, "platform": runtime.GOOS, "architecture": runtime.GOARCH, "ready": old.ready(), "freeGiBOrMore": availableBytes(root) >= 1<<30})
	case "platform-key", "reset-password":
		input, err := secret()
		if err != nil {
			return err
		}
		defer clear(input)
		if action == "platform-key" && len(input) > 0 && !regexp.MustCompile("^sk-[a-zA-Z0-9_-]{12,512}$").Match(input) {
			return errors.New("Check the platform key format.")
		}
		if action == "reset-password" && (len(input) < 12 || len(input) > 72) {
			return errors.New("Use 12 to 72 bytes for the owner password.")
		}
		if old.dbStart() != nil || old.stopApp() != nil {
			return unavailable
		}
		if action == "platform-key" {
			err = replace(old.path("platform"), input)
		} else {
			c := old.command("healthctl", "recover-owner")
			c.Stdin = bytes.NewReader(input)
			err = c.Run()
		}
		if old.start() != nil || err != nil {
			return unavailable
		}
		return nil
	}
	return invalid
}
func main() {
	dir, err := os.UserConfigDir()
	// Database files must never enter a roaming Windows profile.
	if runtime.GOOS == "windows" {
		dir = os.Getenv("LOCALAPPDATA")
		if !filepath.IsAbs(dir) || filepath.VolumeName(dir) == "" || strings.HasPrefix(dir, `\\`) {
			err = invalid
		}
	}
	here, exeErr := os.Executable()
	if err != nil || exeErr != nil {
		fmt.Fprintln(os.Stderr, invalid)
		os.Exit(1)
	}
	resources = filepath.Dir(here)
	root := filepath.Join(dir, "healthctl-native-preview")
	if isolated := os.Getenv("HEALTHCTL_DESKTOP_STATE"); isolated != "" {
		root = filepath.Clean(isolated)
	}
	if err = control(root, os.Args[1:]); err != nil {
		var pathError *os.PathError
		if errors.As(err, &pathError) || strings.Contains(err.Error(), root) {
			err = unavailable
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Check an authenticated snapshot with the replacement program, never the
// selected workspace. Do not migrate, launch HTTP, change selectors or return
// any record-level findings. A failed cleanup cannot report clearance.
func reviewArchive(root, path string) (err error) {
	if availableBytes(root) < 1<<30 {
		return errors.New("Make at least 1 GiB available before checking this backup. Large backups need more space.")
	}
	pass, err := passphrase()
	if err != nil {
		return err
	}
	defer clear(pass)
	w := &workspace{root: filepath.Join(root, "native-"+hex.EncodeToString(random(16)))}
	if os.Mkdir(w.root, 0700) != nil {
		return unavailable
	}
	defer func() {
		if w.stop() != nil || os.RemoveAll(w.root) != nil {
			err = errors.New("Temporary copy could not be removed. Keep access closed and resolve storage or service errors before retrying.")
		}
	}()
	if err = w.initialize(); err != nil {
		return err
	}
	if err = w.importBackup(path, pass); err != nil {
		return errors.New("Cannot check this backup. Verify the passphrase, archive and storage. Keep earlier copies closed.")
	}
	proof, err := w.command("healthctl", "check-rollback-scope").Output()
	if err != nil || strings.TrimSpace(string(proof)) != "rollback-scope-v1-ok" {
		return errors.New("Specialist permissions or incomplete checks prevent rollback. Keep earlier copies closed and use a verified newer build for separate recovery.")
	}
	return nil
}
