# Changelog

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
