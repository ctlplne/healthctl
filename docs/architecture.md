# Architecture and data boundaries

The Go service serves a bundled React/TypeScript application, a same-origin JSON API and browser-printable reports. PostgreSQL is the only persistent runtime dependency. Docker exposes the app on loopback and isolates PostgreSQL on an internal network. The browser loads assets and fonts from the installation. Optional model requests go from the backend to the chosen model service. An explicitly started user-portal import sends the browser to the hospital for sign-in and the backend to the registered SMART and FHIR endpoints.

| Component | Responsibility |
|---|---|
| `internal/server` | Owner registration and sign-in, sessions, request limits, same-origin access, destination disclosure, model orchestration, authenticated reports and deletion. In clinic mode: staff, clinician and visit sessions, the routes each may reach, the visit notice, the access log and the retention sweep |
| `internal/store` | Versioned, transactional PostgreSQL migrations, owner-scoped queries, encrypted encounter documents, submission receipts and compare-and-swap writes |
| `internal/clinical` | Allowed transitions, evidence spans, active and superseded facts, contradictions, summary confirmations, longitudinal warnings and assessment versions |
| `internal/provider` | Explicit destinations, provider wire formats, fixed prompts, bounded attempts, response schema checks and provenance |
| `internal/interchange` | The clinician brief, the FHIR R4 document and the ABDM outpatient consultation record |
| `internal/ehr` | Standalone SMART public-client launch, direct lab observation search, user-scoped parsing and selected-only transcription |
| `web/src` | Setup, encounter list, interview, correction, review, estimate, history and print views |
| `evaluation` | Authored synthetic cases, deterministic checks and separate optional live model evaluation |

## One submission

An intake includes the displayed provider configuration and acknowledged notice version. Creation locks the settings row and compares the disclosed destination before any inference. Changes to the installation default apply to future encounters. Moving an existing encounter requires explicit confirmation, records the old and new configuration, then waits for a user action before transmitting new content. Demo and real encounters cannot be converted into each other.

Every accepted user submission commits its revision, encrypted content and keyed request receipt in a transaction before calling the model. Duplicate identifiers with identical contents return the saved encounter and avoid another call. Reusing an identifier for different contents fails. A model result can update only its exact source revision. Concurrent corrections, deletion or another completed operation take precedence. Network calls run outside database locks. An interrupted or malformed response leaves the user's input available for retry. Workers claim queued jobs with a renewable 45-second database lease. A second replica must leave a valid lease alone. Expiry records an unknown outcome. A late reply cannot replace a corrected history or silently retry an uncertain external action. Restores supersede queued and in-flight work pending access review.

The browser requests asynchronous completion with `Prefer: respond-async`. When a remote call is needed, the server returns the saved encounter and its status URL with HTTP 202. Only the original submission starts inference. Opening the encounter polls its authenticated status endpoint, so leaving the page or reconnecting can resume the same record. API clients that omit the preference receive the result in the original response.

The interview model receives structured active facts and original user evidence within explicit input limits. It proposes only typed operations. The app validates supporting spans and references; a model can still misinterpret genuine text. The model has no application tools. Model output cannot set the destination, application notice, evidence confirmation, warning status, owner identity, or review status.

Age and pregnancy-specific scope are checked at intake. Blocked or insufficient encounters can still produce a history report. Urgency is tracked independently of the optional topics to raise at a visit, which the app lists alphabetically and never ranks. The user can interrupt questioning, correct the history, see a sustained warning, review what they reported, and elect to request an estimate when evidence supports it. A negative screen is never a safety clearance.

## Report and retention

Every user report carries the app-controlled notice, review status and warnings. The full encounter export includes confirmation and correction history, model metadata and assessment revisions. JSON format `clinical-history/1` is application-specific. The print report is rendered by the browser from authenticated encounter data. Save as PDF and downloaded JSON create sensitive copies controlled by the recipient.

Encrypted encounter documents contain the user history, accepted model turns, assessment versions and provider changes. Per-encounter submission receipts cascade on deletion. The minimal deletion audit event records the owner, time and action. Operational application logs record fixed event names, event IDs, and startup status. Rejected raw provider responses and hidden reasoning are discarded.

## Clinic mode

A [consultation handoff](decisions/0013-practice-brief.md) locks the assignment and both confirmed revisions. Its keyed preview binds recipient, subject, source, policy, visible fields, sessions and expiry. The request holds a digest and session references. A read checks current authority, consumes the grant and commits the event before returning data. No clinic copy is stored. Exclude transient grants alongside sessions in every logical backup.

