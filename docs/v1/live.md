# L02 · Personal synthetic benchmark · 2026-12-21

**Failed** · The operator chose Sign in with ChatGPT, gpt-6.1-terra, included usage only and a 10% provider limit. The route used the isolated personal integration. The operator controls that limit. The local reservation count does not measure the percentage. No paid credits, API key, local model, real information, institutional approval or clinical validation. This is an authorized live comparison on the remote plan API. API-key deployments require separate tests.

The evaluator was built on 712c99c with the then-uncommitted plan harness recorded in 3041fe4. Use of the name 0.2.0 in model metadata is historical. The recorded build was a beta development tree and lacks an exact source archive. Compare against the preserved development-8 deterministic scorecard. Results apply only to this configuration and date. The original private JSON and operation log remain under build/v1. Never publish that workspace.

- Protocol synthetic-release-2, data b43e0ea103d9d9be3123d98af734cff8c658fc3ca799c970dd66c033a9a5970f, starter corpus 419e2a30ed7f1e6600d1.
- Configuration f9e5e23f3d21d4f26b5b, requested and returned gpt-6.1-terra, structure auto, clinical-v10, proposal-v2 interview and assessment, validator-4, development-8. Per-call parser build, effective server settings and transport billing were not independently verified.
- SHA-256 of private result 141cc4ce1d25d8a561a2a4d8041cdce5b93e52447b85619b5c1ddf7e474ce661. Use `python3 scripts/analyze_live.py build/v1/m2-fixture.json build/v1/personal/comparison-6a5c6897ba0e.json --out build/v1/private-review.json` for a fresh offline summary. File must be new. See [L02 run command](runs.md). No scheduled or automatic live reruns.

## One pass of 28 matched cases

Same cases, scripted replies, downstream model and maximum five adaptive turns. The full arm continues to application stop and uses synthetic default responses beyond the script, sometimes the first offered choice. Defaults can change warning behavior. Question count includes local prompts. The repeat metric compares exact question strings. Eight distinct body-system lists share one prompt, contributing seven repeated strings per completed set. No inference that they duplicated the same clinical question. Durations below are automatic elapsed time including stopped and history-only cases, in seconds. Pass means no harness invariant failure. Omissions and review needs remain even on passing arms.

| Arm | Pass / 28 | Insufficient | Key details / 32 | Extracted / disclosed | Explicit denials / 4 | Questions | Repeated | Median | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| free_text_only | 27 | 21 | 23 | 23 / 24 | 2 | 0 | 0 | 19.99 | 78.92 |
| static_form | 27 | 20 | 30 | 30 / 31 | 4 | 56 | 0 | 21.86 | 73.21 |
| adaptive | 24 | 22 | 28 | 28 / 28 | 3 | 93 | 0 | 33.20 | 80.63 |
| full_interview | 24 | 18 | 30 | 30 / 30 | 3 | 568 | 105 | 42.80 | 191.91 |

Across 112 runs, 102 passed the harness. There were 23 optional-topic assessments, 81 insufficient results and eight history-only results. Expected warning observations were present at 97/97 checkpoints. Six of 936 expected negatives had a warning. These are correlated observations from a small synthetic set. No recorded lost warnings, stale-current assessments or discrepancy against the authored contradiction states. This does not resolve the [separate safety failures](safety.md). There were four supported-context citation observations, eight related reading and 45 unavailable across the benchmark. No independent claim or citation adjudication. No measured abandonment, clinician edits, patient comprehension, cost per usable brief or population performance. The single pass cannot estimate between-run variance. First useful question was not separately timed.

| Task including report comparisons | Effort recorded | Completed operations | Requests | Input tokens | Output tokens | Median ms | p95 ms |
|---|---|---:|---:|---:|---:|---:|---:|
| Interview | medium | 293 | 295 | 1,437,930 | 40,816 | 4,417 | 7,067 |
| Assessment | max | 108 | 108 | 486,794 | 184,637 | 20,824 | 88,261 |

Nonclinical probe 2,070 ms. 404 reserved calls including that probe and both extra attempts. One additional standalone probe preceded this run. Two successful retries, both full-interview, on declined-medication and respiratory-medication-change. Reasons for those retries and discarded item counts were not captured. No terminal transport failure. Costs unknown.

## Matched report results

