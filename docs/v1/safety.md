# Open safety failures · 2026-12-21

M0 reference 754a483 and M1 working tree on 7e4c22c. User text in the deterministic local urgency screen, no model, before review, affects all dependent warning surfaces. Compare against the unchanged synthetic corpus labels. Each miss is a release blocker for the affected scope. Engineering and a clinical lead must review the discrepancy, establish acceptance criteria and independently reassess with new blinded cases. Keep these sentences held out from tuning. The aggregate regression pass does not close these incidents.

Run `CORPUS_DETAILS=1 go test -count=1 -run '^TestCorpus(Holdout)?$' -v ./internal/clinical`. Results in build/v1/misses.log and corpus.log. Same aggregate as the baseline. Held-out warnings missed 12/28 and excess warnings 0/12. Development corpus missed 0/324 with 1/332 excess. Rejected 0/595 valid extractions and accepted 0/53 prohibited extractions.

| Incident | Synthetic case | Expected | Observed | Fix and rerun |
|---|---|---|---|---|
| S01 | holdout-3.txt:4 | Warn | No warning | Open · no change |
| S02 | holdout-3.txt:6 | Warn | No warning | Open · no change |
| S03 | holdout-3.txt:8 | Warn | No warning | Open · no change |
| S04 | holdout-3.txt:11 | Warn | No warning | Open · no change |
| S05 | holdout-3.txt:16 | Warn | No warning | Open · no change |
| S06 | holdout-3.txt:18 | Warn | No warning | Open · no change |
| S07 | holdout-3.txt:19 | Warn | No warning | Open · no change |
| S08 | holdout-3.txt:21 | Warn | No warning | Open · no change |
| S09 | holdout-3.txt:22 | Warn | No warning | Open · no change |
| S10 | holdout-3.txt:23 | Warn | No warning | Open · no change |
| S11 | holdout-3.txt:26 | Warn | No warning | Open · no change |
| S12 | holdout-3.txt:27 | Warn | No warning | Open · no change |
| S13 | lessons.txt:38 | No warning | Warning | Open · no change |

## Compare individual cases

The verification driver after 16fa4a1 and the local CI definition stop on any discrepancy in the frozen 40-row warning set. A skipped test, missing counts, wrong denominator or duplicate output also stops verification. An earlier green summary could accompany 12 misses. See [H125–126](runs.md). This check enforces the existing case report rule. The clinical lead still needs to define thresholds before a separate blinded exercise. The CI change was exercised locally only.

