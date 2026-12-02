# Operator guide

This guide is for the person who installs and runs healthctl. The [user guide](user-guide.md) covers using the app, and the [verification log](verification-log.md) records what the automated checks show.

## Install and secrets

Run `python3 scripts/init.py` once. It refuses to create a new installation key when data already exists. The database reads its password from a Compose secret file. To keep the installation key and password out of the app and backup containers' configuration as well, run `python3 scripts/secret_files.py` and start with `docker compose -f compose.yaml -f compose.secrets.yaml up -d`. Write the recovery kit with `python3 scripts/recovery_kit.py` and confirm its fingerprint in the app. [Operations reference](operations.md#access-and-secrets)

## Public addresses

Setting `CLINICAL_PUBLIC_ORIGIN` requires HTTPS and secure cookies. The owner account can then be created only with the one-time setup code printed in the server log (`event=setup_code`). Sign-in attempts are counted per client; behind a reverse proxy, set `CLINICAL_TRUSTED_PROXY` to the proxy's address so each client gets its own budget. A connection from the machine itself is never locked out; after ten failures its attempts are slowed and let through one at a time. A tunnel or proxy that reaches the app over loopback (an SSH forward, a sidecar sharing the app's network) shares that one slow queue, so set `CLINICAL_TRUSTED_PROXY` for it too.

## Who the interview covers

By default the interview covers adults whose concern is not related to pregnancy; anyone else can still save and export what they reported. Two settings widen this, and both are off unless set to `on`:

- `CLINICAL_SCOPE_CHILDREN=on` opens histories for patients under 18, using three child checklists.
- `CLINICAL_SCOPE_PREGNANCY=on` opens histories for concerns marked pregnancy-related, using one pregnancy checklist.

These checklists are development content. Do not switch either setting on for patients until a clinician has reviewed and signed off the content on [the review sheet](clinical-content.md). The setting in force is stored with each encounter, so changing it later does not change histories already started.

## Clinic mode

Clinic mode lets staff start a history for a patient's visit, the patient fill it in, and a clinician read it. It is off unless `CLINICAL_CLINIC_MODE=on`; with it off the app is the single-user app. [Decision record 0007](decisions/0007-clinic-mode.md) explains the design.

Before switching it on:

1. Run it only behind HTTPS with `CLINICAL_PUBLIC_ORIGIN` set, on a network the hospital controls. Patients open visit links from their own phones.
2. Choose the model provider in **Model settings**. Every visit uses the owner's default provider, and visits cannot be started until one is chosen. Patients' words are sent to it.
3. Set `CLINICAL_CLINIC_NAME` and `CLINICAL_CLINIC_CONTACT`. Both appear in the notice a patient agrees to before starting, and the contact is who a patient asks to see, correct or delete their record.
4. Decide how long to keep records and set `CLINICAL_PATIENT_RETENTION_DAYS`. Left empty, records are kept until the owner deletes them.
5. Get the legal and clinical sign-offs listed in [the gap analysis](history-gap-analysis.md#handoff-what-needs-the-hospital-or-a-person). The patient notice is development wording until the hospital's counsel has approved it.

Then, signed in as the owner, open **Clinic**:

- **Staff and clinician accounts.** Add a front desk account for each person who registers patients, and a clinician account for each person who reads histories. Removing an account ends its sessions at once.
- **Front desk.** Staff register a patient (name, optional record number, year of birth and ABHA number or address) and start a visit. The ABHA is kept as typed and is not checked with ABDM. The app shows a link once. Give it to the patient, or choose **Start on this device**, which signs the staff member out on that device before the patient uses it. A link lasts 12 hours and opens only that visit's history. **New link** cancels the old one.
- **Histories for the day.** Clinicians see each visit's status, urgent warnings and completeness count, and open a read-only history. Downloads ask for their password again after ten minutes. **Download ABDM record** gives the history as an ABDM outpatient consultation record with the patient's record number and ABHA; [what it contains and what is unverified](abdm.md).
- **Patient records.** The owner finds a record by name, record number or ABHA and deletes it. This removes the patient's details, every visit and every history taken for them, ends any open patient session, and asks for the owner's password if it was not entered recently. It cannot be undone except by restoring a backup made before it.
- **Access log.** Lists sign-ins, visits started, every history opened and every record deleted, with who did it.

Before a patient can start, they see the clinic's notice: who keeps their answers and for how long, who can read them, where they are sent to choose the next question, that any question can be skipped, and who to ask about their record. The visit stores which version of the notice they agreed to and when. If the notice changes (a new clinic name, contact, retention period or model provider), patients who have not started yet are shown the new one.

With a retention period set, the app deletes a patient's record, visits and histories that many days after their last visit. It checks at startup and every hour, and each deletion is written to the access log as `patient_expired` by `system`. Backups made earlier still hold the deleted records until those backups are themselves removed; set backup retention to match.

What each kind of sign-in can reach is enforced by the server: a front desk account cannot open a history, a clinician cannot change one, and a patient session reaches only its own visit. Patient records are encrypted at rest and are covered by backup, restore and key rotation like every other record.

## Backups, keys and upgrades

- Scheduled backups go to `CLINICAL_BACKUP_DIRECTORY`, are kept by age (`CLINICAL_BACKUP_KEEP_DAYS`, default 30) with a floor of the newest `CLINICAL_BACKUP_KEEP`, and every failure logs `backup: FAILED`. [Scheduled backups](operations.md#scheduled-backups)
- A forgotten owner password is reset on the host: `python3 scripts/maintenance.py recover-owner` for Docker, or **Reset owner password…** in the desktop launchers. There is no email reset. A reset ends every session, revokes brief links and removes ChatGPT links. [Owner recovery](operations.md#owner-recovery-and-key-rotation)
- Records are encrypted under a data key that the installation key wraps. `scripts/maintenance.py rotate-key` replaces the installation key, issues a fresh data key and re-encrypts every record in one transaction, so the old key and older backups' keys no longer read current data. [Key rotation](operations.md#owner-recovery-and-key-rotation)
- `python3 scripts/upgrade.py` snapshots before it changes anything, and `--rollback` restores the snapshot and the previous image. [Upgrades and rollback](operations.md#upgrades-and-rollback)

## Models

Connect a model in **Model settings**. **Test connection** sends a short synthetic interview through the real checks. For OpenAI or Anthropic reasoning models, turn on the reasoning setting so the app sends a reasoning effort by task and streams the answer. Model calls run as durable jobs (`CLINICAL_MODEL_WORKERS`, default 2); a newer submission cancels an older call. The encounter details show each encounter's calls, tokens, waiting time and, when known, cost. [Model providers](model-providers.md)

## Local readers

Document text recognition and dictation run locally with a minimal environment and time, CPU and memory limits. On Linux they also run without network where the system allows a separate network namespace; Docker's default profile doesn't, and the installation safety panel says which applies. Uploads and dictation are rate-limited per owner.

## Settings checked at startup

`CLINICAL_LOCALE` must be English, `CLINICAL_UNITS` one of `as-reported`, `metric` or `us-customary`, and `CLINICAL_EMERGENCY_CONTACT` and `CLINICAL_CARE_DESTINATION` one line of plain text; the contact must include the local emergency number. Every export records the settings in effect.

## Releases

See the [release notes](release.md), the [CI and release process](ci.md) and the [state machine](state-machine.md). Open work that needs a person is listed in [HARDENING.md](../HARDENING.md) under HANDOFF.