Clinic mode requires `CLINICAL_CLINIC_MODE=on` for regular practice. The separate fictional evaluation can run without enabling that practice. Entering it changes the session. Household profiles and clinic registrations have different record scopes. The primary journal excludes clinic visits. Front desk privileges cover registration and links. A visit session reaches its one encounter. A clinician can read assigned histories in scope, author separate documents and approve only their own work. See [roles and exceptional access](v1/delegation.md) and [department checks](v1/identity.md). The [recheck queue](v1/follow-up.md) intersects the author or explicitly named recipient with current assignment and department. Removing directory access or moving registration revokes the relevant nomination. Clinical text remains encrypted. The operations view receives a count.

The [private-site deployment](v1/site.md) uses a loopback TLS entrance, application replicas, PostgreSQL and a separately keyed backup worker. The application checks model policy at the site boundary. Recovery requires an owner review when the live access marker is absent. The [native Mac preview](v1/desktop.md) serves the same bundled UI and Go service with loopback PostgreSQL, a local reader and a desktop controller.

A visit cannot start until the person has agreed to the notice the server composed from the clinic's name, contact, retention period and model destination; the visit stores that notice's version and the time. The audit log records the actor for staff, clinician and visit access. The owner can delete a clinic registration. The same transaction removes the associated visits and histories and records the deletion in the audit log. With `CLINICAL_PATIENT_RETENTION_DAYS` set, the server does the same at startup and hourly for people whose last visit is older than that. [Decision record 0007](decisions/0007-clinic-mode.md) · [ABDM record](abdm.md)

## Combined release data flow

The optional portal connector is disabled without operator configuration. State and PKCE verifier are tied to the authenticated local session and encounter revision. After portal authorization, a single bounded laboratory search yields a temporary local preview. Saving commits only the chosen transcriptions, encrypted original text and a retry receipt. The connector discards the preview on a successful save or cancellation. The local model-disclosure workflow still applies. [Portal data flow and trust boundaries](ehr.md)

Uploaded bytes go through an authenticated, CSRF-protected multipart endpoint. Bounded native readers operate locally. A single transaction persists the separately encrypted original, candidate rows, an encounter revision and a retry receipt. Uploading, transcribing, consenting and sending are distinct transitions. The model input builder selects approved row revisions at the pinned destination and filters dependent prior questions, answers, findings and warnings. Full original files are available only through the encounter owner's attachment endpoint. Raw titles, text and unselected rows are excluded from model requests.

Returning-user history is explicit. The timeline returns dated record metadata and active facts. Reconciliation records the source encounter, fact, reviewer date, applicability status and wording. Linking an episode preserves prior assessments. A user-reported or documented outcome remains distinct from the contemporaneous AI estimate. Report corrections invalidate current estimates and their older evidence snapshots remain inspectable.

Evidence packs are versioned clinical literature. Their content and source rights are separate from user statements. Source status can change after a report was produced. The stored answer and snapshot remain intact. A brief is projected from the current encounter, and an external read-only token is scoped to one confirmed revision with a 24-hour expiry. Any subsequent encounter mutation expires that grant. The FHIR document uses a constrained R4 mapping and carries a machine-readable mapping-loss report. [Handoff and local integration](handoff.md) · [Evidence collections](evidence.md)

Voice capture uses a same-origin browser AudioWorklet on a secure context (localhost or HTTPS). It produces mono 16 kHz PCM. The authenticated speech route accepts at most 90 seconds, processes one clip at a time, and times out after two minutes. The offline backend uses whisper.cpp and the bundled quantized English tiny model in a temporary directory. The API backend requires the platform credential and a separate consent header, sends a multipart clip to the fixed OpenAI transcription endpoint, and returns a draft. A transcript enters the journal only after user review and submission. Local playback of selected phrases uses an English voice advertised by the browser as local when available.

Diary payloads are encrypted with owner- and entry-specific associated data. The server records the entry timestamp. The user supplies occurrence times and uncertainty. Creating a return visit locks the selected prior revision, validates the selected passages and destination consent, and commits source snapshots with the new encounter in one transaction. Its local originals are encrypted for the new encounter. Snapshot attribution identifies the prior encounter and revision. Subsequent corrections belong to the visit where they were made. Later review of an amended original requires deliberately selecting the newer version. Witness and feedback forms run offline and contain an opaque visit identifier and revision. The contributor returns the response to the user, who reviews it before inclusion. Contributors' identities are self-reported.

