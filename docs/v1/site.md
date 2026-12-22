# Private installation and recovery · engineering preview

Use fictional data only. The examples use pre-staged images, local identity and a private PostgreSQL database. Keep any existing installation in its own project. Never reuse its key, database, site directory, ports or volumes. Inspect the image provenance and compare each digest with an independently supplied release inventory before use. No signed 1.0 release exists.

## Capacity and setup

For a local exercise with 50 visits daily, 30 days retained, 1 MiB per visit, 5 peak sessions and 7 snapshots, run the following in the repository root.

```sh
docker build --target core -t healthctl-1-qa:hospital-032 .
docker build --target hospital-backup -t healthctl-1-qa:hospital-backup .
export HEALTHCTL_BACKUP_IMAGE=healthctl-1-qa:hospital-backup
python3 scripts/site_tools.py size --visits 50 --days 30 --mib 1 --peak 5 --snapshots 7
export HEALTHCTL_SITE_DIR="$HOME/.healthctl-site-demo"
export HEALTHCTL_SITE_ORIGIN=https://localhost:19443 HEALTHCTL_SITE_PORT=19443
export HEALTHCTL_SITE_NAME='Fictional clinic' HEALTHCTL_SITE_CONTACT='Fictional reception'
export HEALTHCTL_IMAGE=healthctl-1-qa:hospital-032
python3 scripts/site_tools.py init
```

The sizing model reserves 8 GiB plus twice retained input for PostgreSQL and 1.25 times retained input per snapshot. It reserves 4 GiB plus 1 GiB per 20 concurrent sessions, with two CPUs minimum and one per 25 sessions. Round up. This is planning arithmetic. Measure indexes, logs, OCR queues, volume growth, concurrent exports, restore duration and model memory separately. Sizing inputs do not set retention.

Run init exactly once. It refuses an existing directory. To resume, leave all four generated files in place. Escrow the archive key separately from the data key and encrypted snapshots. Supply the trusted private CA, full site chain and matching unencrypted key as ca.pem, chain.pem and key.pem inside that directory. The site certificate must cover the exact DNS name. Keep the directory private (0700), allow read access to the individually mounted files for container UID 65532, and never store the site files in a build context. Protect host disks, snapshots, backups and key custody separately. Local clients must trust the site CA. Never turn off certificate checks to reach the page.

```sh
python3 scripts/site_tools.py check
healthctl_site() {
  docker compose --env-file /dev/null -p healthctl-site-demo -f deploy/hospital.compose.yaml "$@"
}
healthctl_site up --no-build --pull never -d --wait
healthctl_site ps
```

Open the configured origin. Privately enter the value in setup_code and choose a unique owner password. Never paste keys, codes or cookies into tickets. Sign in, run fictional practice, inspect **Readiness and operations**, confirm your recovery kit and test a backup. The app checks the CA, origin and key at startup. If the port is busy, change both the port and origin, then run check again. For a fully automatic disposable rehearsal run `python3 scripts/verify_site.py --image healthctl-1-qa:hospital-032`. This creates its own CA and random project and removes that project after its checks.

The entrance relays encrypted TCP on host loopback to the app only. It has no secrets and cannot join the database network. The relay has an ordinary Docker bridge for port publishing. Restrict outbound traffic at the host and verify firewall logs. App, database and snapshot worker use internal Docker networks. Database transport is confined to one host and uses no TLS in this profile. Never expose its port. The private app container needs no remote models, directory, fonts or license checks. The personal subscription option is disabled. For clinic devices use a separately approved TLS passthrough ingress, matching origin, network and client trust policy. This profile alone proves neither zero egress nor multi-host availability.

## Maintenance and recovery