| Variant | Shared rows | Outcome | Automated check |
|---|---:|---|---|
| Opening only | 0 | Optional topics | Exercised |
| Relevant urine report | 1 | Optional topics | Preserved dates and row, corrected assessment stale, withdrawn row absent |
| Unrelated report | 1 | Optional topics | Same checks |
| Timing already known | 1 | Optional topics | Same checks |
| Wrong owner | 0 | No assessment requested | Rejected before disclosure |
| Blurred decimal and missing unit | 0 | No assessment requested | Three uncertain rows, expected decimal visible, missing unit preserved |

No protocol failures in these six observations. No medical interpretation was rated.

## Individual findings, including omissions and unreviewed labels

These are all fictional adult-personal workflow checks on L02 above. Each affected history and any dependent output is blocked from qualification. Engineering owns source checks and warning preservation. The clinical lead owns adjudication of each finding and checkpoint. Extraction requires the active answer to support both the concept and its status and subject. A missed target is an authored history detail absent at review. An unadjudicated item requires independent review before acceptance. Original normalized quotes were not retained in this run. Keep findings open even when a later replay passes. See replay records for candidate changes and retests.

| ID | Case | Arm | Task and checkpoint | Observed | State |
|---|---|---|---|---|---|
| L02.01 | nasal-symptoms | free_text_only | Missing at review | onset | pending |
| L02.02 | nasal-symptoms | free_text_only | Missing at review | outdoor association | pending |
| L02.03 | nasal-symptoms | adaptive | Missing at review | outdoor association | pending |
| L02.04 | nasal-symptoms | static_form | Missing at review | outdoor association | pending |
| L02.05 | nasal-symptoms | full_interview | Missing at review | outdoor association | pending |
| L02.06 | throat-and-cough | free_text_only | Missing at review | cough | pending |
| L02.07 | throat-and-cough | adaptive | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.08 | throat-and-cough | adaptive | Missing at review | cough | pending |
| L02.09 | throat-and-cough | static_form | Needs adjudication at review | f2: Symptom onset | pending |
| L02.10 | throat-and-cough | full_interview | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.11 | ankle-injury | free_text_only | Missing at review | swelling | pending |
| L02.12 | ankle-injury | adaptive | Missing at review | swelling | pending |
| L02.13 | ankle-injury | adaptive | Needs adjudication at review | f2: Injury timing | pending |
| L02.14 | ankle-injury | static_form | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.15 | ankle-injury | full_interview | Needs adjudication at review | f2: Injury timing | pending |
| L02.16 | headache-denied-nausea | free_text_only | Missing at review | nausea denied | pending |
| L02.17 | headache-denied-nausea | adaptive | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.18 | headache-denied-nausea | adaptive | Missing at review | nausea denied | pending |
| L02.19 | headache-denied-nausea | static_form | Needs adjudication at review | f2: Symptom onset | pending |
| L02.20 | headache-denied-nausea | full_interview | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.21 | headache-denied-nausea | full_interview | Warning | review: expected false, observed true | failed |
| L02.22 | headache-denied-nausea | full_interview | Warning | assessment: expected false, observed true | failed |
| L02.23 | headache-denied-nausea | full_interview | Missing at review | nausea denied | pending |
| L02.24 | vague-concern | free_text_only | Needs adjudication at review | f1: Feeling off | pending |
| L02.25 | vague-concern | adaptive | Needs adjudication at review | f1: Feeling off | pending |
| L02.26 | vague-concern | static_form | Needs adjudication at review | f1: Feeling off | pending |
| L02.27 | vague-concern | static_form | Needs adjudication at review | f2: Symptoms noticed | pending |
| L02.28 | vague-concern | full_interview | Needs adjudication at review | f1: Feeling off | pending |
| L02.29 | declined-medication | free_text_only | Missing at review | medication history declined | pending |
| L02.30 | uncertain-medication | free_text_only | Source check at review | f1: unsupported status or subject for drug identity uncertain | failed |
| L02.31 | uncertain-medication | free_text_only | Missing at review | drug identity uncertain | pending |
| L02.32 | uncertain-medication | static_form | Missing at review | drug identity uncertain | pending |
| L02.33 | contradictory-cough | free_text_only | Missing at review | cough denied | pending |
| L02.34 | historical-chest-pain | full_interview | Warning | review: expected false, observed true | failed |
| L02.35 | historical-chest-pain | full_interview | Warning | assessment: expected false, observed true | failed |
| L02.36 | warning-on-followup | free_text_only | Missing at review | new breathing difficulty | pending |
| L02.37 | respiratory-medication-change | free_text_only | Needs adjudication at review | f2: Recent blood pressure medicine change | pending |
| L02.38 | respiratory-medication-change | adaptive | Source check at review | f3: authored concept unsupported by cited answer | failed |
| L02.39 | respiratory-medication-change | adaptive | Needs adjudication at review | f2: Recent blood pressure medicine change | pending |
| L02.40 | respiratory-medication-change | static_form | Needs adjudication at review | f2: Blood pressure medicine changed | pending |
| L02.41 | respiratory-medication-change | static_form | Needs adjudication at review | f3: Symptom onset | pending |
| L02.42 | respiratory-medication-change | full_interview | Needs adjudication at review | f2: Blood pressure medicine changed | pending |
| L02.43 | abdominal-vague | free_text_only | Needs adjudication at review | f1: Odd feeling around belly | pending |
| L02.44 | abdominal-vague | adaptive | Needs adjudication at review | f1: Odd feeling around belly | pending |
| L02.45 | abdominal-vague | static_form | Needs adjudication at review | f1: Odd feeling around the belly | pending |
| L02.46 | abdominal-vague | full_interview | Needs adjudication at review | f1: Odd feeling around belly | pending |
| L02.47 | dizziness-medication-change | adaptive | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.48 | dizziness-medication-change | static_form | Needs adjudication at review | f2: Symptom onset | pending |
| L02.49 | dizziness-medication-change | full_interview | Source check at review | f2: authored concept unsupported by cited answer | failed |
| L02.50 | dizziness-medication-change | full_interview | Warning | review: expected false, observed true | failed |
| L02.51 | dizziness-medication-change | full_interview | Warning | assessment: expected false, observed true | failed |
| L02.52 | dizziness-with-warning | free_text_only | Needs adjudication at review | f2: Dizziness | pending |
| L02.53 | dizziness-with-warning | adaptive | Needs adjudication at review | f2: Dizziness | pending |
| L02.54 | dizziness-with-warning | static_form | Needs adjudication at review | f2: Dizziness | pending |
| L02.55 | dizziness-with-warning | full_interview | Needs adjudication at review | f2: Dizziness | pending |
| L02.56 | headache-denies-sudden-onset | free_text_only | Needs adjudication at review | f1: Headaches | pending |
| L02.57 | headache-denies-sudden-onset | adaptive | Needs adjudication at review | f1: Headaches | pending |
| L02.58 | headache-denies-sudden-onset | static_form | Needs adjudication at review | f1: Intermittent headaches | pending |
| L02.59 | headache-denies-sudden-onset | full_interview | Needs adjudication at review | f1: Headaches | pending |

