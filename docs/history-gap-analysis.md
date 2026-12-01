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

## Suggested order of work

1. **Agree the top complaints with the hospital.** Ask the partner for the 8 to 10 most common reasons for a visit in the pilot clinic. This sets the scope of everything below.
2. **Move the checklists into reviewable content files.** Done on December 1, 2026: see [the review sheet](clinical-content.md). One file per kind of concern: required details, pertinent negatives, red flags, each with its review status and reviewer. Clinicians review a document, the app loads it, and POLICY.md records the version. This closes gap 9 and makes gaps 1 and 2 a content task.
3. **Per-concern tracking and the missing question types.** Done on December 1, 2026 (pathway `adult-development-v5`); pertinent negatives are still open. (gaps 2 and 3): radiation, duration, frequency, severity scale, and named concerns in every question.
4. **Structured background sections and a review of systems.** Done on December 1, 2026 (`background-development-v1`); menstrual and obstetric history, vaccinations, diet and sleep are still open, and medicine detail is a fuller prompt, not separate fields. (gaps 4 and 5): family, social, medicine detail, allergy reaction, review of systems, with "none" and "skip" on every item.
5. **A thorough mode with a completeness score.** Done on December 1, 2026: the full interview is the default, and every history carries a completeness count (`completeness-1`). The count is not yet in the release evaluation. (gap 7): sections, progress, and a per-history score against the reviewed checklist, shown to the doctor and tracked in the evaluation.
6. **Multi-patient deployment and the doctor's view** (gap 8), sized separately.
7. **Scope** (gap 6): decide with the hospital whether the first pilot is adults only. Children and pregnancy each need their own reviewed content.

Steps 2 to 5 can be built and tested with synthetic cases before the hospital's clinicians are available; their review then replaces the development labels.
