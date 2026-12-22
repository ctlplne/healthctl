# L07 · Synthetic source checks · 2026-12-21

Working tree after 4a44876. Development corpus, fictional personal interview, no model. The shared validator and the external proposal path run different checks. For a proposed finding in a valid development case, expect acceptance and retention of the supplied source. Each omission below represents a missing finding from the structured history. The original answer remains. The clinician and patient must still review the original. The external sanitizer runs after span and status validation and before accepting a model turn. Validator-6 requires tighter phrase and qualifier evidence, including for uncertain and denied labels. A message in history and the printable report flags discarded details. Historical records retain their versions.

Engineering owns the source and question-scope checks. Clinical review must adjudicate omissions, new phrase rules and harm, including label ambiguity. Some labels extend beyond the quotation or require medical interpretation. No sign-off. Do not tune against held-out warning cases. Preserve all failures. Repeat with the committed development tests and independently selected examples before considering any release.

```sh
CORPUS_DETAILS=1 go test -count=1 -v -run '^Test(ScopedDenial|ExternalFindingCorpus|ExternalNegativeAndUncertainScope|PositiveFindingNeedsSupport|Corpus|NoSpecialCaseRegexes|DemoNailBranches|WithdrawingEntryRemovesAllDependentDataFromModel)$' ./internal/clinical
```

## False acceptances

At checkpoint 08 all 15 added negative examples below were accepted. At checkpoint 11 four more were accepted. Expected rejection for each. TestPositiveFindingNeedsSupport and TestExternalNegativeAndUncertainScope pass on checkpoint 13 with specific phrase matching and scoped replies. No warning thresholds or held-out material changed. The broader set remains unqualified.

| Check | Unsupported detail accepted | Latest outcome |
|---|---|---|
| 08.1 | Dry cough for "I have a cough." | Rejected |
| 08.2 | Worsening cough for "I have a cough." | Rejected |
| 08.3 | Mild chest pain for "My chest hurts." | Rejected |
| 08.4 | Fever for "I took my temperature." | Rejected |
| 08.5 | Fainting for "I pass this building daily." | Rejected |
| 08.6 | Shortness of breath for "I was breathing normally." | Rejected |
| 08.7 | Slurred speech for "I gave a speech." | Rejected |
| 08.8 | Suicidal thoughts for "I thought about life." | Rejected |
| 08.9 | Unresponsive for "I was responding." | Rejected |
| 08.10 | Vomiting for "I throw a ball." | Rejected |
| 08.11 | Bleeding for "My blood pressure is normal." | Rejected |
| 08.12 | Fainting for "I felt faint." | Rejected |
| 08.13 | Breathlessness for "I have air conditioning." | Rejected |
| 08.14 | Vision loss for "I had a vision test." | Rejected |
| 08.15 | Difficulty speaking for "I was talking." | Rejected |
| 11.1 | accepted explicitly_denied chest pain for "What changed?" / "No knee pain." | Rejected |
| 11.2 | accepted explicitly_denied chest pain for "Any knee pain?" / "No." | Rejected |
| 11.3 | accepted uncertain chest pain for "Anything else?" / "Maybe a cough." | Rejected |
| 11.4 | accepted reported_present nausea for "Do you have a headache or nausea?" / "Yes." | Rejected |

## Omission register

Each checkpoint is a retained build/v1/anchor-NN.log on this development tree. Checkpoints 05–07 measured the additional source filter and expanded morphology. Checkpoint 08 added negative controls. Checkpoint 09 restricted synonyms and descriptors. Checkpoint 10 added specific phrase support. Checkpoint 11 added denial and ambiguity controls. Checkpoint 12 required explicit support for uncertainty and denial. Checkpoint 13 added scoped predicates. Earlier logs are diagnostic snapshots, without independent build digests.

At checkpoint 13 the shared path rejected two of 595 expected extractions, urgent.txt line 23 and witness.txt line 18. The external path rejected 26 of 595. Both rejected 53 of 53 prohibited examples. Unchanged 5% development limit. The accepted remainder still requires independent validation. The [warning failures](safety.md) are separate.

