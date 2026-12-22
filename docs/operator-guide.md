# Operator guide

For 1.0 engineering tests use the [decision and startup sheet](v1/decision.md). Check [migration and access changes](v1/delegation.md), [department review](v1/identity.md) and [protected recovery](v1/site.md) before any change. Keep real data out of this branch. The earlier release instructions below may download speech weights.

This guide is for the person who installs and runs healthctl. The [user guide](user-guide.md) covers using the app, and the [verification log](verification-log.md) records what the automated checks show.

## Install and secrets

Run `python3 scripts/init.py` once. It refuses to create a new installation key when data already exists. The database reads its password from a Compose secret file. To keep the installation key and password out of the app and backup containers' configuration as well, run `python3 scripts/secret_files.py` and start with `docker compose -f compose.yaml -f compose.secrets.yaml up -d`. Write the recovery kit with `python3 scripts/recovery_kit.py` and confirm its fingerprint in the app. [Operations reference](operations.md#access-and-secrets)

## Public addresses

Setting `CLINICAL_PUBLIC_ORIGIN` requires HTTPS and secure cookies. The owner account can then be created only with the one-time setup code in the mounted `HEALTHCTL_SETUP_CODE_FILE` (32–128 hex characters) or the private temporary file whose path is logged as `event=setup_file`. To read the latter privately use `docker compose exec -T app cat /tmp/healthctl-first-owner-SUFFIX` with the exact path logged by this process. A restart replaces the temporary code. Use one shared secret file for replicas. Sign-in attempts are counted per client; behind a reverse proxy, set `CLINICAL_TRUSTED_PROXY` to the proxy's address so each client gets its own budget. A connection from the machine itself is never locked out; after ten failures its attempts are slowed and let through one at a time. A tunnel or proxy that reaches the app over loopback (an SSH forward, a sidecar sharing the app's network) shares that one slow queue, so set `CLINICAL_TRUSTED_PROXY` for it too.

## Who the interview covers

Only a fictional adult with a concern unrelated to pregnancy can use the general interview. For a person under 18 or a pregnancy-related concern, save a history, keep warnings visible and use authorized history export. The development checklists for these populations remain unavailable to operators. Earlier topics and clinical documents are historical only.

Leave `CLINICAL_SCOPE_CHILDREN` and `CLINICAL_SCOPE_PREGNANCY` empty. Clear any earlier settings before an upgrade or rollback. Check **Installation checks** and search for **Specialist care**. Each pathway must say **blocked**. A message about an earlier setting means the operator requested a path that this build cannot open. Earlier versions also honor saved permissions even with both settings cleared. [Never downgrade an affected installation](decisions/0017-rollback-scope.md). Keep those installations isolated. See [the scope decision](decisions/0015-interview-scope.md) and [the clinical review sheet](clinical-content.md).

## Clinic mode

After [migration 034](v1/transfer.md), keep the backup tools with the matching release. Check that a restore retains both histories and the audit trail, with no pending consultation handoffs.

In clinic mode, staff start a visit. The person attending or their carer fills in a history. An assigned clinician can read it. It is off unless `CLINICAL_CLINIC_MODE=on`; with it off the app is the single-user app. [Decision record 0007](decisions/0007-clinic-mode.md) explains the design.

Before switching it on:

