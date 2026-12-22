# Brief for Indian healthcare counsel

December 2, 2026. Prepared by the maintainers for the lawyer who will advise on a hospital pilot. **This is not legal advice and reaches no legal conclusion.** It describes what the software does, lists what was read, and asks questions. The regulatory summary in section 4 comes from secondary sources that could not be checked against the Gazette or the regulators' own sites, and must be verified.

## 1. What the software does

healthctl is self-hosted software a hospital runs on its own server. For an outpatient visit:

1. Front desk staff register a patient (name; optionally a record number, year of birth and ABHA number or address) and start a visit. The app gives a link that lasts 12 hours and opens only that visit.
2. The patient, on their own phone or a clinic tablet, reads two notices and agrees before starting. A relative or carer can answer for them and says who they are.
3. The patient describes their concern in their own words and answers follow-up questions. The app's own fixed lists decide most questions. A language model, chosen by the hospital, proposes some follow-up questions and extracts findings from the patient's words; the app accepts a finding only with an exact quotation from the patient.
4. Fixed keyword rules, independent of the model, show a warning if the patient's words match an urgent sign ("seek emergency care now" or "get this checked promptly").
5. The patient reviews and confirms the history.
6. A clinician signs in and reads it: the history, the warnings shown, what was not asked, and a count of how much of the app's own checklist was covered. A clinician cannot change it.

Optional and currently **not available to patients in clinic mode**: "Topics to raise at your visit", a software-generated list of possible conditions with a fixed notice that it is not a diagnosis, shown alphabetically with no probabilities or scores. An owner using the app for themselves can request it.

Nothing in the app has been reviewed by a clinician. Every screen that shows clinical content says so.

## 2. Personal data and where it goes

| Data | Where it is kept | Who can see it |
| --- | --- | --- |
| Patient name, record number, year of birth, ABHA | The hospital's own database, encrypted with a key the hospital holds | Front desk staff, clinicians, the installation owner |
| The patient's answers, findings, warnings | Same | Clinicians and the owner. Front desk staff see only the name and whether the history is finished. |
| The patient's words, to choose the next question | Sent to the model provider the hospital selected. The patient is told the destination before starting. | The provider, under whatever terms the hospital has with it |
| Access log: who opened which record and when | The hospital's database | The owner |
| Backups | Wherever the hospital stores them, encrypted | Whoever holds the backup key |

The maintainers operate no service and receive no patient data. Whether patient data leaves India depends entirely on the model provider the hospital chooses; a locally hosted model sends nothing outside the hospital.

## 3. What is already built that bears on compliance

- **Notice and consent.** Before starting, the patient sees who keeps the answers and for how long, who can read them, where they are sent, that any question can be skipped, and who to ask about their record, and ticks to agree. The visit stores the version of the notice agreed to and the time. A changed notice must be agreed to again. The wording is a draft for you to replace: see `visitConsent` in `internal/server/clinic.go`.
- **Erasure.** The owner can delete a patient's record with every visit and history. The access log keeps who deleted which record identifier and when, with no patient details.
- **Retention.** A configurable number of days after the last visit, after which records are deleted automatically. Off until the hospital sets it. Backups made earlier still contain deleted records until those backups expire.
- **Security.** Encryption at rest, per-role access enforced by the server, short-lived visit links stored only as hashes, password re-entry for downloads, an audit log of every read.
- **Children and pregnancy.** Histories for under-18s and for pregnancy-related concerns can be saved without an interview. Both specialist interviews are unavailable.
- **Withdrawal.** There is no "withdraw consent" button for the patient. A patient asks the clinic's named contact, and the owner deletes the record.
- **Not built:** a patient's own access to or correction of a confirmed history after the visit link expires; breach notification tooling; a consent record a patient can download; a grievance channel.

## 4. What we read (secondary sources; verify each)

*Digital Personal Data Protection Act 2023 and Rules 2025.* Commentary reports the Rules were gazetted on 13 or 14 November 2025, with the notice, security, breach, retention, children's data and rights provisions applying from May 2027, and consent-manager provisions from November 2026. A proposal in January 2026 to shorten the timeline was reported; we could not confirm whether it was notified. Reported contents: a notice that stands alone, in plain language, itemising the data and purposes, with a means to withdraw consent and to complain to the Board; breach notification to affected people without delay and to the Board with a detailed report within 72 hours; a 48-hour notice before erasure and one year of logs; verifiable parental consent for children with an exemption for clinical establishments and healthcare professionals limited to providing health services to the child; cross-border transfer allowed subject to government conditions. Sources: Hogan Lovells (17 Nov 2025), Shardul Amarchand (Nov 2025), SCC Online (26 Dec 2025), a third-party reproduction of the rule text at dpdpa.com.