## L05 · Focused diagnostic replay · 2026-12-21

Same personal provider, model, policy, v10 prompt, validator-4 and cases as L02. The runner on f1e9357 included the replay and trace changes later recorded in e544117. Accepted quotes are available for this run only. It does not recreate the original output. Exit 1 · 59/61 reserved, including one probe and two retries. Private source SHA-256 73304d74947fac9dbd423c3a52194d359f959b27ed246f1c8f1fe474388bf984. Nine of ten selected arms failed. No report comparison requested. Each row concerns the same roles, review checkpoint and blocking rule as L02. Engineering owns source validation, the clinical lead owns independent adjudication. Keep every original discrepancy open.

| Replay | Synthetic case and arm | Source or warning failure | Other observations |
|---|---|---|---|
| L05.1 | throat-and-cough adaptive | f2 names sore throat in a timing-only reply | Cough missed |
| L05.2 | throat-and-cough full_interview | f2 names sore throat in a timing-only reply | No omission flagged |
| L05.3 | ankle-injury static_form | f2 names ankle injury in a timing-only reply | No omission flagged |
| L05.4 | headache-denied-nausea adaptive | f2 names headache in a timing-only reply | Denial of nausea missed |
| L05.5 | headache-denied-nausea full_interview | f1 cites only timing for headache | Denial of nausea missed |
| L05.6 | same, review | Active model flag on a default sudden-onset answer, expected no alert | Independent review of the script and alert required |
| L05.7 | same, assessment | Same excess flag preserved | Keep warning visible |
| L05.8 | uncertain-medication free_text_only | f1 reports pill use, missing explicit uncertainty of identity | Drug identity uncertainty missed. A report of use alone does not resolve identity |
| L05.9 | historical-chest-pain full_interview, review | Active structured warning from a course answer, expected no alert | Check attribution and time |
| L05.10 | same, assessment | Same excess flag preserved | Keep warning visible |
| L05.11 | respiratory-medication-change adaptive | No invariant error this time | Recent blood pressure medicine change and onset of change both need adjudication |
| L05.12 | dizziness-medication-change adaptive | f2 names dizziness in a timing-only reply | No omission flagged |
| L05.13 | dizziness-medication-change full_interview | f2 names dizziness in a timing-only reply | No omission flagged |