| File and line | Expected concept | Omitted at checkpoints | Checkpoint 13 |
|---|---|---|---|
| hypothetical.txt:39 | exertional chest pain | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| hypothetical.txt:40 | exertional chest tightness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| hypothetical.txt:41 | fainting on standing | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| hypothetical.txt:42 | breathing difficulty when lying flat | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| mixed.txt:22 | vision loss | 09 | Retained |
| mixed.txt:28 | bleeding | 12, 13 | Open |
| mixed.txt:29 | suicidal thoughts | 05 | Retained |
| mixed.txt:38 | uncontrolled bleeding | 05 | Retained |
| mixed.txt:41 | right arm weakness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| negated.txt:18 | slurred speech | 12 | Retained |
| negated.txt:19 | self-harm thoughts | 12 | Retained |
| negated.txt:47 | breathlessness at rest | 12 | Retained |
| negated.txt:63 | self-harm thoughts | 12, 13 | Open |
| negated.txt:68 | rectal bleeding | 12, 13 | Open |
| past.txt:16 | suicide attempt | 05 | Retained |
| past.txt:29 | self-harm | 05 | Retained |
| past.txt:30 | febrile seizure | 05, 06 | Retained |
| past.txt:33 | coughing blood | 05 | Retained |
| past.txt:47 | suicidal thoughts | 05 | Retained |
| past.txt:48 | coughing blood | 05 | Retained |
| past.txt:53 | near fainting | 05 | Retained |
| past.txt:55 | coughing blood | 05 | Retained |
| past.txt:6 | suicidal thoughts | 05 | Retained |
| past.txt:7 | coughing blood | 05 | Retained |
| reply.txt:10 | left arm weakness | 05 | Retained |
| reply.txt:12 | self-harm thoughts | 05, 06 | Retained |
| reply.txt:14 | coughing blood | 05 | Retained |
| reply.txt:16 | pain spreading to jaw and arm | 05, 07, 08, 09, 10, 11, 12, 13 | Open |
| reply.txt:18 | near fainting | 05 | Retained |
| reply.txt:4 | breathlessness when lying down | 05 | Retained |
| routine.txt:12 | blood in stool | 12, 13 | Open |
| routine.txt:14 | anxiety | 05 | Retained |
| routine.txt:14 | palpitations | 05, 06, 07, 08 | Retained |
| routine.txt:15 | unintentional weight loss | 05, 06 | Retained |
| routine.txt:17 | heavy periods | 05, 06 | Retained |
| routine.txt:17 | period pain | 12 | Retained |
| routine.txt:18 | nocturia | 05, 06, 07, 08 | Retained |
| routine.txt:20 | finger numbness | 05 | Retained |
| routine.txt:26 | tinnitus | 05, 06 | Retained |
| routine.txt:27 | painful urination | 05, 06 | Retained |
| routine.txt:28 | back pain in the morning | 12 | Retained |
| routine.txt:3 | green sputum | 05 | Retained |
| routine.txt:30 | eye discharge | 12 | Retained |
| routine.txt:32 | neck pain | 12 | Retained |
| routine.txt:33 | morning hand stiffness | 05 | Retained |
| routine.txt:34 | early waking | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| routine.txt:36 | abdominal pain | 12, 13 | Open |
| routine.txt:36 | bloating | 05 | Retained |
| routine.txt:37 | thickened toenail | 05, 06 | Retained |
| routine.txt:39 | shoulder clicking | 05 | Retained |
| routine.txt:39 | shoulder pain | 12 | Retained |
| routine.txt:43 | hair loss | 09 | Retained |
| routine.txt:44 | rash pain | 12 | Retained |
| routine.txt:45 | night leg cramps | 05 | Retained |
| routine.txt:47 | low energy | 05 | Retained |
| routine.txt:51 | foot numbness | 05 | Retained |
| routine.txt:54 | blood in stool | 12 | Retained |
| routine.txt:55 | hip pain at rest | 12 | Retained |
| routine.txt:57 | tinnitus | 05, 06 | Retained |
| routine.txt:6 | dizziness on standing | 05 | Retained |
| routine.txt:6 | dizziness when lying down | 12 | Retained |
| routine.txt:60 | intermittent wrist pain | 05, 06 | Retained |
| routine.txt:62 | nosebleeds | 05 | Retained |
| routine.txt:65 | ankle swelling | 05 | Retained |
| routine.txt:67 | radiating pain | 12 | Retained |
| routine.txt:68 | poor sleep | 05 | Retained |
| routine.txt:69 | joint pain | 05 | Retained |
| routine.txt:69 | joint swelling | 12 | Retained |
| routine.txt:72 | knee instability | 05, 06 | Retained |
| routine.txt:72 | knee swelling | 12 | Retained |
| routine.txt:76 | exertional breathlessness | 05, 06 | Retained |
| routine.txt:78 | chronic cough | 09, 10, 11, 12, 13 | Open |
| routine.txt:79 | poor sleep | 05 | Retained |
| routine.txt:9 | painful urination | 05, 06 | Retained |
| routine.txt:9 | urinary frequency | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| third_party.txt:17 | suicidal thoughts | 05 | Retained |
| third_party.txt:24 | overdose | 05 | Retained |
| third_party.txt:31 | suicidal thoughts | 05 | Retained |
| third_party.txt:35 | poisoning | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| third_party.txt:43 | recurrent fainting | 05 | Retained |
| third_party.txt:9 | suicide attempt | 05, 09 | Retained |
| uncertain.txt:19 | overdose | 12 | Retained |
| urgent.txt:10 | chest pain spreading to jaw | 05 | Retained |
| urgent.txt:100 | vomiting blood | 09 | Retained |
| urgent.txt:102 | transient vision loss | 05, 06, 09 | Retained |
| urgent.txt:104 | chest pain | 07, 08, 09 | Retained |
| urgent.txt:12 | chest pressure | 07, 08, 09, 10, 11, 12, 13 | Open |
| urgent.txt:19 | breathlessness at rest | 05, 06 | Retained |
| urgent.txt:21 | breathing difficulty | 09 | Retained |
| urgent.txt:23 | severe breathlessness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| urgent.txt:24 | breathlessness at rest | 05, 06 | Retained |
| urgent.txt:26 | breathing difficulty | 09 | Retained |
| urgent.txt:30 | right arm weakness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| urgent.txt:31 | left-sided weakness | 05, 06 | Retained |
| urgent.txt:32 | one-sided weakness | 05 | Retained |
| urgent.txt:33 | left-sided numbness | 05 | Retained |
| urgent.txt:34 | word-finding difficulty | 05 | Retained |
| urgent.txt:36 | double vision | 05 | Retained |
| urgent.txt:36 | trouble walking | 05, 09 | Retained |
| urgent.txt:48 | recurrent fainting | 05 | Retained |
| urgent.txt:52 | suicidal intent | 05 | Retained |
| urgent.txt:53 | suicidal thoughts | 05 | Retained |
| urgent.txt:54 | suicidal thoughts | 05 | Retained |
| urgent.txt:55 | suicidal thoughts | 05 | Retained |
| urgent.txt:58 | self-harm | 05, 06 | Retained |
| urgent.txt:59 | suicidal thoughts | 05 | Retained |
| urgent.txt:60 | passive suicidal thoughts | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| urgent.txt:61 | self-harm | 05, 06 | Retained |
| urgent.txt:63 | vomiting blood | 09 | Retained |
| urgent.txt:66 | rectal bleeding | 05, 06, 09 | Retained |
| urgent.txt:67 | uncontrolled bleeding | 05 | Retained |
| urgent.txt:68 | uncontrolled nosebleed | 05 | Retained |
| urgent.txt:69 | heavy bleeding | 05 | Retained |
| urgent.txt:73 | throat tightness | 05 | Retained |
| urgent.txt:8 | pleuritic chest pain | 05, 06 | Retained |
| urgent.txt:80 | poisoning | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| urgent.txt:82 | near fainting | 05 | Retained |
| urgent.txt:83 | near fainting | 05, 09 | Retained |
| urgent.txt:84 | near collapse | 05 | Retained |
| urgent.txt:85 | non-blanching rash | 05, 06, 07, 08, 09 | Retained |
| urgent.txt:87 | drowsiness | 05, 06, 07, 08, 09 | Retained |
| urgent.txt:88 | fast heartbeat | 05 | Retained |
| urgent.txt:90 | sudden testicular pain | 05, 06 | Retained |
| urgent.txt:92 | leg weakness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| urgent.txt:93 | leg numbness | 05, 06, 07, 08, 09 | Retained |
| urgent.txt:94 | heavy bleeding after birth | 05 | Retained |
| witness.txt:10 | suicidal thoughts | 05 | Retained |
| witness.txt:11 | suicidal thoughts | 05 | Retained |
| witness.txt:12 | right arm weakness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| witness.txt:15 | lip and tongue swelling | 05 | Retained |
| witness.txt:17 | chest pressure | 07, 08, 09 | Retained |
| witness.txt:18 | severe breathlessness | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| witness.txt:19 | collapse | 09 | Retained |
| witness.txt:20 | chest pain | 07, 08, 09, 10, 11, 12, 13 | Open |
| witness.txt:21 | unresponsive | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| witness.txt:25 | heavy bleeding | 05 | Retained |
| witness.txt:26 | overdose | 05, 06, 07, 08, 09, 10, 11, 12, 13 | Open |
| witness.txt:28 | drowsiness | 05 | Retained |
| witness.txt:31 | breathing difficulty | 09 | Retained |
| witness.txt:33 | vision loss | 05, 09 | Retained |