1. Identify a second operator. Declare acceptable downtime and the maximum age of a recovered record before testing. Record the last successful backup time and any later changes, removals, corrections, membership and retention decisions in a separate restricted ledger. The app cannot recover decisions made after a lost snapshot.
2. Run `healthctl_site exec -T backup sh /opt/backup.sh once`. Verify last success and take a protected off-host copy. The worker keeps a minimum of seven snapshots and expires older copies after 30 days. This profile encrypts the entire dump with a separate archive key. The worker decrypts it into a full PostgreSQL read check before publishing. The archive excludes active sessions and subscription credentials. Keep the data key independently. A full target records a failed attempt and leaves the previous successful time in place. Free space on the backup target or move to a replacement before retrying. Never remove the last known good archive. Verify the audit checkpoint against a separately held copy.
3. For maintenance, take ingress offline, stop new work, wait for active work to finish, run a final backup and stop entrance, backup and every app replica. Keep database and volumes. Stage the replacement software and retain the old image and pre-change snapshot. Run schema and key checks on an isolated copy first. Migrations are transactional. An interrupted or conflicting migration must fail closed. Diagnose the cause, restore a separate copy if necessary, then retry. Never delete an applied migration or edit the ledger to force startup.
4. For recovery use a new project, new empty volume, matching data key and protected site files. Start only db. Use a trusted, verified local archive. In the new project run the following with the project function pointing at that new name. Keep ingress restricted to the operator and outbound access denied.

```sh
export RECOVERY_PROJECT=healthctl-site-demo-recovery
healthctl_site() {
  docker compose --env-file /dev/null -p "$RECOVERY_PROJECT" -f deploy/hospital.compose.yaml "$@"
}
healthctl_site up --no-build --pull never -d --wait db
python3 scripts/site_restore.py --project "$RECOVERY_PROJECT" --snapshot "$SNAPSHOT"
healthctl_site up --no-build --pull never -d --wait entrance
```

