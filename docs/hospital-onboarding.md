# What the hospital provides before a pilot

December 21, 2026. This workbook identifies required site decisions. Open engineering and clinical issues are tracked in the [release decision](v1/decision.md). Use [fictional task cards](v1/acceptance.md) for review. No participant recruitment, pilot enrollment, transfer of clinical information or use with real records is authorized. Before an approved exercise, rehearse staff departure, outstanding [rechecks](v1/follow-up.md), incident handling and [recovery](v1/site.md).

## 1. The clinic's most common reasons for a visit

In the fictional rehearsal, check the [daily list and notice states](v1/safety.md#reading-notice-states) against the history, printed brief and downloads. Include a corrected entry, a limitation in language coverage and a current emergency. Confirm the front desk sees only visit status and scheduling details.

**Who:** the head of the pilot clinic. **Hand back:** this table, filled in for the 8 to 10 most common reasons.

| Reason for visit | Words people use for it (English, and local words written in English letters) | Roughly how many per week | Anything staff must always ask |
| --- | --- | --- | --- |
| | | | |

**Then:** the maintainers add or drop checklists (one file each) and add the words people use to the "recognised by" patterns. The 16 adult checklists today are a guess: cough and breathing, headache, abdominal pain, dizziness, bowel change, eye appearance, nail change, fever, chest pain, joint pain, back pain, urinary symptoms, skin rash, weakness or fatigue, and follow-ups for diabetes and high blood pressure.

## 2. Clinical review

**Who:** one or more of the hospital's doctors; a paediatrician and an obstetrician for the child and pregnancy checklists. **Read:** [the review sheet](clinical-content.md). **Hand back:** [the sign-off form](clinical-review-form.md), one decision per row, signed, with changes written on the review sheet.

**Then:** the maintainers make the changes, record each approved file with the reviewer's name, registration and date, and the app stops showing "development, not clinically reviewed" for that file. A file changed after sign-off goes back to unreviewed until it is signed again: the app enforces this.

Allow about a day of a clinician's time for the adult content. Review can be done a few checklists at a time; the pilot can start with only the reviewed ones if the hospital prefers.

## 3. Children and pregnancy

Child and pregnancy-related histories remain history-only, including after an upgrade. Sign-off on the form is one input to a future review. This release cannot open either pathway. Leave both legacy settings empty. Obtain separate specialist, consent, validation and site decisions for each population before a future release. See [scope and rollback](decisions/0015-interview-scope.md) and [the legal brief](legal-brief-india.md).

## 4. Legal and regulatory

**Who:** the hospital's counsel. **Read:** [the legal brief](legal-brief-india.md). **Hand back:** answers to its questions, and the wording of the visit notice. **Then:** the changes listed in the brief's last table.

## 5. The model provider

Users’ words are sent to a language model to choose follow-up questions. **Decide:** which provider, under what data agreement, and in which country it processes; or a model the hospital hosts itself, which sends nothing outside. A personal ChatGPT sign-in is not suitable. **Then:** the operator selects it in **Model settings**, and the maintainers run the live re-test against it with synthetic cases only (commands in [the gap analysis](history-gap-analysis.md)). Budget for that test's model usage.

## 6. Settings to choose

| Setting | Decide |
| --- | --- |
| `CLINICAL_CLINIC_NAME` | The name people see in the notice |
| `CLINICAL_CLINIC_CONTACT` | Who a person asks to see, correct or delete their record |
| `CLINICAL_PATIENT_RETENTION_DAYS` | How long after the last visit a record is kept (with counsel) |
| `CLINICAL_EMERGENCY_CONTACT` | What an urgent warning tells the person to do at this hospital |
| Backup retention | To match the record retention |
| Who is the installation owner | One accountable person: holds the keys, creates accounts, deletes records |

## 7. ABDM

**Tell us:** whether the hospital is a registered Health Information Provider, which record types its system accepts, and whether it wants visit histories in ABDM at all for the pilot. **Then:** see [the ABDM export](abdm.md). A clinician can already download a history as an ABDM outpatient record file. Sending it through ABDM needs the hospital's own integration.

## 8. Language

The pilot is English only. People who cannot write English need a relative, carer or staff member to answer with them; the app records who answered. If a person types in another script (Hindi in Devanagari, Tamil, Bengali, Urdu and so on), the app keeps the answer and warns the person and the clinician that it was not checked for urgent signs. The app can flag some Hindi typed in English letters. It missed 9 of 300 fictional samples in the [second wording check](v1/safety.md#regional-language-detection--series-2). This notice does not check urgent signs in Hindi. Ask people to answer in English or get help. Record how many people this excludes and which language matters most. Adding a language is new safety content (urgent signs, negation, review by a clinician fluent in it), not a translation of the screens.

## 9. Running it

Before any clinical use: HTTPS on a hospital-controlled network, a tested backup and restore, staff accounts for each person (no shared sign-ins), and a rehearsal with staff acting as fictional visit users. See [the operator guide](operator-guide.md).

### Additional review for the 1.0 engineering candidate

Rehearse the [single-answer check](v1/follow-up.md#review-one-confirmed-answer) with separate fictional clinician and visit accounts. Confirm who has the device, refresh on both sides, then change the assignment and verify that the old request stays closed. Provide a direct contact for unresolved questions.

Include the [link mapping](../internal/clinical/content/in-guidance.json) in section 2 review. Check each broad checklist and age group against the intended local workflow, including situations where displaying a link could imply an unsupported condition. Confirm the publisher URL, population, rights, language and reassessment date. Verify links by hand from a separate workstation without any health information. Record gaps and removals on the [review form](clinical-review-form.md). An operator enabling a library version has no authority to sign a clinical checklist. Review [delegated roles and link expiry on upgrade](v1/delegation.md) with the site owner.
