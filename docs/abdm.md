# ABDM outpatient record export

December 2, 2026. For clinic mode. A clinician can download a visit's history as an ABDM outpatient consultation record: **Download ABDM record** on the history screen, or `GET /api/encounters/{id}/abdm`. It asks for the password again like the other downloads, and the access log records it.

The export is written from the published profile pages of the NRCeS FHIR Implementation Guide for ABDM, version 6.5.0 (`ndhm.in#6.5.0`). **It has not been validated against the guide's profile package or against any hospital's ABDM gateway.** See "What has been checked" below.

## What the record contains

A FHIR R4 `Bundle` of type `document` declaring the `DocumentBundle` profile. Its first entry is a `Composition` declaring `OPConsultRecord`.

| Resource | Profile declared | What goes in it |
| --- | --- | --- |
| Bundle | DocumentBundle | `meta.versionId` (the history revision), `identifier` with system and value, `timestamp`, a confidentiality label. No `request` or `response` on entries. |
| Composition | OPConsultRecord | Status `preliminary`. The fixed type 371530004 "Clinical consultation report". Subject, encounter, date, title. Authors: the patient (or the relative or carer who answered) and the software. |
| Patient | Patient | Name as registered. Identifiers: the hospital record number (type `MR`) and the ABHA number or address (type `ABHA`) when staff entered them; with neither, the app's own record identifier, labelled as local. Year of birth when known. No gender: the app does not ask for it. |
| Encounter | Encounter | Status `planned`, class ambulatory, the visit day, the clinic's name. |
| Condition | Condition | One: the reason for the visit in the patient's words, as text. Clinical status active, verification status unconfirmed. |
| MedicationStatement | MedicationStatement | One per medicine the patient said they take. The name as text, status `unknown`, the patient's words in a note. |
| AllergyIntolerance | AllergyIntolerance | One per allergy the patient reported. Text, unconfirmed. |
| FamilyMemberHistory | FamilyMemberHistory | One per condition the patient reported in a relative. The relationship stays in the patient's words. |

Sections with the profile's codes: chief complaint, allergies, medical history, family history, medications. Urgent warnings, who answered, open questions, the completeness count and any "topics to raise" follow as text sections without a code.

## Rules the mapping keeps

- **The patient's words stay text.** No SNOMED CT, ICD-10 or medicine code is assigned. The only codes are the ones the profiles fix: section and document types, identifier types and status values.
- **Only what the patient said they have becomes a resource.** Anything denied, uncertain, declined or about another person appears in the section text and never as a resource, so a receiving system cannot read "no fever" as a fever.
- **Nothing is marked verified.** The document is `preliminary`, and conditions and allergies are `unconfirmed`.
- **The ABHA is as typed.** The app checks its shape and nothing else.
- **The same history gives the same document identifiers.**

## What has been checked

- `internal/interchange/abdm_test.go` checks the mandatory elements and fixed values listed above, that every reference resolves inside the bundle, that entries match their section's allowed type, and that denied, uncertain and third-party items never become resources.
- The official HL7 validator, run offline, accepts a sample record as valid FHIR R4 with 0 errors. It reports that the ABDM profiles "could not be found", so **conformance to the ABDM profiles themselves is not verified.**

## What is left, and what it needs

1. **Validate against the ABDM profile package.** Download the package from the guide's downloads page (`https://nrces.in/ndhm/fhir/r4/downloads.html`, file `package.tgz`), then:

   ```sh
   ABDM_SAMPLE_OUT=build/abdm-sample.json go test ./internal/interchange/ -run TestABDMBundle
   docker run --rm -v "$PWD/build:/work" clinical-history:r4-profiles /work/abdm-sample.json -version 4.0.1 -ig /work/package.tgz -tx n/a
   ```

   Fix whatever it reports. Expect questions about `Encounter.class` and about elements whose pages could not be read in full when the mapping was written (parts of Patient, Encounter and MedicationStatement).
2. **The hospital's ABDM integration.** Sending a record through ABDM needs the hospital's Health Information Provider registration, its gateway credentials, consent artefacts and a verified ABHA. None of that is built: this is a file a clinician downloads, not a connection to ABDM.
3. **The hospital's own system.** Ask which record type its system accepts. If it wants uploaded documents and not structured histories, the fitting profile is `HealthDocumentRecord` with the printed brief attached, which is a smaller change than this mapping.
4. **Codes.** If the hospital wants coded complaints or medicines, a clinician or a terminology service has to assign them. The app will not guess codes from a patient's words.