*CDSCO, medical device software.* Commentary reports a draft guidance of 21 October 2025 and a final guidance of 21 July 2026 (Doc No. CDSCO/MD/GD/MDSW/01/2026) that classes standalone software A to D by the significance of the information it provides and the seriousness of the condition, asks for an intended-use statement saying whether the software informs, supports a decision, diagnoses, recommends treatment or triages, and excludes wellness software, data storage and hospital information systems without an independent medical purpose. Sources: Nishith Desai, BioSpectrum (27 July 2026), Cyril Amarchand (Jan 2026). We could not open the guidance itself.

*Telemedicine Practice Guidelines 2020.* Reported to say AI platforms may assist a practitioner and may not counsel patients or prescribe; their scope is teleconsultation.

*Others reported as relevant:* the ABDM Health Data Management Policy, the Clinical Establishments Act and state rules on record keeping, the EHR Standards 2016, and the IT Act SPDI Rules 2011 until section 43A is omitted.

## 5. Questions

**Data protection**

1. Which regime governs a pilot that runs before the DPDP provisions apply: the SPDI Rules alone, or both? What should the hospital do now so that nothing has to be redone in 2027?
2. Is the hospital the sole Data Fiduciary? Are the model provider, and the maintainers as software suppliers who never receive data, Data Processors or neither? What must the hospital's contract with the model provider contain?
3. Is the notice in section 3 adequate, and what must change? Must it name the model provider and the country it processes in? Must it be available in a language other than English when the interview itself is English only?
4. Is consent the right basis, or does treatment by a clinical establishment have another one? If consent, how should withdrawal work mid-interview and after the visit?
5. May a foreign-hosted model provider be used for patients' words today, and after the cross-border rules apply?
6. For patients under 18, does the clinical-establishment exemption cover a history taken before the visit, or is verifiable parental consent needed? Is a carer's statement of who they are enough for an adult who cannot answer?
7. How long must, and how long may, the hospital keep a pre-visit history? Does a patient's erasure request override the state's medical-record retention period or the one-year log rule, or the reverse? Is keeping a record identifier in the access log after erasure acceptable?
8. Is a 12-hour link handed over at the front desk adequate identification of the patient? Is an unverified ABHA number acceptable to store?
9. What must the hospital be able to do within 72 hours of a breach, and what should the software provide to support it?

**Medical device regulation**

10. Under the July 2026 guidance, is each of these a medical purpose: (a) questions chosen from fixed lists, (b) follow-up questions proposed by a language model, (c) keyword warnings telling a patient to seek urgent care, (d) the completeness count shown to the clinician, (e) "Topics to raise at your visit"?
11. Does (c) amount to triage? Does (e) amount to diagnosis or decision support despite its notice? If either brings the software in, which class, and who is the manufacturer of open-source software a hospital installs itself?
12. Does keeping (e) switched off for patients in clinic mode change the answer? Would removing (c) make the software less safe while making it less regulated, and how should that be weighed?
13. What claims must the hospital and the maintainers avoid in describing the pilot?

**Clinical and professional**

14. Do the telemedicine guidelines' limits on AI apply to an in-person outpatient tool used before the consultation? Is a warning or a topic list "counselling"?
15. Does the pilot need ethics committee approval or registration as research if the hospital measures how well it works?
16. Who is liable if the app fails to warn, or warns wrongly, and what should the notices and the hospital's agreement with the maintainers say?

**ABDM**

17. Does a pilot that does not connect to ABDM fall under the Health Data Management Policy? Does offering an ABDM-format download change that?

## 6. What changes when you answer

| Your answer on | Changes |
| --- | --- |
| Notice and consent wording | The text in `visitConsent`; its version changes, so every new patient agrees to the new words |
| Retention | The hospital sets `CLINICAL_PATIENT_RETENTION_DAYS` and its backup retention |
| Children | What consent, carer checks and future approval process would be required for child interviews |
| Model provider | Which provider the owner may select; possibly a locally hosted model only |
| Medical device status | Whether topics stay off, whether warnings need a licence or a different wording, and what the screens may claim |
| Breach and rights | New work: an export for the patient, a breach report from the access log, a grievance contact |

## Publisher links for the 1.0 review

Counsel should assess linking, attribution, text and data mining, caching, quotation, indexing, display, redistribution and model disclosure separately for each version and intended jurisdiction. The [development directory](../internal/clinical/content/in-guidance.json) contains bibliographic pointers only. No permission to quote, train, index or redistribute is inferred from access to a public website. Review the status of any source before moving text into a passage pack. Check the consequences of a user opening an external publisher page, including disclosure of the selected topic and network metadata.
