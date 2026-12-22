# Development warning policy v1

These rules have not undergone clinical review or validation. They cover a narrow sample of wording. Their silence cannot establish that a user can wait or that an emergency has been excluded.

An affirmative user response to the explicit current emergency question immediately displays an application-controlled message. Selected current first-person descriptions of breathing difficulty, chest symptoms, bleeding, sudden neurologic symptoms or suicidal intent can raise the same interruption. The program also accepts a model-suggested warning with an exact active user quotation and checks its surrounding context. Neither a subsequent routine answer nor an assessment can dismiss a previously displayed warning. Correcting its source records a new history version and retains the warning and resolution in the report. Urgency has no numerical relationship to the ranking. A user can review and export an incomplete history and explicitly request an estimate for a confirmed, supported history with an active warning.

Source for the choice of example signs: [American College of Emergency Physicians, Know When to Go](https://www.emergencyphysicians.org/article/know-when-to-go/know-when-to-go-overview) and [US National Library of Medicine, Recognizing medical emergencies](https://medlineplus.gov/ency/article/001927.htm). These references do not validate this software. English context matching only handles a subset of denials, uncertainty, timing and subject changes. It can miss urgent situations or interrupt unnecessarily. The initial tests are software regressions. Review of intended use, the actual rules, wording, sources and localized escalation pathways is needed before public real-world use.

## Development policy v2 and candidate interview pathways

Stored v1 warnings retain their original policy identifier. Version `development-2` adds selected sudden neurologic and severe abdominal symptom descriptions, with the same context checks and independent explicit emergency screen. Each of the four `adult-development-v2` pathways supplies topics for the interviewer based on the user's own current wording. Mixed concerns can match more than one pathway. The pathways cover respiratory symptoms, headache, abdominal symptoms and dizziness. They have not received professional review and do not establish urgency or exclude a diagnosis. [CDC stroke signs](https://www.cdc.gov/stroke/signs-symptoms/index.html) · [ACEP emergency symptom examples](https://www.emergencyphysicians.org/article/know-when-to-go/know-when-to-go-overview)

The upload screen locally checks for a printed critical flag or an explicit urgent instruction. An active report warning identifies the precise row and asks the reader to check the original and contact the issuing service. Conditional safety-net instructions, a routine H/L flag, a numeric result alone and a known third-party report do not trigger this rule. An uncertain OCR reading can produce a preliminary warning. Changing the owner or correcting the specific source retains the earlier warning record. Withdrawing permission to send a row never clears an unresolved warning.

The report-guided questions use locally reviewed entries and current user input. A dated relevant sample can raise a timing question. A disputed source, uncertain transcription or comparable same-date measurements can raise a clarification. The user may decline, stop, or choose review. The report demo illustrates a fictional urinary symptom and selected urine test row. Broader use needs clinical evaluation. [Understanding laboratory results](https://medlineplus.gov/lab-tests/how-to-understand-your-lab-results/) · [NIDDK adult bladder infection symptoms](https://www.niddk.nih.gov/health-information/urologic-diseases/bladder-infection-uti-in-adults/symptoms-causes)

## Visible changes and development policy v3

User-reported new yellowing of the whites of the eyes can interrupt the interview with an urgent advice message. The warning uses the person's words, can remain active in an export, and takes priority over a request for a photo. Lighting and a photograph cannot establish or exclude jaundice. Nail distribution, progression, local injury, and usual activity are interview topics. An inward curve reported by a user does not establish a cause. These development rules need independent clinical review. [NHS jaundice](https://www.nhs.uk/conditions/jaundice/) · [MedlinePlus nail abnormalities](https://medlineplus.gov/ency/article/003247.htm)

## Development policy v4: one context engine and two warning levels

Version `development-4` replaces the earlier clause-wide checks with one context engine (`context.go`). The safety screen, the finding validator, pathway matching and contradiction checks all use it. These rules have not undergone clinical review. They are development content.

- **Scoped negation.** A word such as "no", "never" or "without" applies only to the words it governs, up to a clause break, so "I have chest pain and no fever" still warns. Lists such as "no fever, chills, or difficulty breathing" stay negated. Phrases like "isn't going away", "can't move my wrist without pain", "no appetite" and "not until today" are not denials.
- **Who the words are about.** In the user's own words, "my mother", "he" and "she" mean someone else. In a witness account, "he", "she" and "my wife" mean the user, and "I" means the witness.
- **Past, hypothetical and uncertain.** Remote history ("years ago", "as a child", "in 2019") raises no warning. A recent past event ("last week", "three days ago") raises a "check this" warning. A problem that is back now ("again", "came back", "still") counts as current. "What if", "in case" and "signs of" mark a hypothetical, but "What if this is a heart attack?" and "If I lie down I can't breathe" do not. Uncertainty never removes a warning.
- **Wider vocabulary.** The screen covers more ways to describe breathing difficulty, chest pain, stroke signs, fainting and seizures, suicidal thoughts and self-harm, overdose and poisoning, bleeding, severe allergic reactions, severe abdominal pain, sudden headache with a stiff neck or fever, and others. A plain "yes" to a question about one of these counts as reporting it.
- **Two warning levels.** "Seek local emergency care immediately" interrupts the interview. "Get this checked promptly" stays visible and lets the interview continue. It is used for recent past events, some signs that need a prompt check (such as a swollen calf), and model flags that the app's own reading disagrees with.
- **Model flags.** A model's urgent flag needs only an exact quote from a substantive user statement. It never fails a turn. The app chooses the level and the wording. A model can never clear a warning.
- **Every input.** Answers, corrections, diary saves, witness accounts, visual notes, report passages and review notes, dictation drafts, return-visit clarifications, reconciliation notes and outcomes all pass through the same screen.

The regression corpus in `testdata/corpus` (650 synthetic sentences) passes with no missed urgent sentence. Held-out sets written after the rules show the limits of keyword rules: before tuning, the rules missed 24 of 34 urgent sentences in the first held-out set and 20 of 27 in the second. Silence from these rules never means a person can wait. The explicit emergency question and the model's flags remain essential, and clinical review is still required.

## Development policy v5: red-flag questions, completeness and question intents

Version `development-5` and pathway version `adult-development-v4` move more of the interview under the application's control. All of this is development content. It has not been clinically reviewed.

- **Red-flag questions.** For each active pathway the app asks its own safety questions before the history review: for example "Have you coughed up any blood?" for respiratory symptoms, or "Did this headache come on suddenly and severely, reaching its worst within about a minute?" for a headache. A yes raises the emergency warning without asking the model. "Not sure" is listed for the clinician. Any red flag still unanswered appears on the review screen and in the confirmed summary.
- **Completeness.** Each pathway lists what the app expects, such as onset, course, severity, character, location, triggers, prior episodes and medicine changes. The user's own words, or an earlier question, can already cover an element. The app asks the rest in its own wording before review. If the user stops early, the gaps stay listed in the app's words; the model cannot remove them.
- **Question intents.** The model names an intent from the application catalog (`intents.go`) and the app writes the question, the choices and the "Why this question?" text. A free-text question is a fallback with stricter checks, and its choices may not name a symptom or urgent sign the user hasn't reported.
- **Question budget.** The model may ask at most 12 questions in one encounter. After that its proposed question becomes an open item.
- **Safety questions while a warning is active.** Answering no or not sure to a red-flag question on the review screen keeps the review open even when an earlier emergency warning is active. A yes still raises a new warning and pauses the interview.
- **Urgent signs the app records.** A finding the app records from urgent words is titled with its vocabulary term when the urgent-sign rules still recognize that term ("face drooped" becomes "Facial droop", vocabulary `development-2`), and otherwise with the user's words. The review marks it as an urgent sign the app recognized. Development content, not clinically reviewed.
- **"They" in the user's own words** (`validator-3`). When the app checks the model's findings, "they" or "them" with no person named before it, in the answer or in the question it answers, is read as the user's own symptoms: "They have become more frequent" about headaches. A relative or a family question keeps it someone else's. Screening for warnings still reads a bare "they" as someone else. Development content, not clinically reviewed.
- **Concept vocabulary.** Findings are mapped to a plain term with an ICD-10-CM code where one is well established (`vocabulary.go`, `development-1`), so contradiction checks compare synonyms as one finding.

## Where the pathway content lives

Since December 2026 each pathway's checklist is one file under `content/pathways/`: the words that select it, the details the app requires, its safety questions, the dangerous causes it tells the user to raise, and the guidance given to the model. The move changed no content; pathway version `adult-development-v4` and policy `development-5` still apply. [The review sheet](../../docs/clinical-content.md) shows the same content for clinical review and is checked against the files by a test.

Every file is marked `development`. A file may be marked `reviewed` only with a named reviewer and a date, and the app refuses to start if a file is malformed, names an unknown detail or condition, or claims a review without both. No file has been clinically reviewed.

## Pathway version adult-development-v5: per-concern details and four more question types

All of this is development content. It has not been clinically reviewed.

- **Each concern gets its own details.** When a user reports more than one kind of concern, the app expects every required detail once per concern and names the concern in its question ("When did your headache start?"), using the `askAs` wording in that concern's content file. An answer counts toward the concern its question or its own words name; an answer that names none counts toward the first concern. With a single concern nothing changes. A recent medicine change is still asked once for the whole history.
- **Four more question types.** Whether it spreads (radiation), a 0 to 10 rating at its worst (intensity), how long each episode lasts (duration) and how often it happens (frequency). The model can choose them, and the app can require them.
- **Longer checklists.** Headache now also requires location and intensity; abdominal concerns character and radiation; dizziness duration; bowel changes frequency. Histories recorded under `adult-development-v4` keep that version.

## Background version background-development-v1: more background topics and a review of systems

All of this is development content in `content/background.json`. It has not been clinically reviewed.

- **Six more background topics** in a full interview: past hospital stays; traditional, herbal or home remedies; conditions in close family; tobacco, smoked or chewed; alcohol; and work. The medicine prompt now asks for dose, frequency and start, and the allergy prompt for what the reaction was. Short, return, report-first and demonstration visits keep the original four topics.
- **Family answers are about relatives.** A symptom or condition written in answer to the family question is read as someone else's: it raises no warning about the user, opens no checklist, and a finding from it must have the subject `family`. A clause that says "I" or "my" (other than "my mother" and the like) is still read as the user's own and is screened as usual. This is a deliberate exception to "a bare urgent phrase is the user's own": in that box a bare "stroke" is far more likely a relative's.
- **Review of systems.** At the end of a full interview the app asks about eight body systems, one at a time, as tick boxes ending in "None of these". Each ticked symptom is recorded by the app as the user's own report for the past month, and the answer goes through the urgent screen exactly as the same words typed would. "None of these" is recorded as one denial that names the listed symptoms. The model may not add findings to a ticked answer. A ticked symptom does not start that symptom's checklist; whether it should is an open clinical question.

## Completeness count (completeness-1)

For every history the app counts what its own lists expect against what it has: the required details and safety questions of each matched checklist, the background topics, and in a full interview the body systems. Each item is answered (including "none" and "does not apply"), asked and not answered ("not sure" or a skip), or not asked.

The count is shown to the user at review and in the report, and to the clinician in the brief and the FHIR export, always with the statement that it counts questions against lists that have not been clinically reviewed and does not measure how good the history is. A concern that matches no checklist says so, because nothing about the concern itself can be counted. The count never changes a warning, a question or what the user may do.

## All clinical content is in content files

Since December 2026 the question wordings (`questions.json`), the condition list (`conditions.json`), the symptom vocabulary (`vocabulary.json`) and the urgent signs (`urgent-signs.json`) are content files beside the checklists and the background questions. The move changed no content: the loaded tables were compared before and after and were identical, and the versions `development-5`, `development-1` (conditions) and `development-2` (vocabulary) still apply. Each file carries a review status, is checked when the program starts, and appears on [the review sheet](../../docs/clinical-content.md). Every file is marked `development`.

## Pathway version adult-development-v6: sixteen checklists, fuller details and related-symptom questions

All of this is development content. It has not been clinically reviewed. The choice of complaints is a guess at a general outpatient clinic in India and should be replaced by the pilot hospital's own list.

- **Nine more checklists:** fever, chest pain, joint pain, back pain, urinary symptoms, skin rash, weakness or fatigue, and follow-up visits for diabetes and for high blood pressure. Each has required details, safety questions, related-symptom questions and dangerous causes. Condition list `development-2` adds the conditions they name.
- **Fuller required details.** Every checklist now requires each part of a symptom history that applies to it: onset, location, duration, character, what makes it worse or better, radiation, frequency, severity or a 0 to 10 rating, associated symptoms, course, earlier episodes, and where relevant exposures, what has been tried and medicine changes.
- **Related-symptom questions.** Each checklist lists yes/no questions about related symptoms, such as "Have you had a fever with this?". The app asks them after the safety questions and required details. A yes is recorded as the user's own reported finding and a no as an explicit denial; "not sure" records nothing. A yes raises no warning by itself: questions whose yes needs urgent care are safety questions instead. The model may not add findings to these answers.
- **Chest pain.** Chest pain that is present now still raises the emergency warning and interrupts the interview, so its checklist mostly applies to pain that has passed. What was not asked is listed for the clinician.
- **Answer limit.** An interview may hold 160 answers, up from 64, so that a full interview with two concerns can finish. The model's own question limit and the size limit on what the model reads are unchanged. If the limit is reached the app says so.

## Background v3, structured entries, carers, and the child and pregnancy paths (pathway version development-v7)

All of this is development content. It has not been clinically reviewed.

- **More background topics** in a full interview: adult vaccinations, usual diet and sleep, and a periods and pregnancy section. That section opens with "Do questions about periods and pregnancy apply to you?"; the three questions after it are asked only after "Yes, they apply to me". A no, a skip or "not sure" leaves them out and they are not counted as missing.
- **Separate fields for medicines and allergies.** Each medicine is entered with a name and, optionally, dose, how often, since when and missed doses; each allergy with what it is and what happened. The app writes the entries out as the answer, so they go through the urgent screen like typed words, keeps the fields with the answer, and records one finding per entry itself. The user can still answer in their own words instead.
- **A relative or carer answering.** Intake can record who is answering when it is not the person attending. Every answer then carries that person and is read as a witness's account: "he" and "she" are the person attending, "I" and "my" are the carer, so the carer's own symptoms do not warn about the person attending or open a checklist. Findings are marked as a witness observation. The questions are still worded "you"; the interview tells the carer to answer about the person attending.
- **Children and pregnancy-related concerns stay history-only.** The server keeps [both specialist interviews closed](../../docs/decisions/0015-interview-scope.md) on intake and on load, including after an upgrade. Deterministic engineering fixtures can still exercise three child checklists and one pregnancy checklist. They leave out tobacco, alcohol, work and period questions for young children. Adult thresholds, warnings and background questions have no specialist clearance. Neither a legacy switch nor a historical permission authorizes a new interview.
- **Model contract `clinical-v10`** no longer asks the model for topics "in plausible order": it says the order carries no meaning. No live model has been run against it.

## Development policy v6

Version `development-6` records two changes to who a warning is about, both described above. No urgent sign was added or removed.

- An answer to the family-history question is read as about relatives, so a bare urgent phrase there raises no warning about the user unless the clause says "I" or "my".
- When a relative or carer answers for the person attending, "he" and "she" are the person attending and "I" and "my" are the carer, as for a witness's account.

Warnings stored under earlier versions keep their original policy identifier. These rules have not undergone clinical review.


## The app finishes its own questions (December 2, 2026)

During an interview a model may answer "ask", "review" or "insufficient". Until now only "review" let the app go on to its own remaining questions; "insufficient" ended the interview with those questions unasked. Now anything other than a question from the model hands over to the app's own list: opening details, background, safety questions, required details, related symptoms and the review of systems. The model's open items are kept as before. No content, wording or warning rule changed, so no version changed.

## Development policy v7: answers the urgent screen cannot read

The urgent signs are English wording. Version `development-7` adds one rule, `unread_language`: when an answer contains three or more letters in a script other than Latin (for example Devanagari, Tamil, Bengali or Arabic), the app keeps the answer and shows a **check** warning saying that part was not checked for urgent signs, that the user should tell clinic staff or seek emergency care if it may be urgent, and that answers should be in English. The interview continues, and the clinician's copy shows the warning, so nobody reads the history as screened when part of it was not.

The rule cannot detect another language written in Latin letters, such as Hindi typed in English letters. Those words are still not screened and nothing says so. No urgent sign was added or removed. Warnings stored under earlier versions keep their original policy identifier. This rule has not undergone clinical review.

## Development policy v8 · language limitations

The v7 script check remains. A separate local wording check raises the same non-interrupting limitation notice for some Romanized Hindi. See the versioned language content file and clinical review sheet. The warning quotes the original words even for a denial. It conveys no assertion about the symptoms. An English emergency match still interrupts. This feature does not translate, perform an urgency screen in Hindi or detect every unsupported language. Historical warnings keep their original version and message. Review with fluent clinicians and bilingual users is outstanding.

## Proposal validation · development · 2026-12-21

The clinical-v11 prompt and validator-5 require a normalized positive label to refer to its own source. Unknown external labels undergo an additional check before acceptance. Timing alone may support a timing detail. A quoted affirmative answer to a specific binary question can depend on that question. Preserve the original reply and display the source. The checks are lexical heuristics with known omissions and ambiguity. A valid span does not demonstrate semantic entailment. Warnings still use their own rules. The [first live engineering comparison](../../docs/v1/live.md) used v10 and failed. Independent review of both findings and omissions remains required.

Validator-6 checks additional labels, including uncertain and denied details, through a narrower set of source phrases. Explicitly named sites cannot be replaced based on shared words like pain. A short predicate can depend on its source sentence. Multi-part replies, references to a different answer and inferred timing are particularly prone to error. These heuristics have [documented omissions](../../docs/v1/alignment.md) and no clinical approval. Preserve the original answer, rejection reason counts and warning behavior. Do not treat an omitted detail as a denial.

## Link directory · in-guidance-development-1

The application may offer a locally stored link to a publisher from the signed-in brief. The directory maps broad checklists only. It has its own development review in in-guidance.json. A link has no evidentiary weight, cannot support a quotation and is absent from all model tasks. Changes to this directory require a new review and version. No policy, warning pattern, question selection or grading criteria changed.

## Concurrent notices and earlier episodes

Language coverage and urgency are separate checks. Preserve the language limitation alongside an emergency, on draft review and for older or corrected words. A recent explicit affirmative emergency answer takes precedence over a time estimate. No vocabulary, age cutoff, time interval or urgency threshold changed. See [L10–12 and known misses](../../docs/v1/safety.md#notice-delivery).

A selected diary episode retains a dated copy of its original notice. The copy is historical, has no correction and cannot supply a current answer or trigger a model request. Screen the visit independently. A warning linked to a selected episode can therefore appear alongside a current warning. Older records without a stored notice cannot reconstruct it. The changes require review before use.
Use the intake emergency message immediately after an explicit affirmative response on the diary, correction and quick safety screens, including while saving. Show the configured contact if present. The local display does not assert that the server accepted the answer. Check the stored revision after reconnecting.

## Development policy v9

[Warning delivery](../../docs/decisions/0014-warning-delivery.md) retains the development-8 vocabulary, language rules, source limits and two priority levels. Match horizontal space variants and retain original positions. Prefer a current interruption over a prompt for an earlier identical phrase. Screen corrections and report sources independently. A revised ownership declaration does not retract the user's own warning. No change to clinical review status. No retrospective reinterpretation of stored decisions.

## Development policy v10 · 22 December 2026

This unreviewed English development version adds wording for sudden balance, coordination, vision and comprehension changes, chest pressure and squeezing, rapid breathing, difficulty talking due to breathlessness, color change, swelling and swallowing trouble. See the [CDC stroke signs](https://www.cdc.gov/stroke/signs-symptoms/index.html), [AHA chest symptoms](https://www.heart.org/en/health-topics/heart-attack/warning-signs-of-a-heart-attack), [NHS breathing difficulty](https://www.nhs.uk/symptoms/shortness-of-breath/), [anaphylaxis](https://www.nhs.uk/conditions/anaphylaxis/) and [sepsis](https://www.nhs.uk/conditions/sepsis/). These sources informed examples only. Independent review must address sensitivity and excess interruptions before clinical use.

A complete first-person activity clause followed by an observed symptom can describe a repeatable trigger. A denial of rapid breathing ending the sentence is distinct from breathing stopping. Review these boundaries with the content files and context engine on every revision. Validator-8 expands an exact predicate only to a matching complete answer and rechecks it for redaction and corrections. Clinical-v12 asks for separate findings, exact denials, limitations and chronology. No new drug attribution or severity inference. Earlier warnings remain historical.
