# Clinical review sign-off form

Generated from the content files. Do not edit by hand: run `UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet`.

For the reviewing clinician. Read each part in [the review sheet](clinical-content.md), then mark one decision per row. "Approve" means the content may be shown to patients at this hospital without the "development, not clinically reviewed" label. Write changes on the review sheet itself. A row left blank stays development content.

The reference in the last column identifies the exact content you read. If the content changes after you sign, the app stops treating it as reviewed until it is reviewed again.

| Content | File | Now | Decision (approve / approve with changes / not approved) | Reference |
| --- | --- | --- | --- | --- |
| Checklist: Abdominal pain | `pathways/abdominal.json` | development |  | `8f6256176171` |
| Checklist: Back pain | `pathways/back_pain.json` | development |  | `660b6d3e8e27` |
| Checklist: High blood pressure follow-up | `pathways/blood_pressure_followup.json` | development |  | `0f900a67d176` |
| Checklist: Bowel changes | `pathways/bowel_change.json` | development |  | `deb30e37494d` |
| Checklist: Chest pain | `pathways/chest_pain.json` | development |  | `91a2a91a3f14` |
| Checklist: Cough or breathing in a child | `pathways/child_breathing.json` | development |  | `4e1e60f5167e` |
| Checklist: Fever in a child | `pathways/child_fever.json` | development |  | `34843d12ee1f` |
| Checklist: Vomiting, diarrhea or tummy pain in a child | `pathways/child_gut.json` | development |  | `b791ae27679b` |
| Checklist: Diabetes follow-up | `pathways/diabetes_followup.json` | development |  | `a25e38eeebb9` |
| Checklist: Dizziness | `pathways/dizziness.json` | development |  | `b881a96419a7` |
| Checklist: Eye appearance | `pathways/eye_appearance.json` | development |  | `4c4ce9cf7970` |
| Checklist: Weakness or fatigue | `pathways/fatigue.json` | development |  | `0aa7da681a99` |
| Checklist: Fever | `pathways/fever.json` | development |  | `6a1bab7ad9c1` |
| Checklist: Headache | `pathways/headache.json` | development |  | `57887aa34d43` |
| Checklist: Joint pain | `pathways/joint_pain.json` | development |  | `1858c26750fe` |
| Checklist: Nail changes | `pathways/nail_change.json` | development |  | `64830e8b3e9d` |
| Checklist: Concern during pregnancy | `pathways/pregnancy_concern.json` | development |  | `fea195c3a6d3` |
| Checklist: Breathing and cough | `pathways/respiratory.json` | development |  | `e4dae4b2ff23` |
| Checklist: Skin rash | `pathways/skin_rash.json` | development |  | `58435861bf58` |
| Checklist: Urinary symptoms | `pathways/urinary.json` | development |  | `bc86f127648d` |
| Background questions and review of systems | `background.json` | development |  | `11d43c45e272` |
| Condition list | `conditions.json` | development |  | `796e7190374d` |
| Question wordings | `questions.json` | development |  | `e10ba12d5d4c` |
| Urgent signs | `urgent-signs.json` | development |  | `973007d4c992` |
| Symptom vocabulary | `vocabulary.json` | development |  | `65dd5647d869` |

## Questions for the reviewer

1. Which of the 8 to 10 most common reasons for a visit at this clinic have no checklist here, and which checklists here are not needed?
2. Which words do your patients use for these concerns that the "recognised by" patterns miss?
3. Is any urgent sign missing, and does any sign interrupt an interview that should continue?
4. A ticked or related symptom does not start that symptom's own checklist. Should it, for any symptom?
5. Are the child and pregnancy checklists and urgent signs safe to switch on at this clinic? (Paediatrician and obstetrician.)
6. Which background questions should be dropped or reworded for your patients?

## Signature

| | |
| --- | --- |
| Reviewer's name | |
| Qualification and registration number | |
| Speciality | |
| Date of review | |
| Signature | |

To record a signed row, the maintainer runs `go run ./cmd/contentreview sign -file <file> -reviewer "<name, registration>" -date <YYYY-MM-DD>` for that file, bumps the content version in POLICY.md, regenerates this form and the review sheet, and keeps the signed form with the hospital's records.
