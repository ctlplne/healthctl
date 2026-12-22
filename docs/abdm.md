# ABDM outpatient record export

December 21, 2026. For clinic mode. A clinician can download a visit's history as an ABDM outpatient consultation record: **Download ABDM record** on the history screen, or `GET /api/encounters/{id}/abdm`. It asks for the password again like the other downloads, and the access log records it.

Use fictional information only. The [NRCeS guide](https://nrces.in/ndhm/fhir/r4/downloads.html) is pinned to `ndhm.in#6.5.0`. Four synthetic files passed the offline structural profile exercise below. Generated downloads receive no automatic validation. No external terminology service, hospital system, ABHA verification or gateway participated.

## What the record contains

A FHIR R4 `Bundle` of type `document` declaring the `DocumentBundle` profile. Its first entry is a `Composition` declaring `OPConsultRecord`.

| Resource | Profile declared | What goes in it |
| --- | --- | --- |
| Bundle | DocumentBundle | `meta.versionId` (the history revision), `identifier` with system and value, `timestamp`, a confidentiality label. No `request` or `response` on entries. |
| Composition | OPConsultRecord | Status `preliminary`. The fixed type 371530004 "Clinical consultation report". Subject, encounter, date, title. Authors: the person (or the relative or carer who answered) and the software. |
| Patient | Patient | Name as registered. Identifiers: the hospital record number (type `MR`) and the ABHA number or address (type `ABHA`) when staff entered them; with neither, the app's own record identifier, marked local with [HL7 PI](https://terminology.hl7.org/6.0.2/CodeSystem-v2-0203.html) from the [identifier types](https://nrces.in/ndhm/fhir/r4/ValueSet-ndhm-identifier-type-code.html). Year of birth when known. No gender: the app does not ask for it. |
| Encounter | Encounter | Status `planned`, class ambulatory, the visit day, the clinic's name. |
| Condition | Condition | The concern as unconfirmed text for an ordinary interview. For report-first visits or histories with reviewed rows the original question stays in the narrative without an active condition. |
| MedicationStatement | MedicationStatement | One per medicine the person said they take. The name as text, status `unknown`, the person's words in a note. |
| AllergyIntolerance | AllergyIntolerance | One per allergy the person reported. Text, unconfirmed. |
| FamilyMemberHistory | FamilyMemberHistory | One per condition the person reported in a relative. The relationship stays in the person's words. |

Sections with the profile's codes: chief complaint, allergies, medical history, family history, medications. Urgent warnings, who answered, open questions, the completeness count and any "topics to raise" follow as text sections without a code.

## Rules the mapping keeps

- **The person's words stay text.** No SNOMED CT, ICD-10 or medicine code is assigned. The only codes are the ones the profiles fix: section and document types, identifier types and status values.
- **Only what the person said they have becomes a resource.** Anything denied, uncertain, declined or about another person appears in the section text and never as a resource, so a receiving system cannot read "no fever" as a fever.
- **Nothing is marked verified.** The document is `preliminary`, and conditions and allergies are `unconfirmed`.
- **The ABHA is as typed.** The app checks its shape and nothing else.
- **The same history gives the same document identifiers.**

## What to check before sharing

Review the recipient, registration, history revision, confirmation, source of each statement and warning history. Both formats omit original reports, structured report rows, superseded findings, staff readings, private checks, imported lab feed and drafts. A statement that quotes a result in the person's own account can still appear. Use **Download FHIR** for the reviewed observations, or JSON with sources for fuller provenance. Follow the [local exercise](v1/connectors.md). This is a preliminary file. Hospital acceptance, consent, regional terminology, identity and permitted transfer require separate review.

## Repeat the offline profile check

Stage only the approved public definitions. Keep the following filenames in a private directory under build. The [verifier](../scripts/verify_abdm.py) pins all three digests and checks the validator JAR. Do not substitute a newer package if a download changes.

| Local file | Source |
|---|---|
| package.tgz | [NRCeS 6.5.0](https://nrces.in/ndhm/fhir/r4/downloads.html) |
| hl7.terminology.r4-6.0.2.tgz | [HL7 R4 terminology 6.0.2](https://packages.fhir.org/hl7.terminology.r4/6.0.2) |
| hl7.fhir.uv.extensions.r4-5.1.0.tgz | [HL7 R4 extensions 5.1.0](https://packages.fhir.org/hl7.fhir.uv.extensions.r4/5.1.0) |

The image build needs access to public software and specification dependencies. The build context contains only the validator tools and test sources. Stage the project's Go dependencies before disconnecting. From the repository root, with the three files in build/v1/abdm-116, run

```sh
docker build -f tests/fhir/profile.Dockerfile -t healthctl-1-qa:r4-profiles tests/fhir
python3 scripts/verify_abdm.py build/v1/abdm-116
```

The command generates fresh synthetic documents in a private temporary directory. Only these and the verified definition files are mounted for input. Docker denies external networking and image pulls. The validator still attempts package version discovery at startup. These lookups failed as expected and it used its local cache. Server terminology is disabled. The tool can exit successfully even on invalid input, so the checker reads every OperationOutcome, its file and validator version and the exact findings.

[Results I06–10 and I13–15](v1/runs.md) use HL7 validator 7.0.6 and FHIR 4.0.1. The consultation, report-first question with a local identifier, carer account and attached PDF returned zero errors and zero warnings. Eight independent controls failed as required, one missing version and one changed document code per example. Twelve informational items remain.

- The two original outpatient examples each have two free-text sections outside the named slices. The regular example carries the warning and mapping limits. The report-first example carries completeness and mapping limits.
- The carer account keeps four free-text sections for the reporter, open questions, completeness and mapping limits. A first-person concern needing clarification stays in the narrative without creating a Condition.
- The three examples with ABHA refer to the guide's draft identifier code system.
- The PDF media type could not be checked against an external terminology server. The separate schema and attachment exercise requires `application/pdf`, matching decoded length and a PDF header. This cannot establish terminology validation.

An earlier report-first sample raised two warnings about an uncoded internal identifier. It now carries PI. The profile requires the display too. Two exact external labels are kept in [identifier terminology](../internal/interchange/hl7-v2-0203.json), checked against the pinned [HL7 v2-0203 table](https://terminology.hl7.org/6.0.2/CodeSystem-v2-0203.html) and restricted to the coding fields. The local identifier description remains separate. Earlier I08 failures concerned content even though two positive examples passed the profile check. Preserve both kinds of test.

## Preliminary health document · 2026-12-21

The separate **ABDM history with PDF** download uses a confirmed visit revision. It declares the [HealthDocumentRecord](https://nrces.in/ndhm/fhir/r4/StructureDefinition-HealthDocumentRecord.html) and [DocumentReference](https://nrces.in/ndhm/fhir/r4/StructureDefinition-DocumentReference.html) profiles. A single section carries a local PDF and a mapping-loss narrative. The device assembled the attachment. No clinician signature or ABHA verification is implied. See the [connector exercise](v1/connectors.md) for required roles, trial data, character limits and local validation. Verify identifiers and current and prior warnings before sharing. Passing base R4 schema checks cannot establish ABDM conformance or acceptance.
