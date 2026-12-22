# Operating a personal installation

This page describes the default single-owner installation. Running healthctl for a clinic adds staff accounts, a visit notice, record deletion and a retention period, covered in the [operator guide](operator-guide.md#clinic-mode); the backup, restore, key and upgrade procedures below apply to it unchanged.

These commands operate on a Docker Compose checkout. For a workspace created by the macOS launcher, use the launcher’s encrypted backup and restore controls. [macOS backup and recovery](desktop.md#backup-and-recovery)

## Access and secrets

The default display name is `healthctl`. The Compose project still uses `clinical-history` so existing installations open the same PostgreSQL volume after an upgrade. Owners can override the display name with `CLINICAL_DISPLAY_NAME`.

One owner account controls one installation. Choose a unique password and store it in a password manager. Passwords use bcrypt at cost 12. Session cookies are HTTP-only and same-site strict. A session ends after an hour without activity and after 12 hours at most, and downloads, sharing, deletion and destination changes ask for the password again if it was entered more than ten minutes ago. The database stores session token hashes. Authenticated writes require a session-bound CSRF value and the HTTP server checks request origin and hostname. Sessions, exports and UI responses use no-store cache controls. Failed sign-ins are counted per client and kept in the database: a remote client is locked out after ten failures, and a connection from the machine itself is slowed instead, so the owner can always sign in locally.

The app encrypts each clinical document with AES-256-GCM and a fresh, library-generated nonce, under a data key. The installation key in `.env` wraps the data key and a separate, random key for submission receipts. An installation created before this key hierarchy keeps its original key as its data key until the first rotation. Rotating the installation key also issues a fresh data key and re-encrypts every record, so neither the old key nor an older backup's wrapped data key reads the records afterwards. Associated data binds the owner and encounter IDs. A key verifier detects incorrect restore keys before the service starts. Metadata such as row IDs, timestamps, dataset size, owner username, password hash and nonclinical provider configuration remains visible to the database operator. Use an encrypted host volume and encrypted backups for this metadata, the private environment file, and downloaded reports. Access to the host, its Docker daemon, or both the data and its key gives access to the history. The key also encrypts uploaded originals using owner, encounter and document identifiers as associated data. Use the offline rotation command below to change keys while preserving the database and retry receipts.

ChatGPT OAuth credentials use AES-256-GCM with the owner and host ID as associated data. Offline key rotation re-encrypts the credential vault under the new data key. Owner recovery removes all subscription links.

Secrets reside on the server. A local `.env` is created with mode 0600 and excluded from the build and repository. The database container reads its password from a Compose secret file (Docker Compose 2.23 or later). To pass the installation key and database password to the read-only app and backup containers as files too, run `python3 scripts/secret_files.py` once and start with `docker compose -f compose.yaml -f compose.secrets.yaml up -d`; the values then never appear in the containers' configuration. A production operator may use the provider adapter's `*_API_KEY_FILE` variables with explicit Docker secret mounts in a private Compose override. The local document and speech readers run with a fixed, minimal environment, so no key, password or URL reaches them, and on Linux in their own network namespace when the system allows one. Docker's default security profile doesn't, so inside the standard container they share the app's network; the installation safety panel shows which applies. Supply one source for each key. Keep state, backups and secrets outside the source tree when distributing software. Backup storage keys should be managed separately from the database archive.

## Locale and TLS

The installation defaults to generic local-emergency wording. To supply verified local contact details, set `CLINICAL_EMERGENCY_CONTACT`. Set `CLINICAL_DISPLAY_NAME` for a personal display name. Recreate the app to apply environment changes. Standard setup supports English-speaking adults; the [operator guide](operator-guide.md#who-the-interview-covers) lists the two settings that widen this. The operator chooses locale information independently of their own travel location.

For an intentional HTTPS deployment, finish owner setup on loopback first. Keep the app bound to loopback, terminate TLS at a reverse proxy on the host, preserve the request Host header, and forward to the configured loopback port (default `127.0.0.1:8437`). Set `CLINICAL_PUBLIC_ORIGIN=https://your-actual-host` and `CLINICAL_SECURE_COOKIE=true`, then recreate the app and log in over HTTPS. Keep PostgreSQL on the private network. Configure the proxy to avoid logging bodies, query strings, cookies and authorization headers; disable its response caching. Proxies, system crash dumps, host snapshots and browser extensions are outside application control.

## Backup

From the project root, set `archive` to a new file on an encrypted backup drive you control. The example refuses to overwrite an existing file. A successful dump and archive listing are the first checks before a restore drill.

```sh
archive="/absolute/path/to/encrypted/backups/clinical-history-$(date +%Y%m%d-%H%M%S).dump"
(
  umask 077
  set -C
  docker compose exec -T db pg_dump -U clinicalhistory -d clinicalhistory -Fc --no-owner --no-acl --exclude-table-data=public.sessions --exclude-table-data=public.brief_access --exclude-table-data=public.consultation_briefs --exclude-table-data=public.chatgpt_vault > "$archive"
) && docker compose exec -T db pg_restore --list < "$archive" > /dev/null
```

Keep an independently protected recovery copy of `CLINICAL_DATA_KEY` and the installation configuration. Restore the matching source version first. The database archive contains encrypted clinical rows and other sensitive metadata. Session cookies from the original installation cannot be reused with a session-free restore. The documented manual and scheduled backups also exclude the ChatGPT host ID and account credentials. After restore, reconnect in Model settings and confirm any account change on each existing encounter. Full raw database or VM snapshots can contain live credentials.

## Restore into a fresh installation

Use a separate checkout directory and **a new Compose project name** to get an empty volume. Run `python3 scripts/init.py` in that checkout. In its private `.env`, replace `CLINICAL_DATA_KEY` with the key that matches the backup and set `CLINICAL_PORT=18438` (or another free port). Keep the newly generated database password. Set `archive` to the absolute path of the dump you verified. Keep the old installation and backups intact while verifying the restored copy.

```sh
docker compose -p clinical-history-restore up -d --wait db
docker compose -p clinical-history-restore exec -T db pg_restore -U clinicalhistory -d clinicalhistory --exit-on-error --single-transaction --no-owner --no-acl < "$archive"
docker compose -p clinical-history-restore up -d --build --wait
```

Open the restored installation on the port you chose, sign in with the backed-up owner credentials and open an encounter and its export. A wrong key causes startup to fail. No browser or cloud action can recover a lost key. Deleting an encounter removes its primary application records. Previous exports, provider-held copies, backups and PostgreSQL recovery history follow their respective retention policies.

## Scheduled backups

Scheduled backups run by default with `docker compose up`. `scripts/init.py` writes `CLINICAL_BACKUP_DIRECTORY` for a new installation, pointing to a `healthctl-backups` folder in your home directory, outside Docker and outside this checkout, so `docker compose down -v`, a Docker reset or deleting the checkout doesn't remove the backups too. Choose another folder with `python3 scripts/init.py --backup-directory /path/on/another/drive`. On Linux, init also sets `CLINICAL_BACKUP_USER` to your user so the worker can write there. An older `.env` without `CLINICAL_BACKUP_DIRECTORY` keeps using the `clinical_backups` Docker volume, and the journal says so.

```sh
docker compose logs --tail 10 backup
```

The worker writes a PostgreSQL custom-format snapshot immediately, verifies its archive listing and repeats every `CLINICAL_BACKUP_INTERVAL_HOURS` (default 24). It keeps snapshots for `CLINICAL_BACKUP_KEEP_DAYS` days (default 30), never fewer than the newest `CLINICAL_BACKUP_KEEP` (default seven), and limits cleanup to its own dated filenames. Session tokens, brief access grants and the ChatGPT subscription vault are excluded. Each run records its time and outcome, never any clinical content, so the journal can show when the last backup finished or that one failed. A failed run logs `backup: FAILED` and leaves earlier snapshots unchanged. To pause scheduled backups, run `docker compose stop backup`.

The snapshots don't contain the installation key. Save a recovery kit so a backup can be opened after this computer is lost:

```sh
python3 scripts/recovery_kit.py
```

The script writes a private file with the key and database password to your home folder (or `--output PATH`) and prints a short fingerprint. Move the file to a password manager or encrypted drive, then enter the fingerprint in the journal. The journal keeps asking until the fingerprint matches the key in use, asks again after a key rotation, and asks you to check the kit every six months.

`scripts/init.py` refuses to create a new key when this Compose project already has a data volume, because a new key cannot read the existing journal. Restore the `.env` from your recovery kit instead.

## Owner recovery and key rotation

These commands require local Docker administration and the installation configuration. Run from the project root. Use an encrypted backup made with the current key before maintenance.

```sh
python3 scripts/maintenance.py recover-owner
python3 scripts/maintenance.py rotate-key
```

Recovery prompts privately for a new password, stops the HTTP service, updates the bcrypt hash, invalidates sessions, external brief grants, subscription links and sign-in lockouts, and restarts. The desktop launchers run the same recovery for the active workspace from **Reset owner password…** (`desktop/manage.sh reset-password` on macOS). The sign-in page points owners to both under **Forgot your password?** It preserves the owner and clinical history. To look up the owner username from the local administrator account, run `docker compose exec -T db psql -U clinicalhistory -d clinicalhistory -Atc "SELECT username FROM owners WHERE id=1"`. Rotation verifies the current key, issues a fresh data key and re-encrypts encounters, diary entries, original uploads and the subscription credential vault in a single database transaction. It preserves idempotency receipts through a wrapped, independent receipt key. The script keeps a protected pre-rotation configuration in `.secrets/` for older backups and atomically replaces the active key. If interrupted, rerun the same rotate command. A staged key lets it resume after a database commit. Move pre-rotation configuration copies into controlled backup custody. The database and matching keys are both required for recovery. Use `--project NAME --env-file PATH` for a named local installation. The operating-system wrapper supports macOS and Linux.

## Upgrades and rollback

**Stop before any downgrade if earlier specialist permissions are possible.** Even with both options off, pre-fix programs can reopen a prior assessment as current. Use [isolated forward recovery](decisions/0017-rollback-scope.md). Apply this restriction to old desktop copies, manual recovery and retained containers.

On a Linux or macOS Docker operator host, use the reviewed local checkout for the intended version. Restrict access, stop new work and confirm that no clinician, import, job or other writer is active. Have an independent protected backup and matching installation key. Allow temporary space for two databases, the dump and a sealed copy. Use a protected temporary volume. The commands below use the standard single-instance project, PostgreSQL 16 and a model-free preview. For hospital deployments use the [site procedure](v1/site.md). If you use compose.secrets.yaml, add `--secret-files` to **both** Python commands.

```sh
docker build --target hospital-backup -t healthctl-archive:local .
python3 scripts/upgrade.py --model-free
```

The helper checks the local running image, records the database cluster identity, stops the app and backup worker and takes a consistent dump. It omits sessions, access markers, subscription tokens and ephemeral grants. A local, network-disabled worker seals the dump. The helper opens it again and checks the archive directory and full SQL stream before replacing the app. A failed snapshot restarts the original containers. Keep the new `pre-upgrade-<UTC>.dump` with its protected `.upgrade/last.json` record. This particular dump is encrypted even though its name ends in .dump. The scheduled standard worker still requires encrypted storage for ordinary .dump files. Keep `.upgrade/archive.key`, the installation key and their recovery copies under separate custody from the dumps. Never send or check in these files. The next successful upgrade replaces the local rollback reference. Preserve the earlier snapshot, record, keys and image for the agreed retention period first.

1. Check readiness, sign in, review the build and verify a known record and its original file. Keep access restricted until verification. For a failed upgrade after the snapshot, use the command below with the same project, keys and overlay. Do not run the upgrade again over an unfinished transition.
2. To revert, stop work and record pending changes and deletions since the snapshot. The helper checks the recorded archive digest, decrypts and verifies it and checks the cluster and retained image. It restores into a dedicated staging database using [pg_restore in a single transaction](https://www.postgresql.org/docs/16/app-pgrestore.html). The exact replacement image reads every encrypted encounter in a read-only transaction before the earlier software can run. It refuses stored specialist permissions, unreadable records and failed checks, leaving the original database in place and the workers stopped. Then the helper verifies the key with the retained binary, owner setup state and absence of old sessions. The two [database renames](https://www.postgresql.org/docs/16/sql-alterdatabase.html) run together using [psql transaction control](https://www.postgresql.org/docs/16/app-psql.html).
3. If the specialist check refuses, keep both the original and the staging database isolated. Preserve the maintenance record and the sealed file. Verify the replacement image identity before restarting the newer program against the unchanged database. For a missing or unverified image, recover into a fresh installation with reviewed software. Do not retag the previous program as current.
4. If interrupted, leave ingress closed and retry the same rollback command. Only an incomplete staging database for this operation can be discarded. A committed switch resumes startup. The retired database stays in the same volume with connections disabled under the name in the maintenance record. It holds newer writes and may contain sensitive data. Account for it in deletion, retention and eventual decommissioning. Never treat it as an independent backup.

```sh
python3 scripts/upgrade.py --model-free --rollback
```

Reconcile access, revocations, retention and recent writes before reopening. Check original documents and a new write. Restore review ends the owner session. Sign in again. The subscription vault is excluded and requires fresh sign-in. Software predating restore review, including beta 7, requires a separate operator review while isolated. Visit links and unfinished requests are invalidated in the legacy staging database. Earlier records without a pinned checker, build failures before the replacement was recorded, unsealed snapshots, lost state, changed cluster or either missing image require [isolated recovery](v1/site.md). Never substitute a newly generated key.

**Desktop apps.** Choose **Back up now** before installing a new version. In the current native preview, [check the exact backup](v1/desktop.md#check-a-backup-before-rollback) with the replacement before any downgrade. Older programs lack the check. Only for a verified unaffected workspace, reinstall the previous version and restore that backup with the same key. Otherwise retain the original directory and use the fixed program in isolation.

**PostgreSQL major versions.** The image pins PostgreSQL 16. A move to a newer major version is never automatic: take a snapshot with `scripts/upgrade.py` (or **Back up now**), start the new major version on an empty volume in a separate Compose project, restore the snapshot there with the same installation key, check a report and an original upload, and only then switch users over and retire the old volume. Keep the old volume until the new one has run through a full backup cycle.

Migrations run transactionally. Older encounters retain their recorded model, policy and history revision. For an application rollback, restore the **pre-upgrade** snapshot into a separate empty Compose project using the matching key, and start its retained pre-upgrade image there. Confirm its report and original records before switching user access. A database created by the new release is intended for the new service. A local evidence collection can be rolled back separately in the operator interface, and its historical citations remain inspectable.

## Regional settings and local readers

Set `CLINICAL_LOCALE` (such as `en-US` or `en-IN`), `CLINICAL_UNITS` (`as-reported`, `metric` or `us-customary`), `CLINICAL_EMERGENCY_CONTACT` and `CLINICAL_CARE_DESTINATION` in the installation environment, then recreate the app. Use reviewed local wording for the actual deployment. Printed laboratory units, dates and reference intervals retain their original text.

The runtime bundles Poppler and English Tesseract for reading reports and whisper.cpp for offline English dictation. It runs as uid 65532 with a read-only root, and uses a temporary, size-limited memory filesystem for document reading. The upload limit is 12 MiB, with up to 24 PDF pages, 320 extracted rows, 1,800 bytes per line and 24 megapixels for an individual photo. Split larger reports into excerpts. Password-protected, invalid or unsupported documents return a recoverable error. Images yielding no legible text can be transcribed against the retained original. Opening an original downloads a private copy. Clinical contents are omitted from ordinary operational logs.

## When an interview request stops

Open the saved encounter before trying again. Check which answer was recorded, the pending task and any warning. If the task is still in progress, let the status refresh. A second application starting does not take over a healthy request. A failed task can return to review with the original history. A provider might already have processed an interrupted request. Check its usage before explicitly retrying. Never retry just to acknowledge an emergency notice.

For operators, check database readiness, running tasks, queue age and the local log event model_job_recovery_unavailable. Keep free text and credentials out of diagnostics. An expired worker has no right to save later output. A current worker failure and the interrupted visit are committed together. An older closed job or a revoked visit can still need a recovery pass. If the database was unavailable, restore availability and reopen the history before considering another call. Do not edit the job table or remove the visit to clear a wait.
