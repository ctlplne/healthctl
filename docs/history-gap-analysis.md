# History-taking gap analysis

December 1, 2026. Compares what the interview covers today with what a thorough clinical history covers, for an English-only pilot with a hospital in India where patients fill in their own history and a doctor reads it. Read from the code on branch `visit-topics`; nothing here has been clinically reviewed.

## What the interview does today

| Part | Who decides | What it covers |
| --- | --- | --- |
| Opening concern and free follow-up | The model, within the app's rules | Any concern, in the user's words. The model picks the next question from a catalog of 15 question types (`internal/clinical/intents.go`). |
| Completeness questions | The app | For 7 kinds of concern, 2 to 4 required details each (for example cough: when it started, how it changed, effect on daily life). |
| Safety questions | The app | 1 or 2 red-flag questions for 6 of those 7 kinds of concern, plus a general "anything new or rapidly worse" question before review. |
| Background | The app | Medicines and supplements, allergies, ongoing conditions, past operations. |
| Urgent screen | The app | Keyword rules on every input, independent of the model. |
| Doctor's copy | The app | A one-page brief, a full report and a FHIR export, with "Not yet asked" lines for anything the app expected and did not get. |

The 7 kinds of concern are: breathing and cough, headache, abdominal pain, dizziness, bowel change, eye appearance, nail change.

## Gaps, largest first

### 1. Most complaints have no app-owned checklist

Outside the 7 kinds of concern, the app has no required details and no red-flag questions. The interview still runs, but how thorough it is depends entirely on the model, and nothing tells the doctor what was not asked. Missing kinds include the ones an Indian outpatient clinic sees most: fever, chest pain, joint and back pain, urinary symptoms, skin problems, weakness and fatigue, and follow-up visits for diabetes and high blood pressure.

### 2. The checklists that exist are shallow

A standard history of a symptom covers onset, location, duration, character, what makes it worse or better, radiation, timing and pattern, severity, and associated symptoms. The app requires at most 4 of these per concern and has no question types for radiation, how long each episode lasts, how often it happens, or a severity scale. It also asks no pertinent negatives beyond the red flags (for example, for a cough: fever, weight loss, night sweats, sputum).

### 3. Two concerns share one set of questions

When a user reports two concerns, each required detail is asked once, worded as "this" (`MissingElements` skips a detail already covered for any concern). A user with a cough and a headache is asked when "this" started once. An exhaustive history needs each detail per concern, with the concern named in the question.

### 4. Background history is four questions

Not asked at all: family history, tobacco (smoked and chewed), alcohol, occupation, past hospital stays, vaccinations, menstrual and obstetric history, diet, sleep, and a head-to-toe review of other symptoms. Travel and sick contacts exist only as one optional question the model may choose. For India, also: traditional and over-the-counter remedies (including steroids and antibiotics bought without prescription) and contact with tuberculosis.

### 5. Medicines and allergies are names only

The app records what the user takes or is allergic to. It does not ask dose, how often, for how long, whether doses are missed, or what the allergic reaction was.

### 6. Whole patient groups are out of scope

The interview stops for anyone under 18 and for any pregnancy-related concern. There is no flow for a relative answering on behalf of a patient. In a general hospital clinic these are a large share of visits.

### 7. "Exhaustive" has no definition or measure

The interview ends when the model judges that more questions add little, or at a hard cap of 64 answers. There is no thorough mode with sections and progress, and no score for how complete a history is. The release evaluation checks that scripted cases elicit their authored targets (31 of 32), which shows the mechanism works but not that real histories are complete.

### 8. One patient, one installation

The app has a single owner. A hospital pilot needs many patients, a way to start a history for a visit, and a doctor's view of the day's histories. This is the largest engineering item and is separate from interview quality.

### 9. Nothing is clinically reviewed

Every question, required detail and red flag is labelled development content. A design partner's clinicians are the way to fix this, but the content today lives in Go code, which they cannot review or edit directly.

## Where each gap stands (December 2, 2026)

The gaps above describe the app on December 1. This is what has been built since, on branch `pilot-ready`. Everything clinical is development content: built, tested with synthetic cases, and not reviewed by a clinician.

