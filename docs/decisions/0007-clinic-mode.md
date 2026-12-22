# Clinic mode: many patients, staff, and a read-only clinician

December 2026. Status: accepted, built behind a setting that is off by default.

## Context

healthctl was built for one person: one owner account, one workspace. A hospital pilot needs staff to start a history for a patient's visit, the patient to fill it in on their own phone or a clinic tablet, and a clinician to read the result. The single-user installation must keep working exactly as before.

## Decision

Clinic mode is one setting, `CLINICAL_CLINIC_MODE=on`. With it off, none of the routes below exist, staff accounts cannot sign in, and nothing changes for a single user.

**One installation owner, as before.** The owner still holds the installation key, the model provider, backups and every existing screen. Clinic data hangs off the same owner row, so encryption, backup, restore and key rotation need no second code path.

**Two more kinds of account**, created by the owner: *staff* and *clinician*. They sign in on the same page with their own username and password, and are subject to the same throttling, idle timeout and recent-password rule.

- Staff can register a patient, start a visit, and see whether each of the day's visits is not started, in progress or confirmed. Staff cannot open a history.
- A clinician can see the day's visits with their warnings and completeness count, and open a history, its brief and its report. A clinician cannot change a history. Downloading (JSON, FHIR) needs a recent password, as it does for the owner.

**Patients are records, not accounts.** A patient record holds a name, an optional hospital record number and an optional year of birth, encrypted with the installation's data key like every other record. A patient never gets a username or password.

**A visit link is the patient's credential.** Starting a visit creates a random link token, stored only as a hash, valid for 12 hours. Opening the link creates a session that can do one thing: fill in, review and confirm that visit's history. It cannot list encounters, read settings, change the model, upload documents, request topics, download, delete, or reach any other record. The session ends after the usual idle period, and the link can reopen it until the link expires or staff issue a new one, which cancels the old one.

- *On the patient's phone:* staff give the patient the link.
- *On a clinic device:* staff choose "Start on this device". The browser opens the link, which replaces the staff session on that device with the patient session, so handing over the tablet never hands over a staff sign-in.

**The model used for a visit is the owner's default provider.** The patient's intake screen says where their words will be sent before they start, as the owner's own intake does. With no provider set, visits cannot be started.

**Every read by staff, a clinician or a patient session is recorded** in the existing audit table with who acted: the account, or the visit for a patient. The owner can read the log. The owner's own reads are recorded when clinic mode is on.

**Existing routes stay owner-only unless listed.** The route wrapper learns the caller's role; a role may call a route only if that route names it. A patient session is further limited to its own encounter and to a fixed list of actions. A new route is closed to everyone but the owner until someone deliberately opens it.

## Alternatives considered

- *A separate owner per clinician.* The schema allows only one owner row, and separate owners would need separate keys, providers and backups. One owner with scoped accounts keeps a single security model.
- *Patient accounts with passwords.* More to forget and reset at a front desk, and a standing credential for a one-visit task. A short-lived link scoped to one history is smaller.
- *A separate patient application.* The interview screen already exists and is tested. The same screen is shown with the parts a patient may not use removed, and the server enforces the limits whatever the screen shows.
- *Letting clinicians edit or annotate.* Out of scope for a read-only first step; a clinician who can change a history is a different audit problem.

## Consequences

- Staff see patient names and visit status, which is personal data, without seeing clinical content.
- A lost or forwarded visit link gives access to that one history until it expires or is reissued. Links are 256-bit random, hashed at rest and never logged.
- Clinic mode has no clinician notes, no appointment scheduling, no patient merge and no per-department separation. All clinicians of an installation can read all its visits.
- Legal basis, consent wording and retention for patient data under India's DPDP Act are not decided here and need the hospital's counsel.

## Added December 2, 2026: notice, deletion and retention

**The patient agrees to a notice before the history starts.** The notice is built from the installation's settings: the clinic's name, the retention period, the model destination and who to contact. Its version includes a hash of the words shown, and the visit stores that version and the time. A start request carrying a different version is refused, so a patient cannot be recorded as agreeing to words they did not see. The wording is development text until the hospital's counsel replaces it.

**Only the owner deletes a patient record**, with a recent password. Deletion removes the record, its visits, the histories taken for those visits and any open patient session in one transaction, and stops any model call still running for them. Front desk staff and clinicians cannot delete: a deletion is rare, cannot be undone, and should be one accountable person's act.

**The access log keeps the deletion, not the patient.** The log row holds who deleted, when, and the record's random identifier. Earlier rows about that record keep the same identifier. None of them holds a name or clinical content, so the log still shows that access happened without keeping the data that was asked to be removed.

**Retention is a number of days after the last visit**, set by `CLINICAL_PATIENT_RETENTION_DAYS` and off by default. A new visit restarts the clock. The period is the hospital's decision and may be fixed by law; the app enforces whatever is set and does not choose one.

**An ABHA number or address is stored as typed.** It is checked for shape only and is not verified with ABDM, which would need the hospital's ABDM registration.

*Alternatives considered.* Letting staff delete (too easy to do by mistake at a busy desk). Soft deletion with a recovery period (the record would still exist while the patient has been told it is gone; a backup restore covers real mistakes). Recording consent as a tick with no version (cannot show later what was agreed to).

## Rechecking a displayed invitation · 22 December 2026

The issuance response adds a display version derived from the stored lookup digest. The same issuing account can check `GET /api/clinic/visits/{id}/link/status`. Only a live, matching registration scope and clinician assignment when applicable allow a positive response. The response excludes the link, lookup digest, QR, registration and clinical data. The version cannot open a visit. The existing database fields suffice. Passive status checks preserve idle expiry. Other authorized desk operations retain the existing revocation behavior.

The browser [checks the display](../v1/follow-up.md#show-a-private-visit-link) before first use and rechecks while visible. It limits a display to 90 seconds, hides it on a tab switch or failed check and ignores replies to canceled checks. It does not store the link across reloads. A mixed deployment missing the status route cannot show the code in this client. Update all replicas and reload desk tabs before issuing invitations.
