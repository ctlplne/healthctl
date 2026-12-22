# Verify a fictional calculation

## Clinician exercise

In **Evaluate healthctl**, create a clinician account. Use another browser profile to sign in as that clinician. Before opening a visit, expand **Calculator examples · fictional inputs**. Choose **Load fixed examples**, then choose a calculation. Compare each input with its stated origin. Read the missing-input result and the status after a history change. [Example worksheet](screens/fixed-score.png).

The examples are fixed software tests on separate fictional encounters. They never use an open record. The inputs cannot be edited, uploaded, added to a visit or sent to a model. Only the rehearsal clinician can request them. The clinic logs access and discards the examples. The history and observation numbers in the examples belong solely to the fixture. No dates, classifications, advice or treatment decisions are generated.

For a connected record exercise, use **Fictional BMI exercise** on a confirmed fictional adult history. In personal practice enter height and weight with units. A clinician selects current observations from an assigned visit. Correct a measurement, reload the readings and check that the earlier result is outdated. Submitting an identical receipt returns the saved result. A repeated receipt for a different result cannot replace it.

## What was checked

| Exercise | Calculation checks | Remaining work |
|---|---|---|
| BMI | At the display precision of one decimal, 70 kg at 1.70 m produced 24.2 in the [NHS example](https://www.nhs.uk/health-assessment-tools/calculate-your-body-mass-index/calculate-bmi-for-adults). The [WHO example on page 13](https://cdn.who.int/media/docs/default-source/cardiovascular-diseases/booklet-know-your-cardiovascular-disease-risk-take-action.pdf#page=13) at 58 kg and 170 cm produced 20.1. The registry also checks inches and pounds. | The exercise requires age 20 or above. Category thresholds, including regional thresholds, remain disabled. |
| eGFR | [2021 equation](https://www.kidney.org/professionals/ckd-epi-creatinine-equation-2021) and [verification table S1](https://www.kidney.org/recommendations-implementing-ckd-epi-2021-race-free-egfr-calculation-guidelines-clinical). Eight numerical checks at published whole-number precision across both coefficients and two ages. Each ran in mg/dL and with both supported spellings of micromoles per litre. A missing coefficient selector blocks the result. | No clinical activation. Require an authorized standardized serum creatinine source, collection and assay context, range check, appropriate input confirmation and clinician review. Never infer the selection from a name or pronoun. |
| PHQ-9, GAD-7, AUDIT-C | Synthetic point arrays only. Bounded integers, missing answers and prohibited roles. The independent PHQ-9 item 9 interruption is exercised with an incomplete response set. This tests application logic without asking any questionnaire. | Exact form and use permissions, supported language, response capture, escalation rehearsal, published examples and approval. |
| CHA₂DS₂-VASc and Centor | Synthetic point flags, missing inputs and boundaries. The first also checks age 64, 65, 74 and 75. | Verify eligibility, definitions, history and examination sources, published examples, rights and approval for each. |

The rehearsal is separate from the clinical activation gate. See the [source and rights notes](../../THIRD_PARTY_NOTICES.md) and [development registry](../../internal/clinical/content/calculators.json). A clinical owner must select and verify each source, population, exclusion, input, conversion, warning, threshold and follow-up rule. The maintainer and rights reviewer must clear each exact edition and territory. Repeat reviewed examples and corrections before considering a separate activation change. No runtime flag enables these examples for care.

## Repeat on the local development branch

```sh
MODEL_LIVE=0 go test -race -count=1 ./internal/clinical -run '^Test(SecondPublishedBMIExample|CalculationExamples|KidneyEquationCheckpoints|ArithmeticRegistry|QuestionnaireWarningIndependent)$'
python3 scripts/test_postgres.py 'TestMeasurementInvalidatesApprovalPostgres|TestObservationRotationPostgres|TestWorkspaceBoundariesPostgres|TestEvaluationResetPostgres'
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19744 python3 scripts/verify.py rehearsal
```
