package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/buildinfo"
	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/provider"
)

type readinessCheck struct {
	Area     string `json:"area"`
	State    string `json:"state"`
	Scope    string `json:"scope"`
	Evidence string `json:"evidence"`
	Owner    string `json:"owner"`
	Action   string `json:"action"`
}

// This snapshot contains aggregates and fixed vocabulary only. No endpoint,
// identity, message, prompt, encounter or raw error is included.
func (s *Server) operations(w http.ResponseWriter, r *http.Request, owner int) error {
	role := callerOf(r.Context()).Role
	if owner != 1 || (role != roleOwner && role != roleOperator) {
		return errForbidden
	}
	ctx := r.Context()
	tx, err := s.Store.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var requests, retries, unknown, p50, p95, operations, priced int64
	var cost float64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(requests),0),COALESCE(sum(retries),0),
  count(*) FILTER(WHERE estimated_usd IS NULL OR NOT usage_complete),
  COALESCE(sum(estimated_usd),0), count(*), count(estimated_usd),
  COALESCE(percentile_disc(0.5) WITHIN GROUP(ORDER BY duration_ms),0),
  COALESCE(percentile_disc(0.95) WITHIN GROUP(ORDER BY duration_ms),0)
  FROM model_operations WHERE owner_id=1 AND occurred_at>=now()-interval '24 hours'`).Scan(&requests, &retries, &unknown, &cost, &operations, &priced, &p50, &p95); err != nil {
		return err
	}
	var failed, queued, running, age, uncertain, expiredJobs, missingLease, futureJobs int64
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE status='failed' AND finished_at BETWEEN now()-interval '24 hours' AND now()),
 count(*) FILTER(WHERE status='queued'),count(*) FILTER(WHERE status='running'),
 GREATEST(0,EXTRACT(epoch FROM now()-min(created_at) FILTER(WHERE status='queued'))::bigint),
 count(*) FILTER(WHERE status='failed' AND error='outcome_unknown' AND finished_at BETWEEN now()-interval '24 hours' AND now()),
 count(*) FILTER(WHERE status='running' AND lease_until<=now()),
 count(*) FILTER(WHERE status='running' AND lease_until IS NULL),
 count(*) FILTER(WHERE (status IN ('queued','running') AND created_at>now()) OR (status='failed' AND finished_at>now()))
 FROM model_jobs WHERE owner_id=1`).Scan(&failed, &queued, &running, &age, &uncertain, &expiredJobs, &missingLease, &futureJobs); err != nil {
		return err
	}
	backup, err := readBackupStatus(ctx, tx)
	if err != nil {
		return err
	}
	var packs, quarantine, expired, overdue, roles, unassigned int
	var saved []byte
	var selected provider.Config
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE status='active'),
 count(*) FILTER(WHERE status='quarantined'),
 count(*) FILTER(WHERE status='active' AND (manifest->'access'->>'until')<=to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD')),
 count(*) FILTER(WHERE status='active' AND (manifest->'access'->>'reviewUntil')<=to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD'))
 FROM evidence_versions WHERE owner_id=1`).Scan(&packs, &quarantine, &expired, &overdue); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, "SELECT provider FROM owners WHERE id=1").Scan(&saved); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM clinic_accounts WHERE owner_id=1 AND assignable_account(id,$1)", s.Identity != nil).Scan(&roles); err != nil {
		return err
	}
	if s.ClinicMode {
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM visit_documents d JOIN visits v ON d.encounter_id=v.encounter_id
        WHERE v.owner_id=1 AND d.is_recheck AND d.previous_id IS NULL
        AND NOT EXISTS(SELECT 1 FROM visit_documents successor WHERE successor.previous_id=d.id)
        AND (v.clinician_id IS NULL OR NOT assignable_account(v.clinician_id,$1) OR
        (v.clinician_id<>d.author AND v.clinician_id IS DISTINCT FROM d.recheck_recipient))`, s.Identity != nil).Scan(&unassigned); err != nil {
			return err
		}
	}
	if err = json.Unmarshal(saved, &selected); err != nil {
		return err
	}
	activity, err := taskObservations(ctx, tx)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	windows, err := s.Store.RequestWindows(ctx)
	if err != nil {
		return err
	}
	if err = s.audit(ctx, callerOf(ctx), "operations_snapshot", "", ""); err != nil {
		return err
	}
	stats := s.Store.DB.Stats()
	now := time.Now().UTC()
	checks := []readinessCheck{}
	add := func(area, state, scope, evidence, owner, action string) {
		checks = append(checks, readinessCheck{area, state, scope, evidence, owner, action})
	}
	add("Evaluation", "available", "Fictional practice", "Separate resettable workspace", "Operator", "Complete the fictional handoff and reset it.")
	add("Resources", "observed", "Application process", fmt.Sprintf("%s/%s, %d visible logical CPUs, %d available to Go. Host memory, disk and accelerator capacity require a host check.", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.GOMAXPROCS(0)), "Operator", "Run installation preflight on the host and review site sizing before adding load.")
	add("Storage", "observed", "Engineering", "Database online. Installation key opened at startup.", "Operator", "Verify the recovery kit and run an isolated restore.")
	state, detail, action := backup.readiness()
	if s.DesktopArchive {
		action = "Use Back up workspace in the launcher. Store the passphrase separately. Check a restore before relying on this copy."
		if state == "attention" && backup.State == "clock" {
			action = "Check the computer clock. " + action
		}
	}
	add("Backups", state, "Recovery", detail, "Operator", action)
	if !s.CertificateExpiry.IsZero() {
		state = "observed"
		if time.Until(s.CertificateExpiry) < 30*24*time.Hour {
			state = "attention"
		}
		add("TLS", state, "Direct HTTPS", "Expires "+s.CertificateExpiry.UTC().Format(time.RFC3339), "Operator", "Stage the new chain and key. Restart and verify trust.")
	} else if s.PublicOrigin != "" {
		add("TLS", "external", "Ingress", "Certificate is managed outside the app.", "Operator", "Check expiry and trust at the proxy.")
	}
	identity := "Local passwords"
	if s.Identity != nil {
		identity = "OIDC with mandatory MFA and directory provisioning"
		if s.Identity.saml != nil {
			identity = "SAML with mandatory MFA and directory provisioning"
		}
	}
	add("Identity", "configured", "Installation", identity, "Administrator", "Test sign-in and revoke a fictional account.")
	if s.ClinicMode {
		state = "observed"
		if unassigned > 0 {
			state = "attention"
		}
		add("Rechecks", state, "Clinic continuity", fmt.Sprintf("%d open rechecks without an eligible assigned clinician.", unassigned), "Clinic administrator", "Reconcile assignments with the original authors and their named recipients. Arrange a separate clinical review if the author has left. Recheck this count after reassignment.")
		add("Assignments", "observed", "Clinic", fmt.Sprintf("%d eligible staff accounts. %d days of configured retention (zero means no automatic deletion).", roles, s.RetentionDays), "Administrator", "Review the roster, retention and audit checkpoints.")
	}
	provider := "No provider selected"
	switch selected.Kind {
	case "demo":
		provider = "Fictional only"
	case "chatgpt":
		provider = "Personal subscription only"
	case "openai", "anthropic", "compatible":
		provider = "Remote configuration saved"
	}
	if route := s.Models.Routing(selected); route != nil {
		detail := "Only scripted practice is available. The deployment blocks model traffic or its routing file failed verification."
		if route.Expires != nil {
			detail = "Declared region " + route.Region + ". Expires " + route.Expires.UTC().Format(time.RFC3339) + "."
			if len(route.Tasks) == 0 {
				detail += " No grants for the saved configuration."
			} else {
				detail += " Allowed for saved configuration: " + strings.Join(route.Tasks, ", ") + "."
			}
		}
		add("Routing", route.State, "Site model traffic", detail, "Deployment owner", "Check the mounted policy digest, region, expiry and provider settings. Test with fictitious inputs and verify actual processing locations separately.")
	} else {
		add("Routing", "unmanaged", "Site model traffic", "No additional site routing policy configured.", "Deployment owner", "Use a restricted routing policy for a managed site. Verify each recipient and region.")
	}
	add("Model tasks", "unqualified", "Inference", provider, "Deployment owner", "Test the connection and review task results before approval.")
	load := s.jobRunner().load()
	queueState, queueAction := "observed", "Recheck demand after work finishes. A request can still be in progress on another server."
	switch {
	case futureJobs > 0:
		queueState, queueAction = "attention", "Check the database clock and restored timestamps. Queue ages and failure counts may be incomplete. Recheck after reconciliation."
	case expiredJobs+missingLease+uncertain > 0:
		queueState, queueAction = "attention", "Check worker health and saved histories. A provider may already have received the request. Check usage before any deliberate retry. Never resubmit automatically."
	case queued > 0 && load.Capacity == 0:
		queueState, queueAction = "attention", "No background workers are running here. Check the other replicas, worker startup and database availability. Recheck the oldest wait."
	case queued > 0 && load.Busy == load.Capacity:
		queueState, queueAction = "busy", "All local workers are occupied. Recheck the oldest wait and review provider latency before changing capacity."
	case failed > 0:
		queueState, queueAction = "attention", "Check task results, authorization and limits. Open the saved history before deciding whether to retry."
	}
	add("Job queue", queueState, "Main workspace", fmt.Sprintf("%d queued, %d running across servers. %d expired claims, %d missing deadlines, %d future timestamps. %d failed in 24 hours including %d lost claims with unknown outcome.", queued, running, expiredJobs, missingLease, futureJobs, failed, uncertain), "Operator", queueAction)
	for _, window := range windows {
		state, limit := "observed", "No local daily cap"
		if window.Limit != nil {
			limit = fmt.Sprintf("Daily limit %d", *window.Limit)
			if window.Reserved >= int64(*window.Limit) {
				state = "paused"
			}
		}
		if window.Review {
			state = "review required"
			limit += ". Requests suspended pending review"
		}
		add("Requests for "+window.Task, state, "Installation", fmt.Sprintf("%s · %d reserved since midnight UTC", limit, window.Reserved), "Installation owner", "Check today's usage and any restored reservations. Review this task's limit before retrying. Routing restrictions and provider limits still apply.")
	}
	if s.ReviewPending.Load() {
		add("Recovery", "blocked", "Restored installation", "Reconciliation is incomplete.", "Installation owner", "Check later deletions, account removals and limits before reopening.")
	}
	add("Engineering verification", "pending", "This installation", "Installation checks alone cannot verify the build or platform.", "Maintainer", "Compare the local inventory with the signed release and repeat upgrade, restore and failure tests.")
	add("Jurisdiction", "review required", "Real-world use", "Regional display settings cannot establish legal clearance.", "Privacy lead", "Record intended use and the jurisdiction-specific review outside this application. Repeat after any material change.")
	add("Integrations", "optional", "Portal and records", fmt.Sprintf("Portal configured: %t. No gateway acceptance recorded.", s.EHR != nil), "Integration lead", "Exercise the selected connector with a fictional record.")
	state = "review required"
	if overdue > 0 || expired > 0 {
		state = "attention"
	}
	add("Evidence", state, "Rights and freshness", fmt.Sprintf("%d marked active, %d quarantined, %d with expired access, %d overdue for review. Each expired or overdue version is withheld.", packs, quarantine, expired, overdue), "Content owner", "Check rights and review dates. Withdraw stale versions and stage approved replacements. Repeat a local lookup after review.")
	add("Consent", "review required", "Privacy", "Notice "+clinical.NoticeVersion, "Privacy lead", "Rehearse the current notice and review the selected recipients.")
	edition := clinical.Inventory()
	reviewed := 0
	for _, file := range edition.Files {
		if file.Status == "reviewed" {
			reviewed++
		}
	}
	add("Clinical review", "blocked", "Real care", fmt.Sprintf("%s · %s · %d of %d files reviewed · %s", clinical.ReviewStatus, edition.Policy, reviewed, len(edition.Files), edition.Digest), "Clinical lead", "Compare the installed content with the review sheet. Review warning misses and repeat the check after any change. File review alone cannot authorize care.")
	for _, path := range []struct {
		name      string
		requested bool
	}{
		{"Child interviews", s.Scope.Children},
		{"Pregnancy-related interviews", s.Scope.Pregnancy},
	} {
		detail := "History only. No specialist authorization on this build."
		if path.requested {
			detail += " A legacy setting requested this pathway. It remains disabled."
		}
		add(path.name, "blocked", "Specialist care", detail, "Clinical lead", "Keep history and export available. Remove any legacy setting. Check specialist review, validation, consent and site authorization separately before a new release.")
	}
	add("Deployment", "blocked", "Real-world authorization", "No jurisdiction, site or release clearance recorded.", "Deployment owner", "Record clinical, legal, security and operational sign-offs independently.")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="healthctl-operations.json"`)
	}
	// Keep the v1 numeric accumulator for older readers. A subtotal is
	// present only when at least one recorded operation has a price.
	var subtotal *float64
	if priced > 0 {
		subtotal = &cost
	}
	pricingState := "estimated"
	switch {
	case operations == 0:
		pricingState = "empty"
	case priced == 0:
		pricingState = "unavailable"
	case unknown != 0:
		pricingState = "partial"
	}
	pricing := object{"state": pricingState, "operations": operations, "priced": priced, "incomplete": unknown, "subtotalUSD": subtotal}
	emit(w, 200, object{
		"version": 1, "appVersion": buildinfo.AppVersion(), "checkedAt": now,
		"taskActivity": activity, "windows": windows, "canSetLimits": role == roleOwner && !s.ReviewPending.Load(),
		"checks": checks, "requests": requests, "retries": retries, "pricing": pricing,
		"unknownCost": unknown, "estimatedUSD": cost, "p50": p50, "p95": p95,
		"failed": failed, "queued": queued, "running": running, "oldestSeconds": age,
		"workers": load, "expiredJobs": expiredJobs, "unleasedJobs": missingLease,
		"unknownOutcomes": uncertain, "futureJobs": futureJobs,
		"databaseInUse": stats.InUse, "databaseLimit": stats.MaxOpenConnections,
	})
	return nil
}
