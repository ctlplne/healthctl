# Local connector exercises

2026-12-21 · Migration 021. Use only synthetic identities and results. No external registration, delivery or chart access is part of these exercises.

| System | Direction and permission | Scope exercised | Limits |
| --- | --- | --- | --- |
| Local SMART fixture, FHIR R4 | Personal owner authorizes read access to lab Observations | [Portal guide](../ehr.md), selection before storage, no writes | Clinic and live portal testing separate |
| LAB at SYNTH, v2.5.1 | Assigned clinician pastes one test ORU, no network | Name, hospital identifier, year, numeric result, order, timing, source flags, range, local ACK | No production feed or transport |
| FHIR R4 4.0.1 | Assigned clinician downloads current readings | Eight types, units, time, context, local author and correction status | No name, chart linkage, warnings or verification |
| ABDM 6.5.0 | Clinician downloads OPConsultRecord or HealthDocumentRecord | [Mapping and limits](../abdm.md), preliminary history and embedded PDF | [Three offline samples and six controls](../abdm.md#repeat-the-offline-profile-check) · no remote terminology or gateway |
| Brief and R4 document | User initiates a protected download or grants scoped read access | [Handoff](../handoff.md) | No automatic write-back |

## Local lab health check

1. In Evaluate healthctl create a clinician, register Fictional Ivy, hospital number SYN-001, birth year 1984. Assign the clinician. Complete and confirm a fictional history in the visit session. Keep a second clinician unassigned to check isolation.
2. Sign in as the assigned clinician. Open the history and select Test laboratory connector, then Load fictional ORU. Check identity and preview. Check the original source, order, flags and units. Confirm before accepting. The local acknowledgment should say AA with MSG-01. Repeating it should show Already received. No transport sends the acknowledgment.
3. Change MSG-01 to MSG-02, the header time from 140500 to 140600, the last F to C and the value from 12.5 to 13.7. Preview and accept again. Entry two supersedes one. Previous visit documents require fresh review. The result is separate from self-report, model context, drafts and downloads.
4. Try a different record number or a reused control ID with a different value. AR means unsupported format or identity. AE means a conflict or stale preview. Only a valid header can receive a correlated ACK. Quarantine stays in this browser form until discarded. Check source records and duplicates before trying again. Never change identifiers merely to force a match.
5. Without this connector, use ordinary report review. After an uncertain network response reopen the visit and check the result list first. Reset the fictional clinic to remove entries.

This [HL7 v2.5.1](https://www.hl7.eu/HL7v2x/v251/std251/ch07.html) test subset accepts only MSH, PID, OBR and OBX in that order, one of each. Use the on-screen example as the exact field template. Processing ID T, original [acknowledgment mode](https://www.hl7.eu/HL7v2x/v251/std251/ch02.html), explicit numeric timezone, local code system L, one result per order. Exact record number and LOCAL assigning authority, family and given names and birth year must match a single registration. No partial panels, escapes, free text notes, production identifiers or interpretation. Use mg/dL, mmol/L, g/dL, 10*9/L or percent. Supported source flags are N, H, L, HH, LL or empty. Empty range or flag stays absent. Check critical flags directly. The adapter never calculates clinical urgency. The encrypted visit ledger stores the structured result and review metadata. It discards the pasted message and full birth date. Corrections require a fresh control ID, later sending time and the same order, specimen time, code, label and visit.

## Local download checks

From the assigned visit open Measurements, record a reading, then Download current measurements. Correct it and download again. The earlier reading must disappear from the new file. [R4 vital sign codes](https://hl7.org/fhir/R4/observation-vitalsigns.html) and UCUM units apply. Glucose has no inferred specimen or method. No mapping converts units or identities. Correcting the saved reading cannot recall old downloads. Protect or dispose of those separately.

Check the [phone](screens/abdm-mobile.png) or [desktop](screens/abdm-desktop.png) preview against the displayed revision. From a confirmed history expand ABDM history with PDF. Verify the identifiers, revision, warnings and omissions before any authorized use. Downloads may require a fresh password. For a changed history reopen and reconfirm first. The built-in PDF font supports Windows-1252. An unsupported character blocks the entire attachment. Use full JSON to preserve other scripts.

Run the checks from the root after building the local R4 validator.

```sh
mkdir -p build/v1
HEALTHCTL_FIXTURE_DIR="$PWD/build/v1" go test -race -count=1 ./internal/interchange ./internal/ehr
python3 scripts/test_postgres.py 'TestMeasuredVisitPostgres|TestTestLabPostgres|TestConsultationPostgres'
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19744 python3 scripts/verify.py rehearsal
for file in health-document measurements
do
  docker run --rm -i --network none --entrypoint python3 clinical-history:r4-validator /validator/clinical_exports.py < "build/v1/$file.json" || exit 1
done
```