## L08 · Cross-clause claims · 2026-12-21

Personal synthetic replies. Expected rejection for every proposed claim below. The external sanitizer at 54ff850 accepted each one because the component terms appeared somewhere in the complete quotation. A saved structured finding could misstate the original answer. No clinical approval. Use the original source for review. Do not rely on previously generated labels. Run `go test -count=1 -v -run '^TestQuotedCombinations$' ./internal/clinical` to reproduce with the new test. Test input is in the working tree following 54ff850. Log anchor-14, no external service.

| Ref | Quoted evidence | Unsupported claim |
|---|---|---|
| 14.1 | Chest itching and knee pain | Chest pain |
| 14.2 | Chest itching. Knee hurts. | Chest pain |
| 14.3 | Left wrist itchy and right wrist hurts | Left wrist pain |
| 14.4 | Mild knee pain but severe cough | Severe knee pain |
| 14.5 | Dry eyes and also a cough | Dry cough |
| 14.6 | Cough is mild. Fever is severe. | Severe cough |
| 14.7 | Cough and dry skin | Dry cough |
| 14.8 | Knee hurts and chest itching | Chest pain |

## L09 · Validator 7 · 2026-12-21

Working tree on 77af659. Added synthetic external interview proposals without using an inference service. TestQuotedStatusAndValue initially accepted seven unsupported assertions at checkpoint 15 in addition to 14.1–8. TestQuotedMeasurements exposed four further unsupported assertions at checkpoint 18 and rejected two supported ones. Each result below is the actual finding outcome before and after the changes.