| Gap | Status | What was built | What is left |
| --- | --- | --- | --- |
| 1. Most complaints have no checklist | Built | 16 adult checklists: the original 7 plus fever, chest pain, joint pain, back pain, urinary symptoms, skin rash, weakness or fatigue, and follow-ups for diabetes and high blood pressure. Condition list `development-3`. | HANDOFF 1 and 2 |
| 2. Checklists are shallow | Built | Every checklist requires each part of a symptom history that applies to it, and asks yes/no related-symptom questions recorded as the user's own answers. New question types: radiation, 0 to 10 rating, episode length, frequency. | HANDOFF 1 |
| 3. Two concerns share questions | Built | Each concern gets its own details, and questions name the concern. | None |
| 4. Background is four questions | Built | 17 topics, including hospital stays, remedies, family, tobacco, alcohol, work, vaccinations, diet, sleep, and an opt-in periods and pregnancy section. A tick-box review of 8 body systems. | HANDOFF 1 |
| 5. Medicines and allergies are names only | Built | Separate fields: name, dose, how often, since when, missed doses; substance and reaction. One finding per entry. | None |
| 6. Children, pregnancy, carers | Built, two parts off | A relative or carer can answer, kept as a witness's account. Child and pregnancy paths exist with their own checklists behind `CLINICAL_SCOPE_CHILDREN` and `CLINICAL_SCOPE_PREGNANCY`, both off. | HANDOFF 3 |
| 7. "Exhaustive" has no measure | Built | A completeness count on every history, shown to patient and clinician and tracked in the release evaluation, which fails if a case covers a smaller share or a full interview leaves an expected item unasked. The answer limit is 160 and explains itself. | A live model has not been measured (HANDOFF 6). |
| 8. One patient per installation | Built, off by default | Clinic mode (`CLINICAL_CLINIC_MODE`): staff and clinician accounts, encrypted patient records, visit links, a patient notice, a day list, a read-only clinician view, record deletion and retention, an ABDM export, and an access log. [Decision record](decisions/0007-clinic-mode.md). | HANDOFF 4 and 5 |
| 9. Nothing reviewed, content in code | Half | All clinical content is in content files with a review status, startup checks, [a review sheet](clinical-content.md) and [a sign-off form](clinical-review-form.md): checklists, background, question wordings, condition list, vocabulary, urgent signs. A recorded review is tied to the exact content reviewed. | HANDOFF 1 |

The model contract is `clinical-v10`, which no longer asks for topics in plausible order (HANDOFF 6).

### How this was checked

On December 2, 2026, at the tip of `pilot-ready`: `python3 scripts/check_hardening.py` passed every part (race-detector tests, 25 PostgreSQL tests, web build, lint and 53 unit tests, corpus and property tests, the evaluation scorecard without drift, 14 of 14 mutants killed, documentation checks, and the Docker backend and browser suites with 62 browser tests). `scripts/verify_release.py --baseline-image` passed all 24 stages of the upgrade, rollback and restore drill from tag `v0.2.0-beta.6`, and again from commit `32b5104`, the older baseline the qualification workflow uses. All of it used synthetic data and the test model fixture. No live model was called.

The work after that, on branch `handoff-prep`, is described under HANDOFF below. At its tip the same full check passed again (29 PostgreSQL tests, 112 evaluation runs without drift, 14 of 14 mutants, the Docker backend and browser suites), and the drill from `v0.2.0-beta.6` passed every stage (exit 0, 23 recorded checkpoints) with migration `014_visit_consent.sql`. The drill from `32b5104` was not rerun after that migration was added.

## HANDOFF: what needs the hospital or a person

None of these can be finished without a person outside the project. Each says what is now built, what is still needed, and what changes when it arrives. [What the hospital provides](hospital-onboarding.md) is the same list written for the hospital.

1. **Clinical review of all content.** *Built:* [the review sheet](clinical-content.md); [a sign-off form](clinical-review-form.md) with one row per content file and the questions to put to the reviewer; `go run ./cmd/contentreview status` and `sign`, which record the reviewer, the date and a digest of the content reviewed. The app refuses to start if a file marked reviewed has been edited since, so content cannot stay "reviewed" by accident. *Needed:* the hospital's clinicians read the sheet and sign the form. *Then:* the maintainer makes their changes, runs `sign` for each approved file, bumps the versions in POLICY.md and regenerates the sheet and form. No file may be signed without a named reviewer; today 0 of 25 are.
2. **The hospital's own complaint list.** *Built:* the table to fill in, in [the hospital's list](hospital-onboarding.md). *Needed:* the 8 to 10 most common reasons for a visit in the pilot clinic, with the words patients use. *Then:* add or drop checklists (one file each) and add local wording to `recognizedBy`. The current list is a guess at a general outpatient clinic.
3. **Sign-off before opening children or pregnancy.** *Built:* the three child checklists and the pregnancy checklist are rows on the sign-off form, with a question for the paediatrician and obstetrician. *Needed:* their signatures, and counsel's answer on consent for children. *Then:* set `CLINICAL_SCOPE_CHILDREN=on` or `CLINICAL_SCOPE_PREGNANCY=on` for that installation. Until then both stay off, and such histories are saved without an interview.
4. **Legal and regulatory check.** *Built:* [a brief for counsel](legal-brief-india.md) describing what the software does, where data goes and what is built, with 17 questions on the DPDP Act, the CDSCO medical device software guidance, the telemedicine guidelines and ABDM. In the app: a notice the patient agrees to before starting, recorded per visit with its version; deletion of a patient's record by the owner; automatic deletion a set number of days after the last visit; the clinic's name and records contact. *Needed:* counsel's answers and the final notice wording. The brief's regulatory summary is from secondary sources and is unverified. *Then:* the changes in the brief's last table. Not built: a patient's own access to their record after the visit link expires, breach-report tooling, a grievance channel.
5. **ABDM FHIR profile mapping.** *Built:* [an ABDM outpatient consultation record export](abdm.md) (DocumentBundle, OPConsultRecord, Patient with record number and ABHA identifiers, Encounter, and one resource per medicine, allergy and family condition the patient reported), and an ABHA field on the patient record. The official HL7 validator accepts it as valid FHIR R4. *Needed:* validation against the ABDM profile package, which was not downloaded (commands in the ABDM document), and the hospital's own ABDM registration and gateway to send anything. *Then:* fix what the validator reports; choose `HealthDocumentRecord` instead if the hospital's system wants documents.
6. **Live model re-test of contract `clinical-v10`.** Not run: it needs credentials and spends money, and the maintainer must approve it. The release evaluation now includes full interviews, so the live run measures finished histories too. Commands, with synthetic cases only:
   1. `MODEL_LIVE_KIND=openai MODEL_LIVE_MODEL=<model> OPENAI_API_KEY=<key> go run ./cmd/evaluate -live -release -repeat 3 -out build/live-v10-<model>.json` (or `MODEL_LIVE_KIND=anthropic` with `ANTHROPIC_API_KEY`).
   2. `python3 scripts/check_scorecard.py build/live-v10-<model>.json`
   3. Check that no topic list is rejected for ordering, that no full interview leaves an expected item unasked, and that rejection reason codes have not risen against the last live baseline, then record the result in `docs/verification-log.md`.

   With the test model, one repetition of the release run makes 366 model calls across the four arms. A live model may be called more often, because it can propose more follow-up questions. Run one repetition first to see the cost.