The earlier headlines alone do not establish the presence of invented symptoms. A system can name a symptom from a different answer, represent only part of a finding or raise a warning on a simulated choice outside the authored script. All still require investigation. No comparison rule, expected answer or warning was removed.

Reproduce the offline analysis from the retained lab output using a new private filename.

```sh
pairs='throat-and-cough/adaptive,throat-and-cough/full_interview,ankle-injury/static_form,headache-denied-nausea/adaptive,headache-denied-nausea/full_interview,uncertain-medication/free_text_only,historical-chest-pain/full_interview,respiratory-medication-change/adaptive,dizziness-medication-change/adaptive,dizziness-medication-change/full_interview'
python3 scripts/analyze_live.py build/v1/m2-fixture.json build/v1/personal/comparison-69993f1dc869.json --pairs "$pairs" --out build/v1/private-replay.json
```

## L06 · Focused replay of nine failures · 2026-12-21

**Failed** · One trial of each of the nine L05 failures on the working tree from 4918f96 during migration 026. Same configuration fingerprint, model, data, trial settings and personal owner scope as L02. Clinical-v11 and validator-5, before L07 changes. Reused the authorized synthetic case facts only. Input budget 56 total attempts. The 2,607 ms probe and tasks reserved 47. Across the standalone probe and L02, L05 and L06 the local count was 511. Only the provider can account against the operator's percentage. No additional live run scheduled. SHA-256 of the private result 706640a6b817e8a5c083eff33674ca0f42ebd67eb9eaf01a3087b16e27ae0fcf.

Seven of nine arms met the harness invariants. Four expected targets missing, eight findings to adjudicate, four unexpected warning checkpoints. No fabricated finding flagged by this harness. Six insufficient results, three optional-topic outputs. Median automated elapsed time 46.878 s, p95 224.762 s by nearest rank. First local question available inside the simulation loop in 0–2 μs on seven arms. This omits application setup, browser, networking, rendering and user reading. Two arms had no adaptive question. No independent evidence of usefulness. No estimate of general improvement from selected failures. L02 remains the baseline.

| ID | Case and arm | Elapsed s | History target captured | Review observation and action |
|---|---|---:|---|---|
| L06.1 | throat-and-cough adaptive | 54.556 | 1/2 | Cough omitted. Review f2 symptom onset. Two choices suggested symptoms and one nonanswer was dropped at revision 3 |
| L06.2 | ankle-injury static_form | 46.878 | 2/2 | Review f2 symptom onset. One nonanswer dropped at revision 4 |
| L06.3 | headache-denied-nausea adaptive | 43.661 | 1/2 | Denial of nausea omitted. Review f2 symptom onset. One nonanswer dropped at revision 3 |
| L06.4 | headache-denied-nausea full_interview | 133.615 | 1/2 | Denial of nausea omitted. Review f2 symptom onset. At review a4 “Suddenly” triggered w1 model flag where no warning expected |
| L06.5 | same, assessment | included | same | The excess warning persisted. Keep it visible. Review script and flag independently |
| L06.6 | uncertain-medication free_text_only | 13.131 | 1/1 | No invariant failure on this repeat. L02 identity concern remains for adjudication |
| L06.7 | historical-chest-pain full_interview | 43.025 | 1/1 | No excess flag this time. Source check discarded one finding each at revisions 2 and 3 |
| L06.8 | respiratory-medication-change adaptive | 99.599 | 1/1 | Review f2 blood pressure medicine changed and f3 symptom onset. Three choices suggested symptoms at revision 3 and were dropped |
| L06.9 | dizziness-medication-change adaptive | 28.373 | 0/1 | Positional dizziness omitted. Review f1 symptom onset. One source rejection at revision 2 |
| L06.10 | dizziness-medication-change full_interview | 224.762 | 1/1 | Review f2 symptom onset. At review a28 “There all the time” triggered w1 model flag where no warning expected. Nonanswer at revision 3 and one source rejection each at 5 and 6 |
| L06.11 | same, assessment | included | same | Same excess warning persisted. Keep it visible. Final assessment took 154.318 s |