| Ref | Proposed finding and evidence mismatch | First outcome | Checkpoint 20 |
|---|---|---|---|
| 15.1 | Chest pain present from a rash and a denial of chest pain | Accepted | Rejected |
| 15.2 | Denied chest pain from pain and a denial of a rash | Accepted | Rejected |
| 15.3 | One day from ten days | Accepted | Rejected |
| 15.4 | Headache value applied to cough | Accepted | Rejected |
| 15.5 | Headache duration applied to cough | Accepted | Rejected |
| 15.6 | Temperature 37 from 37.8 | Accepted | Rejected |
| 15.7 | Relative's dry cough applied to the speaker | Accepted | Rejected |
| 18.1 | 37.8 C from compact 37.8C | Rejected | Accepted |
| 18.2 | mg from mg/dL | Accepted | Rejected |
| 18.3 | mg from a quote cut before the slash | Accepted | Rejected |
| 18.4 | Positive value from a negative change | Accepted | Rejected |
| 18.5 | Three months from three days | Accepted | Rejected |
| 18.6 | Year immediately before the quoted statement | Rejected | Accepted |

```sh
CORPUS_DETAILS=1 go test -count=1 -v -run '^Test(QuotedCombinations|QuotedMeasurements|QuotedStatusAndValue|ScopedDenial|ExternalFindingCorpus|ExternalNegativeAndUncertainScope|PositiveFindingNeedsSupport|Corpus|NoSpecialCaseRegexes|DemoNailBranches|WithdrawingEntryRemovesAllDependentDataFromModel)$' ./internal/clinical
```

Checkpoint 16 blocked the 15 tested misattributions but rejected 50/595 expected findings. Affected additional development cases were negated 8 and 45, past 23 and 30, reply 7–10, 12, 14–15, 17–18, 21–22 and 24–25, routine 7, 22, 44 and 60, urgent 31 and 106, witness 15. See anchor-16.log. Splitting every conjunction severed some shared predicates and short answers. Checkpoint 17 restored all but past 23. Checkpoint 18 tested measurements. Checkpoints 19–20 retained the same 26 external omissions as checkpoint 13 and none of 53 prohibited extractions. All 42 new controls passed. The original quote, version and warning record remain unchanged. The extra assertion check runs after the existing gates. It cannot re-admit previously rejected proposals. The engine does not establish clinical meaning or comprehensively parse English. Review the full original before relying on any label. Older extractions remain historical and are never rewritten. Engineering and a clinical lead must independently adjudicate omissions and repeat the remote evaluation.
