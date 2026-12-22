# Changelog

## Unreleased · experimental beta

- [Sign out before returning a clinic device](docs/user-guide.md#if-your-clinic-sent-you-a-link). Refuse conflicting intake submissions and keep the original destination on reopen.

- [Check each masked handoff](evaluation/study/README.md#check-recorded-handoffs) against the original before grading. Show incomplete and abandoned assignments, preserve safety disagreements and withhold incomplete costs.

- Require an explicit build selection for browser and recovery checks. [Restore verification](docs/v1/decision.md#verification-and-limits) now respects the model-free setting and keeps existing installation settings separate. Compare [disconnected observations](docs/v1/qualification.md#check-the-processes-separately) without exporting raw logs.

- Stop the hardening check and CI safety step on [held-out warning discrepancies](docs/v1/safety.md#compare-individual-cases). Check that each required entry path, dictation draft and random sequence actually ran. The existing 12 misses still block release.

- [Check a study plan against its original receipt](docs/v1/acceptance.md#local-observer-worksheet) before scoring. A stopped exercise keeps its stop decision even when nine personal attempts finish.

- [Hide private clinic codes](docs/v1/follow-up.md#show-a-private-visit-link) after a tab switch, display timeout, failed check, replacement or revocation. Checking an existing display leaves idle sign-out intact.

- [Compare original answers and findings](docs/v1/follow-up.md#compare-answers-with-findings) in the journal and assigned clinic history. Mark detailed interview answers without direct links in the full report.

- Exercise a replacement QR invitation with a separate front desk account. Verify that an approved referral remains inaccessible to reception and that a fictional clinic reset ends both staff sessions.

- Verify [all three Kubernetes configurations](docs/v1/site.md#maintenance-and-recovery-manifests) against one set of reviewed settings. Require an explicit registry and a separate image digest for the backup worker. Review and regenerate older manifests.

- [Recalculate benchmark totals](docs/v1/live.md#reconcile-a-saved-run) from the individual results. Keep focused repeats separate, show missing measurements and flag each disagreement with a recorded total.

- Run browser checks against a [verified Linux archive](docs/v1/preview.md#check-the-browser-against-a-retained-archive). Check [individual warning, wording and extraction discrepancies](docs/v1/safety.md#compare-individual-cases) when repeating synthetic evaluations. An unchanged failure remains open.

- Limit [visit research](docs/evidence.md#compare-a-passage-with-this-visit) to the feature asked about. Compare each excerpt with the original answer and distinguish denials, uncertainty, conflicts and missing information. Repeat searches from earlier builds.

- Exercise the [screen reader](docs/v1/decision.md#check-the-linux-screen-reader) from the skip link through report download. Compare sign-in announcements using desktop and browser keyboard navigation. Check that each current release decision matches the requirements matrix.

- Reopen an existing synthetic lab in place. Use the protected upgrade command to apply new software. Block startup during maintenance or when previously installed components are missing.

- Keep journal actions disabled until refreshed visits are ready. This prevents a missed click when starting a return visit after pausing an interview.

- Refuse unknown migration histories before startup or rollback. Add a [native backup check](docs/v1/desktop.md#check-a-backup-before-rollback) for saved specialist permissions without switching the active journal.

- Let an assigned clinician [ask about one confirmed answer](docs/v1/follow-up.md#review-one-confirmed-answer). Check the request in the visit, reply or correct the original through the existing history editor. Migration 040 starts empty.

- Check every staged encounter before a managed downgrade. Refuse earlier specialist permissions and incomplete scans. See [recovery instructions](docs/operations.md#upgrades-and-rollback).

- Keep child and pregnancy-related records history-only across intake, reopening, corrections and queued work. Retain reported history, old results and warnings. Show [two separate limitations](docs/v1/screens/specialist-scope.png). Keep affected backups away from earlier programs even when both switches are cleared.

- Extend [disconnected checks](docs/v1/qualification.md#expanded-browser-observation) to include the browser process throughout the selected journeys. Keep unreachable calls and unclassified events in the failure count.

- Count saved rejections as failed encounter jobs. Show [background capacity, delayed work and interrupted attempts](docs/v1/request-limits.md#read-a-local-operations-report) without exposing record text, names or provider addresses.

- Separate urgent warnings, prompt checks, language limitations and earlier notices in the clinic list, personal history, reports, briefs and record downloads. Preserve earlier messages in the brief. See the [display rules](docs/v1/safety.md#reading-notice-states).

- Added [disconnected browser and database checks](docs/v1/qualification.md#runtime-connection-checks) for fictional exercises. The browser attempted connections despite having no external route. Keep disconnected qualification open.

- Extend local masking to decimal digits in regional scripts, spaced document numbers and more labeled birth dates. Preserve the original report and the byte positions of masked spans. Review the [remaining limits](PRIVACY.md).

- Identify the [installed content](docs/v1/content.md) and the original version behind new warnings and topics. Compare local inventories, preserve decision history, and count affected or unverified items in a local export. A file review cannot authorize care.

- Read back encrypted desktop archives before publishing. Check the full PostgreSQL dump and restrict [scheduled rotation](docs/v1/site.md#backup-upgrades-and-rotation) to valid, regular snapshot files. Report failed, missing, overdue and inconsistent backup dates. Show launcher controls and retry failed status checks in the journal.

- Corrected [warning delivery](docs/decisions/0014-warning-delivery.md) for pasted spacing, repeated phrases, corrections and changes of report owner. A blank replacement note or withdrawn row cannot resolve a personal warning. Previous decisions are preserved. Development content remains unapproved.

- Preserved older [citation records](docs/evidence.md#research-on-a-visit) when they match the active source exactly. Earlier excerpts open directly from the saved history.

- Added [protected native updates](docs/v1/desktop.md#update-a-native-workspace) for the desktop preview. The controller checks the build and local inventory and requires an encrypted before-update copy. Retain the original app for independent recovery.

- Applied the [age and population limits](docs/evidence.md#research-on-a-visit) before ranking reading attached to an assessment. Clinicians can see the attached scope before searching. Reopened citations must match their saved edition.

- Added [carer attribution checks](docs/v1/follow-up.md#check-who-an-answer-describes) to review, reports and handoffs. Corrections retain earlier wording. Carer drafts now identify the reporter. Ambiguous carer concerns stay in the [ABDM narrative](docs/abdm.md) without an active condition.

- Added [separate regional language checks](docs/v1/safety.md#regional-language-detection--series-2) that report each missed notice and matched phrase group. Hindi clinical use remains disabled.

- Added a [two-process recovery drill](docs/v1/site.md#worker-recovery-drill) for live requests, queue pickup, interrupted responses and deliberate retries.

- Fixed [ABDM downloads](docs/abdm.md) that included report rows in reported history, treated report questions as active conditions or omitted the fictional label. Added clinician disclosure, local identifier coding, warning metadata and a disconnected profile test with six rejection controls.

- Wait for PostgreSQL to serve network connections as well as local connections before startup and recovery. Verify the temporary first-boot server cannot trigger a restore. Use the exact freshly staged runtime and reader for the Mac build.
- Added a [single operator recovery replica and optional scheduled encrypted snapshots](docs/v1/site.md#maintenance-and-recovery-manifests) to the local Kubernetes renderer. Verify these settings with site operators before use.

- Added [offline review tools](docs/v1/medicine-import.md) for coded products, explicit pairs and exact local label quotations. The examples use entirely fictional content.

- Explain who “I” describes when a carer writes on someone else's behalf. Added the [India evaluation](docs/v1/india.md) separately from the original release comparison, including its failures.

- Added a [final encrypted hospital export](docs/v1/site.md#retire-a-single-host-project) for the stopped single-host application. The database stays available to the operator. The new exercise restores the last registration and checks that a previous deletion stays in effect.

- Migration 039 requires [review of the proposed assignment](docs/v1/follow-up.md#review-an-assignment) before saving changes to clinician or measurement access. Refresh the day after a conflict or restore. Reload older tabs before editing.

- Added role and keyword filters to readiness checks. Report empty periods and missing prices separately from estimated zero. Migration 038 records connection checks, fictional interview checks and external dictation separately from encounter work. No change to daily reservations.

- Recover an interrupted local recheck without sending the task again. A clinician can check their own receipt while assigned. The current task list, visit revisions and eligible handoffs come from one database snapshot.

- Generate scanned text and highlight positions in one recognition pass. Keep a plain-text comparison and exercise the same report with restricted CPU time.

- Migration 037 saves the first visit, registration, audit and retry receipt together. A repeated submission cannot issue another private link. Front desk and owner searches keep names out of the URL. Switching day or search clears older results.

- Recheck active sources when returning a search or opening a citation. Discard results for changed search modes or visit revisions. Display the access check time and hide expired snapshots.

- Kept queue failures and saved retry instructions in one transaction and released the recovery reader before opening new writes. A user still decides whether to retry.
- Added [document comparison and approval replay](docs/v1/follow-up.md#compare-a-document-before-approving). Checked the clinician’s current assignment, department and sources together with print and copy authorization. Editing the question discards late results for the old wording.

- Display emergency guidance while saving a diary entry, correcting a screening answer or retrying a safety check. Clear the journal on **End every session** and keep **Reload workspace** available after dismissing a settings error.

- Added [local diary search](docs/v1/follow-up.md#find-and-reuse-an-episode) by words and start date. Retained earlier notices in selected history and exports, protected consent during a diary loading failure and fixed retries after contact changes. Kept language limitations visible alongside urgent messages.

- Replaced destructive Docker rollback with a [sealed pre-upgrade archive and staged database switch](docs/operations.md#upgrades-and-rollback). Retain the newer database offline. Keep the archive key separate. Added isolated lab upgrade and rollback commands.

- Added an [owner departure review](docs/v1/follow-up.md#before-an-account-leaves) for assignments, open rechecks and incoming handoffs. It leaves the removal action available and excludes clinical details. Assigned authors can now change or end a task handoff in one transaction without rewriting history.

- Added [fixed calculator examples](docs/v1/calculations.md) for fictional-clinic clinicians and distinguished repeat reads in the calculation audit trail. Separated focused browser outputs from native reader sources and added Playwright collection to the hardening checks.

- Fixed rehearsal totals on busy installations. A [local feedback download](docs/v1/desktop.md#review-a-fictional-exercise-before-sharing) now keeps the exact reviewed snapshot and stops on unexpected fields or changed results.
- Expanded [history origins](docs/v1/desktop.md#read-a-history-export) and print metadata. Distinguished unfinished downloads, bound web exports to the reviewed encounter revision and eliminated repeated checklist scans.

- Bound the sign-in check when the database is unreachable and separated Kubernetes liveness from database readiness. Added [network partition and WAL recovery drills](docs/v1/site.md#database-isolation-and-wal-recovery). The browser keeps timeouts active through response completion, checks workspace changes before retrying and explains how to verify interrupted writes.

- Added a [running build identifier](docs/v1/preview.md#identify-the-running-build) to operations, the server version command and new assessment metadata. Kept the base version and existing records unchanged.

- Added optional [Windows printed report packaging](docs/v1/desktop.md) with a separately approved inventory, version checks, private tool paths and a restore drill. The default Windows preview accepts text without invoking installed PDF or image tools. The combined test report now preserves nested build errors.

- Added [signed update staging](docs/v1/updates.md) for a connected operator host and explicit unsigned inventory preparation. The offline checker and the app remain independent of a mirror. Verified disconnected replacement, local service loss, restoration and rollback with synthetic fixtures.

- External interview findings now check that qualifiers, quoted values, units, timing and speaker belong to the same statement. Validator-7 preserves the original wording and existing warnings. Review earlier findings against the original answers.

- Added a [local independent operation worksheet](docs/v1/acceptance.md#local-observer-worksheet) for all four audiences. It preserves missing starts, assistance, recovery objectives and stopped exercises. No trials have been conducted.

- Added [per-task daily request limits](docs/v1/request-limits.md) and usage checks. Migration 035 preserves existing operation limits and pauses restored caps for review. Migration 036 closes outstanding consultation permissions and unread emergency cover. A household switch now invalidates these permissions and old previews.

- Added [one-read consultation summaries](docs/v1/transfer.md) for two confirmed histories on one installation. Migration 034 starts with no grants. Use matching backup tools to omit temporary permissions with sessions.

- Updated wording for people attending a visit and those answering on their behalf. Added checks for screens, labels, report writers and guides. Existing FHIR and SMART identifiers and quoted source text are preserved.

- Return visits show the original finding’s subject and source. Changing a selection resets consent and dropping a change clears its hidden note. Earlier record identifiers stay local during model requests.
- Model calls now use the same database lease for direct and background requests. A second replica can recover interrupted work without reissuing requests. Expired workers cannot commit after waiting for a write.

- Saved visit links now show a loading status until the requested record is verified. A failed load offers a retry or an explicit return to the journal. Session expiry clears prior journal rows.

- Added an [offline file collector](docs/v1/audit.md) for verified audit exports. It rejects duplicate fields, incomplete pages and gaps. Updated the recovery drill to preserve the tested image throughout maintenance and to exercise a stopped provider before urgent review and optional topics.

Added a separate [fictional practice startup](docs/v1/decision.md), model-free Linux application archives with software inventories, and verification of the staged image during upgrade and restore. Updated access, privacy, operation and release notes.

- Clinicians can name one colleague to receive a follow-up task after the owner reassigns the visit. Older tasks remain private. The operations page counts open tasks without an eligible assignee. See the [handoff and offboarding procedure](docs/v1/follow-up.md).

- A full database write now returns safe recovery instructions with a support event ID. The private-site drill measures restore and failover against two configurable time limits.

- Added a content review deadline and ranked local topic and feature aliases for reference browsing. Chart links now exclude conflicting passages, past symptoms and report measurements. Older citations retain their original text with a status notice.

- Native Apple silicon preview reads PDFs and English printed images with an included helper. Scanned suggestions stay uncertain and require review. Updated package checks, notices and original-file recovery tests.

- Private site backups now require a separate archive key and backup image. See the [site upgrade steps](docs/v1/site.md) before restarting the scheduler. Added authenticated restore into an empty recovery project, full destination reporting and a same-host standby rehearsal.

- Added a test-only connection observer for the model-free disconnected setup, restart, restore and printed reader drill.

- Added a continuous fictional report-first visit rehearsal that closes the original tab during processing and follows a family-history correction through the revised export and brief.

- Migration 032 closes outstanding emergency grants. Take a new backup after migration. Portable restores retain the event without restoring sign-in or temporary access.

- Added logged one-time emergency summaries for a second clinician in the same department. The owner verifies the request, the covering clinician confirms the visit and a separate auditor records a decision. Updated the visit notice.

- Migration 030 requires owner review before older registrations can be used with directory departments. Existing directory-linked visit assignments and invitations close. Follow the [migration steps](docs/v1/identity.md).

- Compare accepted test-lab results across assigned visits and record clinician-approved local rechecks with dated outcomes. Alias grouping stays disabled pending review.

- Native preview launchers can check local resources before setup. Long operations display elapsed seconds.

- Added an India publisher directory for signed-in briefs. Seven link-only mappings await clinical review. No source text is included.

- Added clinic account administrator, auditor and clinical lead permissions. On upgrade, existing clinic invitations expire and visit sessions close. Saved answers remain. Reissue authorized links. New invitations end when their latest issuer is removed or disabled.

- Added a signed data inventory and a separately built comparison harness. Recorded provider repair counts and per-task measurements. Neither local model is qualified.

- Printed rows can highlight their approximate location on the original scan. Each recognized entry starts uncertain. Added an isolated 30-panel OCR exercise and a check for the zoomed 360 px view.

- Managed deployments can pin task, region, configuration, returned model and expiry. Hospital templates block model traffic by default. Validator-6 narrows evidence matching for symptoms, denials and uncertainty. History and print explain source rejections.

- Migration 026 adds local privacy requests, a public office contact and a separate incident workflow. No automatic disclosure, deletion or notification. Closed request metadata expires after 30 days.

- Added an offline Windows build procedure with strict PostgreSQL staging and a shared desktop service test. No Windows runtime is bundled in the repository.

- Added focused synthetic replays, accepted-source traces and offline reconciliation. Tightened model finding checks and the SAML assurance profile. Retained body-system labels in the reviewed history.

- Added a model-free native Apple silicon preview, a local component staging verifier, SAML sign-in and migration 025 for timed fictional exercises. Local help and mobile installation assets are bundled.

- Migration 024 adds owner-only reconciliation on restore, link revocation and queue cancellation. Added private site preflight, HTTPS Compose, a Kubernetes app renderer and aggregate operations checks.

- Migration 023 adds optional OIDC sign-in and a limited SCIM Users interface for clinic staff. Directory mode disables local staff passwords. A monitoring download fix preserves individual event lines.
- Migration 022 backfills the primary installation audit chain and adds protected checkpoints and a minimal monitoring export. Store checkpoints separately.
- Migration 021 adds test-only lab results, supersession, local acknowledgments and document invalidation. Assigned clinicians can download FHIR observations and a preliminary ABDM health document with an embedded PDF.
- Migration 020 records private, revision-bound calculations. Only the fictional BMI exercise is enabled. Synthetic plan tests pin the saved model and count generation attempts.
- Migration 019 adds a measurements-only role and optional clinician registration privileges. Existing staff receive no added rights. The clinician must renew a draft after a history or measurement revision. No automatic interpretation of readings is available.

- Migration 018 stages managed references until review. New interactive rights expire by workspace and date. Lookups explain their matching method and show coverage gaps.

- Added optional fictional product lookup, staged CSV validation and separate clinician checks. Payload 3 stores checks with the encrypted history. Use the pre-upgrade snapshot for rollback. No real product data or clinical approval is included.

- Added household journals for an authorized carer, per-profile erasure and comparison of confirmed rows with matching printed labels and units. Backups can still contain deleted profiles.
- Added a separate macOS development build without bundled models. Keep normal speech verification for the distribution build.

- Froze the beta 7 synthetic comparator and opened a 1.0 acceptance and failure register.

- Added four starting points, a scripted fictional clinic with a reset and report, QR invitations and revocation. An existing clinician must be assigned before viewing any earlier visit after migration 015. Review these assignments after upgrade.
- Separated the journal from clinic records. Added visit research, clinician-owned encrypted drafts and revision-specific approval. These features remain experimental.
- Added renewable job leases and stopped requeuing healthy requests on every process start. Indexed clinical vocabulary without changing precedence.

- Added a personal included-request benchmark with no fallback, local identifier masking before generation, and checks on quoted source spans. Review all text before submitting. Masking may miss identifiers.
- Added source ranges in a separate clinical-history/2 download, retaining the earlier format. Development policy 8 flags some Hindi written in Latin letters. Hindi clinical use is unsupported.

## 0.2.0-beta.7: topics to raise at your visit, fuller histories and clinic mode

The optional "assessment" is now presented as **Topics to raise at your visit**. Wording only: the history, safety screen and stored data are unchanged. The legal and regulatory position of this feature has not been reviewed.
- A fixed notice sits beside the list: it is not a diagnosis, the topics are software-generated from what the user reported, and only a healthcare professional who examines them can diagnose or rule out a condition.
- Topics are listed alphabetically with no numbers. The rank comparison between versions is gone. There were never percentages or scores. The model is still asked for a plausible order, which the app no longer shows.
- The clinician brief and the FHIR export label the section "Software-generated from patient-reported history. Not verified. Not a diagnosis."
- The acknowledgment notice has new wording (`assessment-2026-12-01-v2`), so users acknowledge it again on their next request.

### More thorough histories (pathway `adult-development-v5`, development content)
- With more than one concern, the app asks each required detail once per concern and names the concern in the question. One concern behaves as before.
- New question types: whether it spreads, a 0 to 10 rating, how long each episode lasts, how often it happens.
- Headache, abdominal, dizziness and bowel-change checklists each require one or two more details, so those interviews are a question or two longer.

### Dependencies
- The app is built with Go 1.27.4 and Node 26 (the current long-term release; Node 22 before), on a newer Debian base image.
- Updated: pgx 5.13.0, go-oidc 3.21.0, go-jose 4.1.9, `golang.org/x/crypto` 0.59.0, `golang.org/x/text` 0.44.0, React 19.3.1, and the build and test tools (TypeScript 7.0.2, Vitest 5.1.2, jsdom 31.0.1).

### Interview and release checks
- The app's own yes/no safety and related-symptom questions show their Yes, No and Not sure answers at once, including when "your own words first" is on.
- The release drill's session check works from a baseline that already has the session policy (beta 6): it confirms a recent session downloads, then that an older one is asked for the password. The study handout is printed only after the clinician brief has loaded.

### Clinic mode (off by default)
- `CLINICAL_CLINIC_MODE=on` adds front desk and clinician accounts, patient records, visit links and a day list. With it off the app is unchanged. See [decision record 0007](docs/decisions/0007-clinic-mode.md) and the operator guide.
- Front desk staff register patients and start visits; they cannot open a history. Clinicians read histories and cannot change them. A patient opens a visit link, which reaches only that visit's history and expires after 12 hours.
- Every access by staff, a clinician or a patient session is recorded with who made it. Patient records are encrypted and included in key rotation.
- Database migration `013_clinic.sql` adds the tables. It applies on first start and leaves a single-user installation's data as it was.

### Patient notice, record deletion and retention (clinic mode)
- Before starting, a patient sees and agrees to the clinic's notice: who keeps their answers and for how long, who can read them, where they are sent, and who to ask about their record. The visit records the version agreed to. The wording is development text for the hospital's counsel to replace.
- The owner can delete a patient's record with its visits and histories. The access log keeps who deleted it and when.
- `CLINICAL_PATIENT_RETENTION_DAYS` deletes records that many days after a patient's last visit. Off by default.
- A patient record can hold an ABHA number or address, kept as typed and not checked with ABDM.
- `CLINICAL_CLINIC_NAME` and `CLINICAL_CLINIC_CONTACT` set the clinic's name and records contact.
- Database migration `014_visit_consent.sql` adds two columns to visits.

### Hospital handoff: review sign-off, ABDM record, language notice
- A clinician's review is recorded with `go run ./cmd/contentreview sign`, which stores a digest of the content reviewed. The app refuses to start if reviewed content has been edited since. `docs/clinical-review-form.md` is the form the clinician signs. Nothing is marked reviewed.
- A clinician can download a visit's history as an ABDM outpatient consultation record. It is valid FHIR R4; it has not been validated against the ABDM profile package. See `docs/abdm.md`.
- Warning policy `development-7`: an answer containing words in a script other than Latin is kept, and the patient and clinician are told it was not checked for urgent signs. Another language typed in English letters is not detected.
- New documents: a brief for Indian healthcare counsel, and what the hospital provides before a pilot.

### The app finishes its own questions
- When the model answered "not enough information" during an interview, the app went to the review with its own remaining questions unasked. It now asks them first.
- The release evaluation has a fourth arm, a full interview answered to the end: 28 more runs, and a run fails if the app leaves one of its expected items unasked.

### Background, structured entries, carers and scope settings (development content)
- A full interview also asks about adult vaccinations, diet and sleep, and, only if the user says they apply, periods and pregnancy.
- Medicines and allergies are entered with separate fields (name, dose, how often, since when, missed doses; substance and reaction). Each entry is recorded as a finding. Answering in your own words is still possible.
- Intake can record that a relative or carer is answering. Their answers are kept as a witness's account, and their own symptoms are not attributed to the patient.
- Two operator settings, both off by default: `CLINICAL_SCOPE_CHILDREN=on` and `CLINICAL_SCOPE_PREGNANCY=on` open histories for under-18s and pregnancy-related concerns with their own development checklists. Do not switch them on for patients without clinical sign-off.
- The model contract is `clinical-v10`: topics are no longer requested in plausible order. It has not been run against a live model.
- The release evaluation now records each run's completeness count and fails if a case covers a smaller share than before.

### Sixteen checklists and related-symptom questions (pathway `adult-development-v6`, development content)
- Nine new checklists: fever, chest pain, joint pain, back pain, urinary symptoms, skin rash, weakness or fatigue, and follow-ups for diabetes and high blood pressure. The condition list (`development-2`) gains the conditions they name.
- Every checklist requires a fuller symptom history and asks yes/no questions about related symptoms. A yes is recorded as reported and a no as denied, by the app.
- An interview may hold 160 answers, up from 64, and says why if it ever stops at the limit.
- Full interviews are noticeably longer. Short, return, report-first and demonstration visits ask none of the new questions and list them as not asked.

### All clinical content in content files
- Question wordings, the condition list, the symptom vocabulary and the urgent signs moved to `internal/clinical/content/`, with the same review status, startup checks and review sheet as the checklists. No content changed.

### Completeness count (`completeness-1`)
- Each history shows how many of the items the app expects were covered, how many were asked and not answered, and how many were never asked, by section. The interview shows a running count.
- The count is in the review, the report, the clinician brief, the JSON and the FHIR export. It always says it is a count against the app's unreviewed lists and not a measure of quality, and it says when a concern has no checklist.

### Background sections and review of systems (`background-development-v1`, development content)
- A full interview asks six more background topics: hospital stays, traditional and home remedies, family conditions, tobacco, alcohol and work. Medicine and allergy prompts ask for more detail. Each topic can be answered "none" or skipped, and the interview shows the section and progress.
- Answers to the family question are read as about relatives, so a relative's condition can't become the user's finding or warning.
- A tick-box review of eight body systems closes a full interview. Ticked symptoms are recorded by the app and screened like typed words.
- Background topics and system lists live in `internal/clinical/content/background.json` and appear on the review sheet.
- Short, return, report-first and demonstration visits are unchanged.

### Clinical content files
- Each kind of concern's checklist (required details, safety questions, dangerous causes, model guidance) moved from Go code to one file under `internal/clinical/content/pathways/`. The content itself is unchanged, and the same checks run.
- [docs/clinical-content.md](docs/clinical-content.md) is a generated review sheet for clinicians; a test fails if it differs from the files.
- A file records its review status. `reviewed` needs a named reviewer and a date. The app refuses to start on a malformed file. Every file is still development content.

## Unreleased: hardening

Safety and correctness, then reliability, then polish. [HARDENING.md](HARDENING.md) lists every item with its proof; the [decision records](docs/decisions/README.md) explain the main choices.

### Upgrading
Keep your workspace and installation key; the records migrate on first start. Check these before you upgrade:
- **Emergency contact.** If `CLINICAL_EMERGENCY_CONTACT` is set, it must include the local emergency number, such as "Call 911". Otherwise the app refuses to start and says why. Leave it unset for the generic wording.
- **Sessions.** Signed-in sessions stay signed in, but downloading, sharing, deleting and changing where a history is sent ask for the password again. A session also ends after an hour without activity (`CLINICAL_IDLE_MINUTES`).
- **Backups.** Scheduled backups are now kept by age as well as count. An archive is removed only when it is older than `CLINICAL_BACKUP_KEEP_DAYS` (default 30) and not among the newest `CLINICAL_BACKUP_KEEP` (default 7).
- **Reverse proxy.** Sign-in attempts are counted per client. Behind a proxy, set `CLINICAL_TRUSTED_PROXY` to its address.
- **Key rotation** now re-encrypts every record, so it takes longer on a large installation.

### Safety
- One context engine for negation, experiencer, time, hypotheticals and uncertainty; a wider urgent vocabulary (policy `development-5`, development content).
- Every input path goes through the same screen; witness accounts read "he" and "she" as the user.
- Two warning levels; a model's urgent flag needs only an exact quote and never fails a turn.
- The app asks its own safety-net, red-flag and completeness questions; "don't miss" lines for dangerous causes. Answering no to a safety question during an urgent encounter keeps the review open.
- A bare "they" in the user's own answer can mean their own symptoms when the app checks the model's findings (`validator-3`).
- One urgent banner lists every reported wording; the assessment says whether its stability check ran.
- Urgent signs the app records have readable titles ("Facial droop") and are marked as recognized by the app.
- A review that stops a running interview call extracts the answers that call would have read; a model result made for an earlier input is rejected.

### Model output
- Each item is validated on its own with reason codes; targeted repair; per-task schemas and generated prompt limits.
- Question intents with app wording and choices; a question budget; app-authored explanations.
- App-owned assessment rendering with a condition list; an optional stability check.
- Reasoning-aware OpenAI and Anthropic adapters, durable model jobs, cancellation of superseded calls, evidence selection near the input limit.

### Data and security
- A recovery kit, default backups kept by age, a wrapped data key and an independent receipt key; key rotation issues a fresh data key and re-encrypts every record.
- Downloads ask for the password again after ten minutes; viewing the report on screen doesn't.
- **Forgot your password?** on the sign-in page and the password prompt, and **Reset owner password…** in the macOS and Windows launchers.
- Deleting an encounter cancels its running model call.
- Secrets as files, sandboxed readers with limits, per-client sign-in throttling, setup codes, idle time-outs, re-authentication for sensitive actions, Trusted Types.

### App and release
- URL routing, no tab jumps after a turn, accessibility checks, one request path, polling back-off.
- Pinned desktop images and speech model, launcher stop, logs, delete and uninstall, an upgrade script with rollback.
- A labeled corpus, a property test, a user simulator, a mutation check and a scorecard drift check in CI.