1. Run it only behind HTTPS with `CLINICAL_PUBLIC_ORIGIN` set, on a network the hospital controls. People open visit links from their own phones.
2. Choose the model provider in **Model settings**. Every visit uses the owner's default provider, and visits cannot be started until one is chosen. Users’ words are sent to it.
3. Set `CLINICAL_CLINIC_NAME` and `CLINICAL_CLINIC_CONTACT`. Both appear in the notice a person agrees to before starting, and the contact is who a person asks to see, correct or delete their record.
4. Decide how long to keep records and set `CLINICAL_PATIENT_RETENTION_DAYS`. Left empty, records are kept until the owner deletes them.
5. Get the legal and clinical sign-offs listed in [the gap analysis](history-gap-analysis.md#handoff-what-needs-the-hospital-or-a-person). The visit notice is development wording until the hospital's counsel has approved it.

Then, signed in as the owner, open **Clinic**:

- **Staff and clinician accounts.** Give each registrar a front desk account and each reviewing clinician a separate clinician account. Removing an account ends its sessions at once.
- **Front desk.** Staff register a person (name, optional record number, year of birth and ABHA number or address) and start a visit. The ABHA is kept as typed and is not checked with ABDM. The app returns a link once. [Check and show the QR](v1/follow-up.md#show-a-private-visit-link) to the right person, or choose **Start on this device**, which signs the staff member out on that device before the person uses it. A link lasts 12 hours and opens only that visit's history. **New link** cancels the old one.
- **Histories for the day.** Clinicians see each assigned visit's status, urgent warnings and completeness count, and open a read-only history. Downloads ask for their password again after ten minutes. **Download ABDM record** gives the history as an ABDM outpatient consultation record with the person's record number and ABHA; [what it contains and what is unverified](abdm.md).
- **Clinic records.** The owner finds a record by name, record number or ABHA and deletes it. This removes the person's details, every visit and every history taken for them, ends any open visit session, and asks for the owner's password if it was not entered recently. It cannot be undone except by restoring a backup made before it.
- **Access log.** Lists sign-ins, visits started, every history opened and every record deleted, with who did it.

Before a person can start, they see the clinic's notice: who keeps their answers and for how long, who can read them, where they are sent to choose the next question, that any question can be skipped, and who to ask about their record. The visit stores which version of the notice they agreed to and when. If the notice changes (a new clinic name, contact, retention period or model provider), people who have not started yet are shown the new one.

With a retention period set, the app deletes a person's record, visits and histories that many days after their last visit. It checks at startup and every hour, and each deletion is written to the access log as `patient_expired` by `system`. Backups made earlier still hold the deleted records until those backups are themselves removed; set backup retention to match.

What each kind of sign-in can reach is enforced by the server: a front desk account cannot open a history, a clinician cannot change one, and a visit session reaches only its own visit. Clinic records are encrypted at rest and are covered by backup, restore and key rotation like every other record.

## Backups, keys and upgrades

- Scheduled backups go to `CLINICAL_BACKUP_DIRECTORY`, are kept by age (`CLINICAL_BACKUP_KEEP_DAYS`, default 30) with a floor of the newest `CLINICAL_BACKUP_KEEP`, and every failure logs `backup: FAILED`. [Scheduled backups](operations.md#scheduled-backups)
- A forgotten owner password is reset on the host: `python3 scripts/maintenance.py recover-owner` for Docker, or **Reset owner password…** in the desktop launchers. There is no email reset. A reset ends every session, revokes brief links and removes ChatGPT links. [Owner recovery](operations.md#owner-recovery-and-key-rotation)
- Records are encrypted under a data key that the installation key wraps. `scripts/maintenance.py rotate-key` replaces the installation key, issues a fresh data key and re-encrypts every record in one transaction, so the old key and older backups' keys no longer read current data. [Key rotation](operations.md#owner-recovery-and-key-rotation)
- Follow [Upgrades and rollback](operations.md#upgrades-and-rollback) to stage the archive worker, escrow the separate key and test a sealed rollback. Preserve your secret-file overlay and keep access restricted through recovery review.

## Models

Review [installation-wide request limits](v1/request-limits.md) before adding a provider, after restoring and before any model test. Reconcile traffic since the snapshot while isolated.

Connect a model in **Model settings**. **Test connection** sends a short synthetic interview through the real checks. For OpenAI or Anthropic reasoning models, turn on the reasoning setting so the app sends a reasoning effort by task and streams the answer. Model calls run as durable jobs (`CLINICAL_MODEL_WORKERS`, default 2); a newer submission cancels an older call. The encounter details show each encounter's calls, tokens, waiting time and, when known, cost. [Model providers](model-providers.md)

## Local readers

Document text recognition and dictation run locally with a minimal environment and time, CPU and memory limits. On Linux they also run without network where the system allows a separate network namespace; Docker's default profile doesn't, and the installation safety panel says which applies. Uploads and dictation are rate-limited per owner.

## Settings checked at startup

`CLINICAL_LOCALE` must be English, `CLINICAL_UNITS` one of `as-reported`, `metric` or `us-customary`, and `CLINICAL_EMERGENCY_CONTACT` and `CLINICAL_CARE_DESTINATION` one line of plain text; the contact must include the local emergency number. Every export records the settings in effect.

## Releases

See the [release notes](release.md), the [CI and release process](ci.md) and the [state machine](state-machine.md). Open work that needs a person is listed in [HARDENING.md](../HARDENING.md) under HANDOFF.

### Local development dictionary

Only the fictional training dictionary is compiled. The [three source rehearsals](v1/medicine-import.md) use local fictional inputs and leave every imported pair quarantined. To validate a staged table locally, run `go run ./cmd/medpack metadata.json export.csv new-pack.json`. Use [the fictional manifest](../internal/medicines/fictional.json) without products for metadata. Supply UTF-8 CSV columns `id,brand,aliases,form,code,ingredients` in that order. Separate aliases and components with a pipe. Each ingredient has the form `demo lime:2:mg`. Supply verified names and explicit units. Check the source column mapping first. A malformed row stops the import. The output cannot activate a dictionary. Real mappings, local composition variants, license review and clinical verification remain open.

## Hospital profile and recovery

Use the [private site guide](v1/site.md) for sizing, private HTTPS, preflight, backup, isolated restore, deletion review, maintenance and retirement. For archives made before migration 024, run the prepare-restore command in that guide before starting the isolated copy.