## Returning and resuming

Personal return visits copy selected data into a distinct revision. The original visit, fact, row, document and prior revision locators on a reconciled finding are local provenance. The inference projection constructs a new origin containing the reconciliation status, date, note, original status and time context, category and source kind. The current finding ID supports references. The user must reauthorize the selection after edits. Original file copies and full exports remain sensitive.

For requests to a configured model, direct and background work use the [same database ownership checks](decisions/0011-job-leases.md). A worker checks the model job, visit session where applicable, attempt, revision and database time. Provider calls occur outside transactions. Recovery records unknown outcomes for deliberate retry. It never interprets a late response as evidence of safety.

## Operator delivery

The optional [transfer command](v1/updates.md) runs on the connected staging host and receives only an operator-selected mirror directory and verification inputs. It requests signed metadata, then the approved filenames. The offline verifier and the application have no dependency on this command or the mirror. Neither staging process connects to the record database or changes active content.

## Registration and first visit

The front desk submits POST /api/clinic/visits with a random requestId, a UTC day, an optional clinician selection and either a registration object or an existing record ID. Hold the registrar and department checks through commit. Migration 037 adds an owner-scoped request digest and action digest. The latter binds the request to its author, explicit clinician choice and registration mode. Neither digest includes typed personal fields or the private link. The receipt references the new visit with a deferred foreign key. Registration, issue, audit and reservation commit together. On repeat, compare the day and current authorized registration under lock. Respond only with alreadyCreated, day and opaque visit and registration IDs. An exact repeat cannot reissue a secret, end an active session or reverse revocation.

Deleting a record clears the visit reference. Two digests remain to reject the same action until workspace removal. Keep receipts with backups. Receipt matching is per submission and does not deduplicate two independently entered registrations. Legacy clients can still register first and start a visit separately without an ID. They lack this retry guarantee. New searches use POST /api/clinic/registrations/search. Keep query strings and bodies out of logs, including for earlier GET clients.

## Visit assignments

Migration 039 adds a separate random version for each visit's clinician and measurement assignments. Both roles on that visit share one version. Existing visits keep their assignments. Only the installation or rehearsal owner receives the version in the day list. It conveys no permission. For PUT /api/clinic/visits/{id}/assignment send clinicianId and assignmentVersion. The observer endpoint requires observerId and assignmentVersion. A zero ID explicitly clears that role. Missing IDs are invalid. A missing or outdated version requires a fresh day list. Reload any older client.

Lock the eligible account, active directory entry where required, visit and registration. Check workspace, role, department and version in the transaction. The trigger changes the version on assignment writes, including removal and department resets. A repeated unchanged selection with a current version creates no event. Record actual changes with the previous and new account numbers and the visit reference. At first start after restore, invalidate every earlier form even for visits with revoked invitations. A restart alone preserves current versions. Current assignment continues to govern access to private tasks.

## Answer review

Migration 040 adds an empty table with one temporary reference per visit. GET and POST /api/encounters/{id}/answer-check require the current visit session or assigned clinician. POST also requires a recent clinician sign-in for staff. The response has a status, a session-bound version, the encounter revision and, where applicable, the existing answer ID and time. The version confers no access. POST supplies id, version, revision, answerId, action and approved. The actions are request and withdrawn for clinicians, unchanged and discuss for the visit user.

The transaction locks the visit, checks the assignment, invitation, consent, clinician eligibility, department, confirmed encrypted record and session. Only current, visible concerns, interview replies and background entries can be targeted. A keyed comparison identifies a response against the eligible answers without storing clinical text. The latest identical submission is idempotent. A competing change requires a new read. The fixed audit event and new state commit together. Expiry is rechecked before commit. The [review policy](decisions/0016-answer-review.md) lists retirement rules. Supported dumps omit the table's data. A restored installation also clears it before owner review.

## Checking the migration history

Before applying a new migration in the locked startup transaction, compare the recorded names in byte order to the complete sequence embedded in the build. A contiguous prefix is eligible. Any unrecognized or missing intermediate name stops startup. The dedicated read-only rollback inspection uses the same comparison without applying the remaining migrations. Never edit the table to make a mismatched package start. Follow [recovery preflight](decisions/0018-recovery-preflight.md).
