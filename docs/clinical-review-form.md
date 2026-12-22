# Clinical review sign-off form

Generated from the content files. Do not edit by hand: run `UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet`.

Read [the review sheet](clinical-content.md) and retain a separate signed copy of this form with the exact inventory and software revision. Mark one decision per row. Blank, conditional and declined rows stay in development. Record withdrawals separately. Never replace the previous decision. A file review cannot authorize clinical use, change the blocked deployment state or remove product warnings.

Policy `development-10` · compiled inventory `sha256:ac4bc182e064b1c411904387aecaca72cea288e4fa8be73a46a0d1b42fd22ecc`. Each reference below is the full content digest before review.

## Scope of this decision

| Required detail | Reviewer entry |
| --- | --- |
| Site, jurisdiction and intended use | |
| Software revision, roles and permitted workflows | |
| Population, exclusions, language and region | |
| Sources, rights, safety cases and unresolved errors | |
| Accountable owner and incident contact | |
| Effective date, expiry and triggers for earlier review | |
| Prior decision, reason for change or withdrawal | |

## File decisions

| Content | File | Now | Decision (approve / changes required / decline / withdraw) | Reference |
| --- | --- | --- | --- | --- |
| Checklist: Abdominal pain | `pathways/abdominal.json` | development |  | `sha256:8f6256176171b422393c2b1b0d4090c99c5e24b57136c2ae42823fa5febc632a` |
| Checklist: Back pain | `pathways/back_pain.json` | development |  | `sha256:660b6d3e8e278b1a4c7fc6592d097b25b4194bc31fb3bc7f65897bc3e883dfdb` |
| Checklist: High blood pressure follow-up | `pathways/blood_pressure_followup.json` | development |  | `sha256:0f900a67d176ef27d5755b976d3e040e0dc162f3fdd498e4eaac0b4d87a76402` |
| Checklist: Bowel changes | `pathways/bowel_change.json` | development |  | `sha256:deb30e37494dc9d96f2a8ffb27028d436d0a2ed8982149e554d890ce675cfb6c` |
| Checklist: Chest pain | `pathways/chest_pain.json` | development |  | `sha256:91a2a91a3f1491eaaf4757fa1e080879010960733640718c5328b21ebe629b3d` |
| Checklist: Cough or breathing in a child | `pathways/child_breathing.json` | development |  | `sha256:39ef0367079638ba6de19d4c7208aaee64d4c7300cae65d04a47b4e255b73c56` |
| Checklist: Fever in a child | `pathways/child_fever.json` | development |  | `sha256:15d9464abc9d0345228215662392c3c061862427da942404bb811a55d73cab50` |
| Checklist: Vomiting, diarrhea or tummy pain in a child | `pathways/child_gut.json` | development |  | `sha256:e070be5d92c42ecfdc528c6abd1631bdf70713d2aaf1c5354addf081cd93df02` |
| Checklist: Diabetes follow-up | `pathways/diabetes_followup.json` | development |  | `sha256:a25e38eeebb9577409bf4b6ca84066866dde3d33aa34d8b42316022fbbb679d1` |
| Checklist: Dizziness | `pathways/dizziness.json` | development |  | `sha256:b881a96419a7f3b033c64d5e8865a6e871e7176bb4606ef0c690da5a4e37fe0d` |
| Checklist: Eye appearance | `pathways/eye_appearance.json` | development |  | `sha256:4c4ce9cf79708ef4c903c476d60205cf12cf2e434de9ad37352472f5190b66cf` |
| Checklist: Weakness or fatigue | `pathways/fatigue.json` | development |  | `sha256:0aa7da681a993e3a4fdb6da5a4d27721b3bf68bd78762e9a485a3ab1d71d59a4` |
| Checklist: Fever | `pathways/fever.json` | development |  | `sha256:6a1bab7ad9c1d6fe097f6dccbe9c26f108c436d8cc237de62e073887df4cf431` |
| Checklist: Headache | `pathways/headache.json` | development |  | `sha256:57887aa34d435703279679e567b57268f9b05754bed657d4e22879ad88649479` |
| Checklist: Joint pain | `pathways/joint_pain.json` | development |  | `sha256:1858c26750fe71d452f08039f94d8ed8b227088661c78a5518a18b10fe68c11b` |
| Checklist: Nail changes | `pathways/nail_change.json` | development |  | `sha256:64830e8b3e9db23f68adf9d3ee778c1286efaf709ebebfdf9c821cf4374b04a9` |
| Checklist: Concern during pregnancy | `pathways/pregnancy_concern.json` | development |  | `sha256:fea195c3a6d3d5cf21a85803cccf80af174efc6b4bc5eab31ae56f476207992f` |
| Checklist: Breathing and cough | `pathways/respiratory.json` | development |  | `sha256:e4dae4b2ff23e91139ccab86b36ef6c578b5c69325b1216af07cafe4e92102af` |
| Checklist: Skin rash | `pathways/skin_rash.json` | development |  | `sha256:58435861bf583df37d54b1c5b284752a80df3e48fcc0dc6ea32acd2a74b33e0b` |
| Checklist: Urinary symptoms | `pathways/urinary.json` | development |  | `sha256:bc86f127648d189208e0c690c648a9f5091ea7fa0876316b516714483b9e6bd6` |
| Background questions and review of systems | `background.json` | development |  | `sha256:11d43c45e272824f1ce2cee704e5228eb3a412530ad27a5d8c781791e61a0f64` |
| Arithmetic exercises | `calculators.json` | development |  | `sha256:5f493a8c5599014a08bf52f8819fa41cf64570dcc7824f195a8375bead9ba1e6` |
| Condition list | `conditions.json` | development |  | `sha256:796e7190374dc8477bce5f8fbd5b984c44d59ef8f301ca092db0e60a5abb1ebb` |
| Indian publisher links and checklist mapping | `in-guidance.json` | development |  | `sha256:84a82717ad15148da8611fdfc4ed116d5fe66d069dc7b168a1275b86240a1b56` |
| Language limitations and Romanized Hindi | `language.json` | development |  | `sha256:bff0d82ead18b4a144839ea5aa2383b1b4ff458c7049ac03ba156a06e9089e27` |
| Fictional medicine checks | `medicine-checks.json` | development |  | `sha256:4643ed6a035be136fd67bd26e646b5778cdaa8c2eef4ae131e6ff8dd47b88791` |
| Question wordings | `questions.json` | development |  | `sha256:e10ba12d5d4c7d6042474b0f8685ad483c7022009c78dbfbba23750cbc0de211` |
| Report comparison labels | `report-aliases.json` | development |  | `sha256:ed12ef4a3f050b2700755710d03baaf08baf4efd8192551468344ca9d6769123` |
| Urgent signs | `urgent-signs.json` | development |  | `sha256:79c7c0842abe479450a1196308e23e05baace90c037f2f86c9a3246e6974efe3` |
| Symptom vocabulary | `vocabulary.json` | development |  | `sha256:65dd5647d8693491817b4eae4e5dbc6b45255e06e1a2b7ef4e8e4df575010e17` |

## Questions for the reviewer

1. Which of the 8 to 10 most common reasons for a visit at this clinic have no checklist here, and which checklists here are not needed?
2. Which words do people in your clinic use for these concerns that the "recognised by" patterns miss?
3. Is any urgent sign missing, and does any sign interrupt an interview that should continue?
4. A ticked or related symptom does not start that symptom's own checklist. Should it, for any symptom?
5. Are the child and pregnancy checklists and urgent signs safe to switch on at this clinic? (Paediatrician and obstetrician.)
6. Which background questions should be dropped or reworded for people in your clinic?

## Signature

| | |
| --- | --- |
| Reviewer's name | |
| Qualification and registration number | |
| Speciality | |
| Date of review | |
| Signature | |

The maintainer must verify the signature, scope, dates and each digest. Follow the [decision and withdrawal procedure](v1/content.md) for a signed row. A change to content or scope requires fresh review. Keep every original and a protected inventory outside the application.