5. Scheduled dumps from migration 024 omit the access marker. The helper requires a trusted sealed hospital snapshot, an empty writable database, an isolated project name ending in -recovery and a protected temporary volume large enough for the unsealed dump. It authenticates before database import. Older plain pg_dump files and desktop archives require their corresponding separate procedures. Never use an older binary to open a migrated database. [Stop if any record could contain earlier specialist permissions](../decisions/0017-rollback-scope.md). For unaffected legacy rollback restore the matching snapshot under the previous image, isolate it manually, invalidate all access, reconcile and check the legacy procedure before any reconnect. Legacy binaries cannot enforce the new marker.
6. First start clears sessions, subscription vault, authorization attempts, visit and brief links, pending jobs and backup status. Only the local owner can sign in during review. Check the audit checkpoint, reapply deletions across all profiles, diary and clinic records, verify account assignments and remove obsolete staff. Verify retention, consent and the provider configuration. Reset test workspaces before reuse. Recheck the copy and compare expected records with the ledger. The owner attests to all three checks from the journal. This signs out all sessions. Restart every replica after review. Issue new links and reconnect services only with separate authority. Confirm a new backup and document actual downtime and loss.
7. Follow the [final archive and exit procedure](#retire-a-single-host-project). For retirement, withdraw ingress, stop sending jobs, revoke connections and user access, validate required exports and transfer encrypted archives to the named successor. Stop the project with `healthctl_site down`. This retains volumes. Obtain disposition approval before removing volumes, off-host copies, certificates and keys. Track downloaded files and third-party retention separately.

For signed software and reference collections, follow the [online and offline staging procedure](updates.md).

## Kubernetes reference

```sh
python3 scripts/site_kubernetes.py --image "$VERIFIED_REPOSITORY_DIGEST" --origin https://clinic.example.invalid --clinic 'Fictional clinic' --contact 'Fictional reception' > site.json
```

Render locally and review before any authorized cluster use. The image must include the registry, repository and sha256 digest. The default requires preloading every node. Use --mirror only for an authorized private mirror. Render with --maintenance to deny ingress and scale to zero. For a restore exercise select --reconcile on the isolated copy. Keep normal ingress and all writers fenced during either transition. Never use shared or untrusted namespaces. Restrict changes to Secrets, policies and role labels. The site provides the following prerequisites.

- A private namespace with enforced NetworkPolicy, two or more schedulable nodes, local DNS matching the selector and a TLS passthrough pod labelled healthctl-role=ingress. Check the actual DNS path and service address translation with the site CNI. Limit DNS forwarding outside the enclave. The application Service is private.
- A site-managed PostgreSQL 16 primary Service named healthctl-db with TLS verifying that name, labelled healthctl-role=database on destination pods, database and user clinicalhistory, encrypted persistent storage, replication, failover fencing, backup and isolated restore. Permit database traffic only from the app and approved operators. The renderer provisions the application tier only.
- An encrypted Secret named healthctl-site with separate keys database_password, clinical_data_key, db_ca, site_ca, site_chain, site_key and setup_code. Mount no service account token. Rotate secrets in maintenance. The init container runs the locked migration and key check. Avoid mixed application versions during schema changes. For isolated reconciliation use one replica and permit only operator access.
- Use two identical app replicas, readiness checks and one disruption at a time. The template requires [pod anti-affinity](https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#inter-pod-affinity-and-anti-affinity) across distinct `kubernetes.io/hostname` values for every application revision and access phase. Confirm that every candidate node has a unique, accurate hostname label. If the second pod is pending, check the node count, filters, capacity and existing application pods. Keep the site closed until the required replicas are ready on different hosts. A separate hostname alone cannot prove separate power, network or storage. Keep ingress affinity where stateful provider redirects require it. Exercise failure during a pending job and confirm no automatic re-transmission. Monitor queue age, database utilization, backup freshness and certificate expiry. Rehearse loss of the database primary separately before relying on availability.

No live Kubernetes, external identity provider, signed delivery, automated database failover or real-site acceptance is claimed. Record cluster version, storage, policy enforcement, measured objectives, all exceptions and the responsible operators in site evidence.

### Maintenance and recovery manifests

Render all phases locally. Set the two digest variables from reviewed records for the same release. A local image ID or unverified tag does not establish that identity. A site with its own backup service may omit the worker flag in **every** phase.

```sh
set -eu
work=$(mktemp -d)
site_manifests() {
  python3 scripts/site_kubernetes.py --image "$VERIFIED_REPOSITORY_DIGEST" \
    --backup-image "$VERIFIED_BACKUP_DIGEST" --origin https://clinic.example.invalid \
    --clinic 'Fictional clinic' --contact 'Fictional reception' "$@"
}
site_manifests --write-phases "$work/phases" > "$work/created.sha256"
site_manifests --check-phases "$work/phases" > "$work/checked.sha256"
cmp "$work/created.sha256" "$work/checked.sha256"
```

Use an explicit registry hostname such as `registry.example.invalid` or a host with its port, followed by the full repository path and digest. The app and worker must have different digests, even under different names. Confirm authorization of each registry separately. A valid hostname alone cannot establish that it is a private mirror.

The creation step refuses to overwrite a directory. Keep only the three generated JSON files in it. Recheck the files using the approved settings from a separate record before each transition. Review the hashes outside that directory. A missing file, an extra file, a link, a changed setting or a byte difference blocks verification. After any failure keep access closed and regenerate all three files in a fresh directory. Compare local changes explicitly. The check covers these reference templates only and confers no cluster approval. **Never apply the entire folder.** Use only the one reviewed phase needed at that step.

| Phase | Replicas | Source pods in the dedicated namespace | Optional scheduled work |
|---|---|---|---|
| Normal | 2 | healthctl-role=ingress | Daily |
| Maintenance | 0 | None | Suspended |
| Reconcile | 1 | healthctl-role=recovery-operator | Suspended |

1. Review the Service selector, network controls, node inventory and secret projections in every file. The application service selects a different phase label for each state. The migration container sees only the database password, database CA and installation data key. Remove unrelated policy grants. [Kubernetes network policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/) combine the access permitted by matching policies. Protect the operator label and test effective enforcement.
2. Fence front doors, drain outstanding requests, suspend new jobs, verify earlier jobs have ended, take a final backup and **verify zero application pods** before changing software or database. Confirm the previous Service endpoints are gone. The renderer uses [Recreate](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#recreate-deployment) for release transitions. Plan a maintenance window. A list of manifests cannot enforce application order or replace the fence.
3. Restore to a separate isolated namespace and empty storage with the correct archived keys. Follow the same [restore and deletion review](#maintenance-and-recovery) requirements. Confirm the missing access marker or prepare the restore with the application stopped for an older snapshot. Start only the reconciliation replica. Verify the review gate with the owner through the private operator proxy. If it fails to appear, stop and investigate. Reapply later deletions, check versions, counts, revoked access and audit continuity before considering normal service.
4. Return through maintenance. Verify the rehearsal replica has ended. Only after independent approval may normal service start. Verify both replicas, readiness, database role, task queue and backup freshness before restoring external access. On failure keep access closed, preserve later writes and restore the previous software with its own snapshot.

### Optional cluster backup

The backup image must use the verified hospital-backup entrypoint with the postgres account (UID and GID 70 in the tested image). Stage it on eligible nodes. Provide a dedicated, access-controlled encrypted PVC named healthctl-backups that supports hard links and is writable by the worker. Supply a separate healthctl-backup Secret with backup_key and keep a protected offline copy. No installation data key, setup code or web key is mounted into the worker. Its database credentials and CA come from healthctl-site. Review whether these database privileges meet site policy and keep the database service private.

The [CronJob](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/) uses the once command at 02:00 UTC. It forbids overlapping runs of that schedule, allows a ten-minute start window and terminates a job after two hours. The test worker verifies each sealed dump before publication. Retain at least seven copies and preserve copies within the 30-day age window. Monitor failed and missed schedules independently. Reassess these defaults against site recovery goals. Suspending the controller leaves earlier jobs running. Removing the flag from a later render does not remove an existing CronJob. Explicitly inspect and suspend the prior schedule before transition. Confirm a copy reaches a separate failure domain, reconcile recovery records after every restore, and rotate keys through an authorized plan.

No manifests were submitted to a cluster. Local tests exercise renderer output, the staged worker identity and the separate Compose archive exercise. A site must verify scheduling, label controls, database TLS, filesystem permissions, retention and isolated restore before relying on this profile.

## Model routing

Check [daily task limits](request-limits.md) on the shared database. Check all replicas against the same routing file and restrict any other tools separately.

The hospital Compose and rendered Kubernetes application default to `HEALTHCTL_ROUTING_MODE=blocked`. Fictional practice, saved histories and authorized exports stay available. A malformed or missing restricted policy, changed bytes, expired authorization or a mismatched region has the same effect. Managed installations disable personal plan access and external transcription. Local OCR has its own installation requirements. External identity and portal connectors need their own network policy. On a personal host with none of the four routing variables set, existing provider settings and endpoint checks still apply.

To rehearse a restriction, prepare a separate private directory `$HEALTHCTL_SITE_DIR/routing`. Place the following fictional document at `policy.json`. Do not store credentials there. Have an independent operator review exact bytes, region, endpoint, returned model, expiry, data flows and tasks. The example endpoint cannot resolve. The operator must check the actual service location and TLS chain separately. A region declaration and a matching digest cannot prove residency or clinical suitability.

```json
{
  "format": "healthctl/routing-1",
  "region": "test-region",
  "expires": "2027-01-15T00:00:00Z",
  "grants": [
    {
      "configuration": {
        "kind": "compatible",
        "endpoint": "https://fictional.invalid/v1",
        "model": "fictional-model",
        "structured": "native"
      },
      "returnedModel": "fictional-model",
      "tasks": ["probe", "interview"]
    }
  ]
}
```

Use `shasum -a 256 "$HEALTHCTL_SITE_DIR/routing/policy.json"` and compare the result with an independently maintained inventory. On a fresh test site with the preceding site environment already configured, export `HEALTHCTL_ROUTING_SHA256` from the reviewed inventory. Inspect the merged configuration before installation.

```sh
export HEALTHCTL_ROUTING_REGION=test-region
export HEALTHCTL_ROUTING_ENDPOINT=https://fictional.invalid/v1
docker compose --env-file /dev/null -p healthctl-routing-test -f deploy/hospital.compose.yaml -f deploy/hospital.routing.yaml config --quiet
```

The overlay mounts a read-only directory. It adds no public egress or inference service. For a real site exercise use separately approved internal DNS, TLS, authentication, firewall restrictions and synthetic test records. Check the readiness view and compare the saved selection with the grant. The connection test includes a synthetic interview, so both probe and interview are required. Add assessment only after a separate review. An authorized operator can remove the file to suspend further dispatch, including repairs. An in-flight request may already have left. Reject its result on a policy mismatch. Rotate the pinned digest on every replica before reopening. Keep the old grant withdrawn and recheck consent separately if a destination changes. Test expiry, rollback and loss of access on the target topology.

Run `go test -race -run TestSiteDispatchPolicy ./internal/provider` and `python3 scripts/test_postgres.py 'Test(Operations|RouteRevocation)Postgres'`. These exercise local fixtures, task denial, returned model mismatch, required region, revocation during retry and continued history export. They cannot establish service behavior or operator custody.

## Backup upgrades and rotation

Keep a private, dedicated destination for scheduled archives. Reserve the names `clinical-YYYYMMDDTHHMMSSZ.dump` and `clinical-YYYYMMDDTHHMMSSZ.dump.sealed` for this worker only. It reads the full archive through PostgreSQL before publication, keeps existing destinations intact and rotates only regular files with valid UTC names of the same format. A future name, link, directory or impossible calendar date cannot consume a retention slot. This check cannot establish restorability on a new installation. Test an actual restore after each change.

Under **Readiness and operations**, inspect the time of the last success and the latest failure separately. If the database shows a future attempt or a success after its recorded attempt, verify time and create a new copy. A missing, failed or overdue result needs action. Check storage space, hard-link support and worker logs. Recheck after the next backup. The built-in 72-hour reminder cannot enforce your site's recovery objectives.

For a local software check, build and run the isolated worker with the pinned database image available. It uses temporary memory, no host mounts and no network. Both archive formats must independently restore all 250 fictional rows.

```sh
docker build --target hospital-backup -t healthctl-1-qa:hospital-backup .
sh scripts/verify_backup_worker.sh healthctl-1-qa:hospital-backup
```

The backup volume must allow hard links within the destination directory. A filesystem without that operation fails publication and preserves earlier archives. Confirm the scheduled status and a verified copy on the actual target after any storage change.

The hospital worker requires the tagged backup image and backup_key in the private site directory. For a first upgrade from the earlier site preview, stop the old worker, retain all existing dumps and run `python3 scripts/site_tools.py add-backup-key` once. It refuses to replace a key. Preflight checks separate keys. Recreate the worker with the new image, run a backup and check an isolated restore before changing old retention rules. Earlier plain dumps remain subject to their own secure disposal procedure. The ordinary personal Compose profile still requires encrypted storage for the dump volume.

To copy a completed sealed archive to a new, private, empty location, first inspect `healthctl_site exec -T backup ls -1 /var/lib/postgresql/data`. Set ARCHIVE to one exact completed filename. Never take temporary files. Use a protected destination on a different failure domain. For example, with OFFSITE set to a new directory on that volume, in Bash run

```bash
(
  set -eC
  umask 077
  [[ "$ARCHIVE" =~ ^clinical-[0-9]{8}T[0-9]{6}Z[.]dump[.]sealed$ ]]
  healthctl_site exec -T backup cat "/var/lib/postgresql/data/$ARCHIVE" > "$OFFSITE/$ARCHIVE"
  shasum -a 256 "$OFFSITE/$ARCHIVE"
)
export SNAPSHOT="$OFFSITE/$ARCHIVE"
```

Verify the hash independently. Test a separate restore and inspect the audit checkpoint before trusting the copy. For rotation stop backup, retain the old key under separate custody with its date range, and provision a fresh private directory with the same approved application, database and TLS material. Generate a separate backup_key there, run preflight, start the replacement worker, and verify a new archive and an isolated restore. Do not discard the previous keys while required snapshots depend on them. A lost archive key cannot be recovered from an owner password.

## Database failover exercise

This is a single-host rehearsal with synthetic data. It uses the [PostgreSQL 16 streaming replication procedure](https://www.postgresql.org/docs/16/warm-standby.html) and [pg_basebackup](https://www.postgresql.org/docs/16/app-pgbasebackup.html). It does not provide cross-host durability. Protect both volumes as full copies including authentication data. For multi-host use require site-managed TLS, replication access restrictions, WAL retention, monitoring and an approved recovery objective.

```sh
python3 scripts/verify_site.py --image healthctl-1-qa:hospital-032 --failover
```

The private test provisions a dedicated replication login and temporary secret. The standby overlay uses a separate volume, starts only after a complete base copy and refuses a partial directory. Check that the standby reports recovery and the sender reports streaming. The test writes through HTTPS, quiesces the app, waits for the acknowledged WAL location and fences the original primary by disabling restart, stopping it and checking that it is offline. The [promotion overlay](../../deploy/hospital-promoted.compose.yaml) points both clients at the promoted standby and leaves the old primary in a disabled profile. Use Docker Compose with support for the !override tag. Check that the old writer remains offline, verify the session, records, audit checkpoint, previous deletion and a new write. The drill removes its own test project after each run.

If replication is behind or either writer's status is unknown, keep clients stopped. Do not promote until the prior primary is fenced. Never start the old configuration against the promoted installation. Rebuild a new standby from the trusted new primary before relying on redundancy again. See [PostgreSQL failover guidance](https://www.postgresql.org/docs/16/warm-standby-failover.html). The test measures a controlled handover after catch-up. Unplanned loss can lose recent commits and requires separate recovery and reconciliation exercises.

## Storage pressure and database outage

Use only the generated synthetic site. Rebuild the application and backup image before the drill. The two numeric arguments below are example objectives in seconds. Substitute the deployment owner's recovery-time and recovery-point limits, in that order. Omit both for an ungraded measurement. A missed target fails the command after cleanup.

```sh
docker build --target core -t healthctl-1-qa:hospital-pressure .
docker build --target hospital-backup -t healthctl-1-qa:hospital-backup .
python3 scripts/verify_site.py --image healthctl-1-qa:hospital-pressure --failover --storage-pressure --objectives 120 60
python3 scripts/verify_site.py --image healthctl-1-qa:hospital-pressure --failover --storage-pressure --primary-crash --objectives 120 60
```

A synthetic empty registration table temporarily uses a 1 MiB memory-backed tablespace. A full write must fail with a redacted 503 response and no new row. The test frees the space, moves the empty table back, removes the test tablespace and registers once. This is separate from the full backup target. Neither test fills a host volume or the database log. A real [PostgreSQL disk-full error](https://www.postgresql.org/docs/16/errcodes-appendix.html) produces a storage_full event. Check free blocks, inodes, logs and volume restrictions. Pause new writes, preserve existing data and snapshots, expand storage through the site process and verify a read and write before reopening. Never remove database files or WAL by hand. A user must reload and check whether the change was saved before retrying.

For a sealed restore, the recovery clock runs from declaring the source lost through authentication, isolated import, owner reconciliation, new login and verification. Exposure uses the age of the final dump at the start of the incident, conservatively timed from before dumping. The snapshot deliberately predates one registration and one deletion. Count the missing registration and independently replay the deletion. Do not infer zero data loss from a successful restore.

The abrupt option starts a temporary standby, waits for [synchronous replay](https://www.postgresql.org/docs/16/warm-standby.html) with remote_apply, writes a new registration and verifies its checkpoint. The script matches both project and database labels, disables automatic restart, terminates only this generated primary and checks readiness and liveness separately. It fences the old primary before promotion. The controlled variant stops the app and confirms replay before shutting down the writer. Both time the interruption through a verified subsequent write, check the old session, verify the audit checkpoint and confirm the deleted registration stayed absent. A zero exposure value applies to the acknowledged fixture state verified on that standby. It cannot predict loss after a network partition, unsynchronized writes or physical host failure. Synchronous replication can stall writes if the standby goes away. Require a separate site procedure for that scenario.

## Database isolation and WAL recovery

These exercises are for a disposable Docker environment with fictional data. They never attach to a configured hospital project. Pre-stage the database and backup worker as above and build the test images from the same source. Use synthetic exercise targets that match your test plan. The examples use 120 seconds for recovery and 60 seconds for the maximum interval exposed to loss.

```sh
docker build --target core -t healthctl-1-qa:hospital-recovery .
docker build --target hospital-backup -t healthctl-1-qa:hospital-backup .
docker build -f tests/fixture.Dockerfile -t healthctl-1-qa:fixture-recovery .
python3 scripts/verify_site.py --image healthctl-1-qa:hospital-recovery --database-partition --storage-pressure --failover --primary-crash --objectives 120 60
python3 scripts/verify_wal.py --image healthctl-1-qa:hospital-recovery --fixture healthctl-1-qa:fixture-recovery --objectives 120 60
```

The partition test verifies the project, internal network and application identity before detaching the app from the private database network. HTTPS stays up. Check that the app goes unready, rejects registration with a redacted 503, and uses the original session again after reconnection. Reload and inspect saved work before repeating a submission. Check for `event=session_store_unavailable` and review database availability, network and latency before asking users to sign in again. The session lookup has a four-second deadline. The timed reconnection measurement ends at the first successful authenticated read. The test separately verifies that the retry creates exactly one registration.

The Kubernetes reference uses `/app livecheck` to test the local listener and `/app healthcheck` for startup and readiness, which require a database response. Both use the site's HTTPS trust settings. Stage the matching binary before applying the probes. A broken database path should remove the pod from service without prompting a cycle of application restarts. Verify in the selected cluster with its actual network policy and ingress.

The separate WAL drill uses an isolated PostgreSQL 16 database and a 96 MiB memory-backed [write-ahead log directory](https://www.postgresql.org/docs/16/app-initdb.html). It verifies the mount before reserving free space and [switching log segments](https://www.postgresql.org/docs/16/functions-admin.html). The test requires a [disk-full panic and database shutdown](https://www.postgresql.org/docs/16/disk-full.html). It releases only its own test reservation, starts the same test database, signs in again and checks that the acknowledged diary entry remains readable and a new entry appears once. This measures recovery through the new confirmed write. No external interface, host directory, persistent volume or production configuration is involved.

Never reproduce the fault on an installation. Monitor database and WAL free space separately. If a database stops, suspend writes, secure the most recent backups, confirm the cause with the database operator, restore capacity and follow the site's recovery plan. Preserve the WAL and the original storage. Check integrity, replication state, audit checkpoints and the last acknowledged writes before reopening. These exercises give no cross-host guarantees.

## Retire a single-host project

Use the base hospital Compose profile with a trusted local Docker engine and Python 3.11 or newer on a private POSIX account. Rehearse in an isolated fictional project. Keep the existing operator configuration, approved image digests, audit checkpoint and the separate locations of the archive key and clinical data key. This procedure does not transfer legal custody. Assign an owner and successor. Confirm retention, access removal, external credentials and the disposition of earlier copies and exports separately.

1. Keep users out and coordinate a maintenance window. Confirm the project, host and volumes with a second operator. Fence writers including direct database access and scheduled jobs. Wait for running or queued model jobs to finish or explicitly resolve them in the application. Confirm the last registration, deletions and prior backup. Stop the application services only after all writes have completed. Retain the database. Do not use a promoted standby, Kubernetes, an external database or a different Compose overlay with this example.
2. In the same shell as the original site settings use the original project name in both the function and the export command. Use a new directory on protected storage. Inspect the full database container ID against the operator inventory before export. These commands use the fictional example.

```sh
SOURCE_PROJECT=healthctl-site-demo
healthctl_source() {
  docker compose --env-file /dev/null -p "$SOURCE_PROJECT" -f deploy/hospital.compose.yaml "$@"
}
healthctl_source ps
SOURCE_DB=$(healthctl_source ps -q db)
printf '%s\n' "$SOURCE_DB"
healthctl_source stop entrance
healthctl_source stop backup app
EXIT_DIR="$HOME/healthctl-fictional-exit"
mkdir -m 700 "$EXIT_DIR"
python3 scripts/site_exit.py --project "$SOURCE_PROJECT" --database-id "$SOURCE_DB" --out "$EXIT_DIR/final.sealed"
```

3. Keep the SHA-256 receipt separately. A completed export checked the encrypted file and PostgreSQL archive structure. The result still shows isolated restore pending. The exporter checks the database ID, services, restore state, queued work, database clients and audit head before and after. These checks cannot rule out an external writer that bypasses the application. The export uses the same exclusions as the backup worker. No plaintext backup is written by this command. The source stays in place. If a check fails, keep ingress closed, check all writers and the last audit checkpoint, confirm space and keys, reconcile later changes and retry using a new file. A leftover partial file is never evidence of success.
4. Require the successor to check the receipt and follow [isolated recovery](#maintenance-and-recovery) using the new archive as `SNAPSHOT`. Keep data and keys under separate control. Check the last committed work and earlier deletions, accounts, grants, retained files and audit checkpoint. After reconciliation, sign in afresh. Record anything unavailable and keep the original until independently resolved. Never connect both copies to the same clients.
5. After successful recovery and approval to retire the original, run `healthctl_source down` in the original environment. Confirm both database and snapshot volumes still exist. Record where all copies remain and who controls access, key custody and retention. Keep deletion and media disposal separate from this procedure.

Rehearse the export with `python3 scripts/verify_site.py --image "$HEALTHCTL_IMAGE" --retirement` using only an isolated healthctl-1-qa hospital image and the pre-staged backup helper. That test creates and cleans up its own disposable projects. It checks an ordinary earlier snapshot and an additional final copy. It cannot verify an independent operator or storage loss on another machine.

## Worker recovery drill

[J42](runs.md) adds coverage of worker saturation, cross-server pickup and the [unknown outcome indicator](request-limits.md#read-a-local-operations-report). Use a build with the worker counters, such as 7927407. Earlier application images require their matching earlier script and fixture.

Use a local staged synthetic image and Python protocol fixture only. The [driver](../../tests/replica_drill.py) creates an ephemeral owner and sends fictional requests via loopback. It creates no host port or persistent database. The [controller](../../scripts/verify_replicas.py) stops and restarts only its new application processes. Do not substitute a running service, a provider address or any real data.

```sh
docker build -f tests/fixture.Dockerfile -t healthctl-1-qa:fixture-jobs .
python3 scripts/verify_replicas.py --image healthctl-1-qa:hospital-7927407e94ad-arm64 --fixture healthctl-1-qa:fixture-jobs
```

Build the fixture before disconnecting. Use the corresponding [staged preview](updates.md) for other revisions. The script refuses a mismatched preview identity. With one worker on the first process, submit two visits. The second process must handle the queued visit while the first worker renews its claim. Replaying the original request from the second process must return the same receipt. Confirm both visits complete once. For a separate request, the drill stops the spare, waits for the active worker to start, ends that worker abruptly and restarts the spare.

A healthy service may still show the interrupted request as pending while the 45-second claim is in force. After expiry inspect the saved history and cost warning. Do not assume that a lost response means the provider did no work. Confirm the saved answer, check usage and only retry deliberately. Reusing the same retry receipt must produce a single replacement result. Inspect failures before repeating. See [J36–37](runs.md). Single-host process loss does not establish host-loss recovery or provider-side billing.

## Exercise rendered workloads

Before any cluster test, exercise the commands and configuration from the rendered templates locally. Use the verified, staged native Linux application and a matching test backup worker. W44 used [16fa4a1 on ARM64](inventory-16fa4a1.json) with the local backup image from R144. W43 used 83d84c8 and worker 276. It needs the pinned PostgreSQL test image locally and the previously approved build tools. It creates private temporary certificates and credentials, an internal Docker network and disposable storage. It never reads a Kubernetes context, publishes a port, pulls an image or accepts production secrets.

```sh
(
set -eu
app=healthctl-1-qa:hospital-16fa4a1e4e19-arm64
worker=healthctl-1-qa:hospital-backup-292
test "$(docker image inspect --format '{{.Id}}' "$app")" = sha256:cff6f73ca509b352791ac796e3a8eea44f6819cf545457b0837e02e5d84e737a
test "$(docker image inspect --format '{{.Id}}' "$worker")" = sha256:a1f47ef89084c612de48b013d9999c5da0cadffea9e1aa43d4458364a8685f08
HEALTHCTL_MODEL_FREE=1 PYTHONPATH=scripts python3 tests/site_workloads.py --image "$app" --backup-image "$worker"
)
```

The two placeholder registry names in this test map to locally inspected images. Never use them as deployment references. The command writes and verifies all three phases, reads the generated files, starts concurrent migration checks and two application containers with the rendered environment, distinct secret projections, restricted users and read-only roots. It checks HTTPS probes and database TLS, detaches one replica from the disposable database, requires its readiness to fail while liveness continues, checks the peer and reconnects the first replica. It then runs the scheduled command once and verifies the success record. Temporary file mounts and in-memory archives stand in for Secret projections and a persistent volume. The test cannot establish cluster scheduling, enforcement of network policies, resource limits, volume permissions, ingress, time-based scheduling or multi-host recovery.
