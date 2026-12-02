# What the hospital provides before a pilot

December 2, 2026. For the design-partner hospital. Each item says who it needs, what to hand back, and what happens next. Nothing here can be finished without the hospital; everything that could be built without it is built.

## 1. The clinic's most common reasons for a visit

**Who:** the head of the pilot clinic. **Hand back:** this table, filled in for the 8 to 10 most common reasons.

| Reason for visit | Words patients use for it (English, and local words written in English letters) | Roughly how many per week | Anything staff must always ask |
| --- | --- | --- | --- |
| | | | |

**Then:** the maintainers add or drop checklists (one file each) and add the patients' words to the "recognised by" patterns. The 16 adult checklists today are a guess: cough and breathing, headache, abdominal pain, dizziness, bowel change, eye appearance, nail change, fever, chest pain, joint pain, back pain, urinary symptoms, skin rash, weakness or fatigue, and follow-ups for diabetes and high blood pressure.

## 2. Clinical review

**Who:** one or more of the hospital's doctors; a paediatrician and an obstetrician for the child and pregnancy checklists. **Read:** [the review sheet](clinical-content.md). **Hand back:** [the sign-off form](clinical-review-form.md), one decision per row, signed, with changes written on the review sheet.

**Then:** the maintainers make the changes, record each approved file with the reviewer's name, registration and date, and the app stops showing "development, not clinically reviewed" for that file. A file changed after sign-off goes back to unreviewed until it is signed again: the app enforces this.

Allow about a day of a clinician's time for the adult content. Review can be done a few checklists at a time; the pilot can start with only the reviewed ones if the hospital prefers.

## 3. Children and pregnancy

Both are switched off. With them off, a history for a child or a pregnancy-related concern is saved without an interview. **To switch either on:** the specialist signs the relevant rows of the form, and the hospital's counsel answers the question about consent for children in [the legal brief](legal-brief-india.md). The operator then sets `CLINICAL_SCOPE_CHILDREN=on` or `CLINICAL_SCOPE_PREGNANCY=on`.

## 4. Legal and regulatory

**Who:** the hospital's counsel. **Read:** [the legal brief](legal-brief-india.md). **Hand back:** answers to its questions, and the wording of the patient notice. **Then:** the changes listed in the brief's last table.

## 5. The model provider

Patients' words are sent to a language model to choose follow-up questions. **Decide:** which provider, under what data agreement, and in which country it processes; or a model the hospital hosts itself, which sends nothing outside. A personal ChatGPT sign-in is not suitable. **Then:** the operator selects it in **Model settings**, and the maintainers run the live re-test against it with synthetic cases only (commands in [the gap analysis](history-gap-analysis.md)). Budget for that test's model usage.

## 6. Settings to choose

| Setting | Decide |
| --- | --- |
| `CLINICAL_CLINIC_NAME` | The name patients see in the notice |
| `CLINICAL_CLINIC_CONTACT` | Who a patient asks to see, correct or delete their record |
| `CLINICAL_PATIENT_RETENTION_DAYS` | How long after the last visit a record is kept (with counsel) |
| `CLINICAL_EMERGENCY_CONTACT` | What an urgent warning tells the patient to do at this hospital |
| Backup retention | To match the record retention |
| Who is the installation owner | One accountable person: holds the keys, creates accounts, deletes records |

## 7. ABDM

**Tell us:** whether the hospital is a registered Health Information Provider, which record types its system accepts, and whether it wants patient histories in ABDM at all for the pilot. **Then:** see [the ABDM export](abdm.md). A clinician can already download a history as an ABDM outpatient record file. Sending it through ABDM needs the hospital's own integration.

## 8. Language

The pilot is English only. Patients who cannot write English need a relative, carer or staff member to answer with them; the app records who answered. If a patient types in another script (Hindi in Devanagari, Tamil, Bengali, Urdu and so on), the app keeps the answer and warns the patient and the clinician that it was not checked for urgent signs. **It cannot detect Hindi or another language typed in English letters**, so front desk staff should tell patients to answer in English or ask for help. **Tell us:** what share of patients this excludes, and which language matters most. Adding a language is new safety content (urgent signs, negation, review by a clinician fluent in it), not a translation of the screens.

## 9. Running it

Before the first patient: HTTPS on a hospital-controlled network, a tested backup and restore, staff accounts for each person (no shared sign-ins), and a rehearsal with staff acting as patients. See [the operator guide](operator-guide.md).
