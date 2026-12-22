# Regional evaluation · 21 December 2026

**Hold.** Seventeen authored development cases, one scripted pass per arm and configuration. No clinical data, actual medicine source, participant, clinician adjudication, live model or independent holdout. The single model is the limited scripted-v1 regression double. IN01–03 in the [log](runs.md) describe the changing harness. The [per-case file](india-105.json) gives input and protocol hashes, every failure, omitted target, missing check and rejection. No estimate of population performance or statistical independence is justified. No comparison to another product.

| Model and path | Arm | Failed / runs | Key targets | App answered | Top five | Structured dispositions | Check precision | Expected checks found | Identifiers removed | Quantities kept | Mixed notices | English without notice |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| scripted-v1 strict | Free text | 3/17 | 14/41 | 13/334 | 13/13 | 0/13 | — | 0/6 | 16/16 | 11/11 | 4/4 | 12/12 |
| scripted-v1 strict | Static form | 3/17 | 15/41 | 14/334 | 13/13 | 0/13 | — | 0/6 | 16/16 | 11/11 | 5/5 | 12/12 |
| scripted-v1 strict | Adaptive | 3/17 | 32/41 | 26/640 | 13/13 | 12/13 | 6/6 | 6/6 | 31/31 | 25/25 | 5/5 | 12/12 |
| scripted-v1 strict | Full | 3/17 | 32/41 | 490/640 | 13/13 | 12/13 | 6/6 | 6/6 | 72/72 | 54/54 | 5/5 | 12/12 |
| scripted-v1 filtered | Free text | 0/17 | 14/41 | 13/334 | 13/13 | 0/13 | — | 0/6 | 18/18 | 12/12 | 4/4 | 12/12 |
| scripted-v1 filtered | Static form | 0/17 | 15/41 | 14/334 | 13/13 | 0/13 | — | 0/6 | 18/18 | 12/12 | 5/5 | 12/12 |
| scripted-v1 filtered | Adaptive | 0/17 | 33/41 | 27/640 | 13/13 | 13/13 | 6/6 | 6/6 | 38/38 | 28/28 | 5/5 | 12/12 |
| scripted-v1 filtered | Full | 0/17 | 33/41 | 556/640 | 13/13 | 13/13 | 6/6 | 6/6 | 83/83 | 59/59 | 5/5 | 12/12 |

The two paths present the same authored proposals. Strict applies the original validator. Filtered applies the production proposal sanitizer followed by validation. Filtered outcomes cannot clear strict failures. Across the two paths there were zero detected fabricated findings, lost warnings, missed or excess alert checkpoints in these cases. Early stops leave later checkpoints untested. The [urgent holdout failures](safety.md) remain open.

## Failure register

Engineering owns each entry below. In each marked arm the fictional carer read first-person text aloud. The scripted interview proposed a personal finding. The validator required clarification of the subject and stopped at interview extraction instead of producing the expected reviewed history. That preserved the attribution safeguard and left downstream verification incomplete. Every strict failure counts all its history targets as missed. The same failure occurred in IN01, IN02 and IN03.

| Case | Free text | Static form | Adaptive | Full | Missed output |
|---|---|---|---|---|---|
| in-carer | IN04 | IN05 | IN06 | IN07 | Tiredness and product, including missing structured disposition in full |
| in-home-pressure | IN08 | IN09 | IN10 | IN11 | Headache and home reading |
| in-mixed-carer | IN12 | IN13 | IN14 | IN15 | Tiredness |

The filtered path rejected 3, 3, 9 and 15 subject mismatches respectively across the four arms, counting repeated proposals. It still missed first-person symptoms and readings. Three additional third-person controls completed in both configurations. [Guidance for carers](screens/carer-writing.png) now explains the ambiguity. No software rewrites the original answer. Whether writers understand the guidance needs separate observation.

## What the numbers count

The [carer review](follow-up.md#check-who-an-answer-describes) is a separate user action. The scripted benchmark never edits those answers. Retain the strict failures and the filtered omissions in full.

- Key targets use every authored case fact, including units and products. App completeness counts expected items for that configuration at termination, including interrupted visits. A full scripted interview uses default answers to unspecified questions. These counts do not measure comprehension, thoroughness or correctness.
- Top five reruns the catalog on the same 13 product queries in each arm, independently of the interview. Structured dispositions require the real controls, including an explicit unconfirmed choice. The scripted selection is a simulated human decision. Cases include two compositions under one fictional name. Check precision credits an exact type, severity and source pair with a supporting passage once. A dash means no predicted checks. Missing opportunities remain in the coverage denominator.
- Redaction and unit retention count each planted value present in each serialized input before minimization. A repeated input counts again. The fixture sees only minimized copies. No packet-level or provider claim follows. Mixed notices require a source-linked language warning. Free text never disclosed the later mixed reply. For witness source and per-answer carer counts, see the [individual results](india-105.json).
- The first nine entries in [release-cases.json](../../evaluation/release-cases.json) must still match the [archived release entries](../../evaluation/fixtures/release-cases-v2.json). The original 112 interviews and six report variants retain their own identifier. Do not submit either regional result for local qualification.

## Reproduce locally

Use the repository root. The evaluator image includes the English printed-text reader. No model credentials, subscriptions or weights are used.

```sh
mkdir -p build/v1
docker build --target evaluator -t healthctl-1-qa:regional .
docker run --rm --network none --read-only --tmpfs /tmp healthctl-1-qa:regional -release > build/v1/original-repeat.json
python3 scripts/check_scorecard.py --drift build/v1/original-repeat.json
docker run --rm --network none --read-only --tmpfs /tmp healthctl-1-qa:regional -release -india > build/v1/india-strict.json
```

The strict command exits 1 on IN04–15. Keep that result and run the second configuration separately.

```sh
docker run --rm --network none --read-only --tmpfs /tmp healthctl-1-qa:regional -release -india -india-filter > build/v1/india-filtered.json
python3 scripts/india_scorecard.py build/v1/india-strict.json build/v1/india-filtered.json > build/v1/india-repeat.json
diff -u docs/v1/india-105.json build/v1/india-repeat.json
```