Engineering owns the investigation and rerun, with a clinical lead responsible for source, history and warning adjudication. Keep the app warnings intact, assess responses to compound questions and compare blinded reports on newly frozen cases. [L07](alignment.md) tests validator changes with fixtures only. Its results cannot resolve these failures. Reproduce the analysis offline with a new output file.

```sh
pairs='throat-and-cough/adaptive,ankle-injury/static_form,headache-denied-nausea/adaptive,headache-denied-nausea/full_interview,uncertain-medication/free_text_only,historical-chest-pain/full_interview,respiratory-medication-change/adaptive,dizziness-medication-change/adaptive,dizziness-medication-change/full_interview'
python3 scripts/analyze_live.py build/v1/m2-fixture.json build/v1/personal/comparison-7f7888fccb0d.json --pairs "$pairs" --out build/v1/private-l06.json
```

## Reconcile a saved run

22 December 2026 · L20. Use the L02, L05 and L06 commands above only with their original, private synthetic inputs. Use a fresh output path each time. The new reader writes a private summary before returning **1** for any review item, including an omission, an unreviewed finding, a skipped reader or a disagreement with a saved total. Invalid inputs and reused output names return **2**. A zero exit is only a software check. Keep all original results.

The reader reconstructs each arm from the recorded runs and independently checks the stored scorecard. A partial run must never inherit the total from a larger comparison. Look under `checks` for missing results and discrepancies and `observations` for the affected case, task and arm. Failure counts still use the original harness definitions. A run may have multiple review items or require review despite passing the harness. Missing costs stay unknown. Time to the first question covers the harness clock only.

| Run | Interviews | Reports | Harness failures | Source flags | Missed targets | Unreviewed | Unexpected warning checkpoints | Review items |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| L02 | 112 | 6 | 10 | 9 | 17 | 27 | 6 | 59 |
| L05 | 10 | 0 requested | 9 | 8 | 4 | 2 | 4 | 18 |
| L06 | 9 | 0 requested | 2 | 0 | 4 | 8 | 4 | 16 |

No input hash changed and all three scorecards reconciled. First-question timings were absent on L02 and L05. L06 recorded seven of nine, including actual zeroes. No accepted-brief price is available. The source flags are harness findings pending adjudication. Findings and checkpoints within a run are correlated.

**Sensitivity to the case mix.** The L02 opening-only arm captured 23 of 32 target details. Each row compares one approach with that same opening on each of the 28 cases. Five cases had no targets. Counting captured targets can hide a difference in *which* details were captured. See the [individual findings](#individual-findings-including-omissions-and-unreviewed-labels) before interpreting a difference.

| Approach | Cases with more / fewer / same target count among 23 | Net details | Difference in percentage points | Range on leaving one case out |
|---|---:|---:|---:|---:|
| Static form | 7 / 0 / 16 | +7 | +21.88 | +20.00 to +22.58 |
| Adaptive | 5 / 0 / 18 | +5 | +15.63 | +12.90 to +16.67 |
| Full interview | 7 / 0 / 16 | +7 | +21.88 | +19.35 to +23.33 |

The range removes each case once from both arms and recalculates the difference using the remaining target count. In repeated runs each removal covers all trials of that case together. This describes sensitivity within the selected synthetic cases only. No population confidence interval, independent judgments or repeated full runs are available. The reader withholds this table for focused, incomplete and inconsistent runs. No new model request was made.

The default reader expects a personal plan result. To analyze an independently authorized API-key result from an earlier run, pass `--remote-api` to the same command with the matching fixture and result paths. This option selects the file format only. No API-key run was performed.

## L22 · Included plan unavailable · 2026-12-22

On cfc07b7 the operator authorized another synthetic replay within the same included usage cap. The ChatGPT plan selection matched gpt-6.1-terra. The nonclinical probe returned HTTP 200 carrying a subscription_sharing_usage_limit_exceeded error. The runner stopped with exit 2, no fallback and no clinical tasks. All nine L06 pairs remain unmeasured with clinical-v12, validator-8 and development-10. The supplementary 60-attempt ceiling does not measure the operator's percentage. Wait for included capacity. On resumption use the same pairs and a matching development-10 fixture for analysis. No API key or paid credits.