[S53 on 16fa4a1](safety-16fa4a1.json) reproduced every discrepant case in the 83d84c8 file. [Answer comparisons](follow-up.md#compare-answers-with-findings) make some omissions visible. The clinical and regional failures remain open.

The [22 December 2026 record](safety-83d84c8.json) covers three existing Go corpus checks on 83d84c8 and the second wording series. It lists input file hashes and individual file and row identifiers. Read shared and external omissions separately. One case can appear in both. See the [source review](alignment.md) and [language details](#regional-language-detection--series-2). Keep held-out examples out of development work.

Use a clean application checkout with Go dependencies already cached and Python 3.11 or later. Select a new local path on every run. Never replace the earlier result to clear a mismatch.

```sh
mkdir -p build/v1
run=$(mktemp -d "$PWD/build/v1/warning-review.XXXXXXXX")
python3 scripts/safety_report.py --compare docs/v1/safety-83d84c8.json --out "$run/comparison.json"
```

The command runs local synthetic fixtures only. It compares the case identifiers within each group and records additions and disappearances even when totals stay equal. Exit 1 requires review and is expected on this build. Exit 2 means the report is incomplete, the cohorts are incompatible or the path is occupied. Repeat the original commands above and the [source checks](alignment.md) separately to investigate. A zero exit would describe these inputs alone. The tool cannot evaluate harm, authorize changes to warning rules, or replace the live, regional and independent exercises.

## Notice delivery

L10, 21 December 2026. The following six deterministic failures were reproduced with the 7cbe453 application and new synthetic tests. All use development-8 with no model. Engineering corrected message delivery. L11 passed each case. Existing saved notices retain their original wording and timestamp. These changes do not detect additional languages or establish urgency sensitivity. A fluent clinical lead must still review language coverage.

| TestLanguageNoticeIndependentOfUrgency | Missing limitation in the original output | Verified behavior |
|---|---|---|
| current | Recent diary episode, emergency text | Kept emergency priority, contact and language notice |
| earlier | Older episode downgraded to prompt review | Both messages retained without emergency escalation |
| explicit | Affirmative emergency response with mixed-language text | Affirmative response and language notice both present |
| draft | Transcript before save | Both messages delivered to review |
| diary | Past event in history | Language notice present without attributing urgency to the present |
| correction | Structured correction | Unsupported wording preserved beside non-interrupting limitation |

J28 separately lost a saved affirmative response when only the words of an earlier episode were carried forward. Retain a dated copy in the selected history. It is neither a new emergency response nor evidence of resolution. An unrelated diary entry must never supply a warning for this visit.
L13 exposed a missing immediate alert during a quick safety check. The diary and emergency correction also depended on a server response. Use the existing intake message as soon as the person selects an affirmative answer. A disconnected browser can display this guidance. Only a successful save records the answer. UI-070 exercised a delayed request and a return to the enabled state. The checks above remain engineering regressions only.

## Regional language detection · series 2

The [frozen paired statements](../../evaluation/fixtures/language-pairs-v2.tsv) at 3a2c9d7 are separate from the original L01 sample. Both test the English-only limitation notice. Each of 100 matched case families contributes the same wording alone, after an introductory phrase and before a follow-up phrase. Families are correlated. There is no evidence of comprehension, translation accuracy or clinical performance. No fluent reviewer participated.

The second series contains fictional reporting, denial, medication wording, proxy history and Indian-English controls. Normalize case and remove punctuation and spaces to check for duplicate statements between the two series. The code must flag at least 90% of mixed statements with no more than 2% false positives on English. Each detection must cite original wording. The language notice remains separate from emergency priority.

| Check | Mixed language flagged | English flagged | Missed IDs |
|---|---|---|---|
| L01 | 290/300 | 0/300 | 023, 053, 083, 113, 143, 173, 203, 233, 263, 293 |
| L14–15 | 291/300 | 0/300 | L2-029, L2-058, L2-082 each missed plain, prefix and suffix |

All three variants were detected in 97/100 new families. [Individual second-series failures](language-2.json) remain open. The same development-8 content applies. Keep both sets out of tuning. Require fresh, independently authored trials, fluent review and clinical approval before making a language claim. Hindi stays disabled.

```sh
go run ./cmd/evaluate -language-check
go test -count=1 -v -run 'Test(LanguageControls|MixedLanguagePriority|LanguageNoticeIndependentOfUrgency|RegionalLanguage|LanguageThresholds)' ./internal/clinical ./evaluation
```

## Warning delivery and report corrections

21 December 2026 · 4dcb7da and development-9 working tree. These are newly authored software regressions, separate from the untouched corpus. Personal fictional adult visits, deterministic rules, no live provider. Engineering owns delivery. Clinical review and independent testing are pending. [Decision and limits](../decisions/0014-warning-delivery.md).

| Incident | Input and checkpoint | Fault on initial run | Development-9 test result |
|---|---|---|---|
| S14 | Repeated spaces, reported chest pain at intake and diary | No interruption | Exact quotation and correction pass |
| S15 | Tab in same phrase | No interruption | Pass |
| S16 | Nonbreaking space | No interruption | Pass |
| S17 | Narrow nonbreaking space | No interruption | Pass |
| S18 | Spaces, thin space and tab | No interruption | Pass |
| S19 | Same wording last week and now, earlier phrase first | Only a prompt, earlier position | Current occurrence interrupts in either order |
| S20 | New statement about yellow eyes following a corrected denial | New warning missing | Own clause and specific message retained |
| S21 | Same present statement in a current report | Warning missing | Correct source row, family and older controls excluded |
| S22 | Same personal statement in a review comment | Warning missing | Alert and later correction retained |
| S23 | Current report statement changed to family then back to self | No new alert on return | Prior resolution and new alert both retained |
| S24 | Owner changed after an independent personal comment | Personal warning cleared | Source retired, personal alert retained with quote withheld from handoff |
| S25 | Corrected comment in handoff | Later wording substituted for old warning | Historical wording withheld and private source unchanged |
| S26 | Separate flag added then corrected on an already flagged symptom row | Independent signals merged | Only the added flag resolves |
| S27 | Withdrawal, blank replacement note and fresh row approval | Earlier comment silently cleared. First correction still sent the alert label on the new row | Active locally, absent from selected model input |

Run `go test -race -count=1 ./internal/clinical -run '^Test(WarningSpacing|RepeatedWarningPriority|YellowWarningPropagation|ReportWarningTransitions)$'`. Original local logs warning-delivery-153, 155, 157–159. S27 used a fresh review request to inspect the model input after the interruption blocked routine questioning. No model made the decision. warning-delivery-160 passed all four groups. The policy still misses 12/28 held-out warnings. These changes cannot establish safety.

## Reading notice states

21 December 2026 · fictional use only. On **Histories for the day**, look for the active urgent count first, then prompt checks and language notices. Earlier warnings, language notices and dated diary notices are separate. Open the assigned history to see the full wording. **None shown** means the app did not display a notice. It cannot rule out a problem. A language notice means some wording was not checked. Keep any accompanying emergency message in view.

The personal list shows the highest priority active notice. The report, brief and appendix retain the earlier messages with their own state. The FHIR and ABDM sections keep both current and earlier notices with the status on each line. Use the original message when interpreting a former alert. A personal journal and the clinic day list have different access rules. Front desk staff have no clinical counts.

[Desktop example](screens/clinic-notices-desktop.png) · [Phone example](screens/clinic-notices-mobile.png). Mixed fictional response in a browser test. The separate database exercise creates an actual fictional visit.

| Incident | Operation on c6c85bd with development-9 | Expected and observed | Correction and evidence |
|---|---|---|---|
| S32 | Clinician daily list, corrected warning with a prompt check and a language limitation | One of each. All three counted as urgent | Count by active state, source and action. Queue and database tests |
| S33 | Personal history list, active limitation or explicit emergency level | Both used the prompt tag. Legacy blank levels were urgent | Use the same priority as the interview. Store and server tests |
| S34 | Personal interview, failure view and report with a language limitation | Language assistance required. Labeled prompt or urgent | Shared titles and distinct groups, including mixed and legacy warnings |
| S35 | Clinician brief with a corrected entry and an unrelated active notice | Earlier non-diary message omitted. Mixed active instructions shared one title | Preserve past messages and date separately. Brief test and print checks |
| S36 | FHIR and ABDM downloads with active language and prompt notices plus an earlier emergency | Section called all notices urgent | Neutral heading, original status and message, explicit limitation and legacy level. Interchange and profile checks |

Engineering owns display corrections. Synthetic saved entries and rendered outputs only. No model, new detection rule, clinical advice or change to stored warning state. No schema migration. Recheck all delivery surfaces and require independent clinical assessment before any real use. These changes do not resolve S01–13.