7. **The model the clinic may use.** A personal ChatGPT sign-in is not suitable for patients' words. *Built:* the patient notice names the destination before they start; any OpenAI-compatible endpoint, including one the hospital hosts, can be selected. *Needed:* a provider the hospital approves, with a data agreement, or a locally hosted model, and counsel's answer on transfers abroad. *Then:* the owner selects it in Model settings, and item 6 is run against it.
8. **Language.** The pilot is English only by decision. *Built:* when an answer, draft or diary entry contains words in a script other than Latin, the app keeps it and warns the patient and the clinician that it was not checked for urgent signs (`unread_language`, policy `development-7`). *Not possible to detect:* another language typed in English letters. *Needed:* the hospital's view of how many patients English excludes and which language matters most. Hindi or a regional language needs its own urgent signs, negation rules, clinical review and safety testing, not a translation of the screens.

### Also closed since the first check

- **The app finishes its own questions.** If the model answered "not enough information" during an interview, the app went to the review with its own remaining questions unasked. It now asks them first.
- **Completeness is measured on finished interviews.** The release evaluation has a full-interview arm, answered to the end. The 18 full interviews that no urgent warning interrupted covered 556 of the 587 items the app expects, with none unasked, and a run that leaves one unasked fails.
- **Patient records can be deleted**, by the owner or by the retention period.
- **The drill was rerun from the qualification workflow's baseline** and passed.

## Original order of work (kept for the record)



1. **Agree the top complaints with the hospital.** Ask the partner for the 8 to 10 most common reasons for a visit in the pilot clinic. This sets the scope of everything below.
2. **Move the checklists into reviewable content files.** Done on December 1, 2026: see [the review sheet](clinical-content.md). One file per kind of concern: required details, pertinent negatives, red flags, each with its review status and reviewer. Clinicians review a document, the app loads it, and POLICY.md records the version. This closes gap 9 and makes gaps 1 and 2 a content task.
3. **Per-concern tracking and the missing question types.** Done on December 1, 2026 (pathway `adult-development-v5`); pertinent negatives are still open. (gaps 2 and 3): radiation, duration, frequency, severity scale, and named concerns in every question.
4. **Structured background sections and a review of systems.** Done on December 1, 2026 (`background-development-v1`); menstrual and obstetric history, vaccinations, diet and sleep are still open, and medicine detail is a fuller prompt, not separate fields. (gaps 4 and 5): family, social, medicine detail, allergy reaction, review of systems, with "none" and "skip" on every item.
5. **A thorough mode with a completeness score.** Done on December 1, 2026: the full interview is the default, and every history carries a completeness count (`completeness-1`). The count is not yet in the release evaluation. (gap 7): sections, progress, and a per-history score against the reviewed checklist, shown to the doctor and tracked in the evaluation.
6. **Multi-patient deployment and the doctor's view** (gap 8), sized separately.
7. **Scope** (gap 6): decide with the hospital whether the first pilot is adults only. Children and pregnancy each need their own reviewed content.

Steps 2 to 5 can be built and tested with synthetic cases before the hospital's clinicians are available; their review then replaces the development labels.
