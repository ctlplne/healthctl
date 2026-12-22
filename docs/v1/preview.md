# Linux preview build sheet

The engineering artifact is an application image, its SPDX inventory and selected notices. It includes English printed-text extraction. There is no speech or generative runtime in the image. Packaging does not collect credentials, data volumes, models, the database image, the backup service or browser fixtures. Stage those separate software dependencies in advance where applicable. No clinical content license or distribution approval is implied. Preserve the original full release pipeline for qualification.

## Build on a connected staging host

Use Git, Python 3.11+ and a Docker builder for the target platform. Run once per architecture. A cross build may need an already configured emulator. Each destination must be new. Rebuild only from a reviewed local commit. The builder uses its Git archive and ignores uncommitted edits. Network access for the build is distinct from inference, disconnected setup and running the packaged application.

```sh
revision=$(git rev-parse HEAD)
mkdir -p "build/v1/artifacts/$revision"
python3 scripts/preview_bundle.py "build/v1/artifacts/$revision/arm64" --build arm64
python3 scripts/preview_bundle.py "build/v1/artifacts/$revision/amd64" --build amd64
```

Retain the printed manifest hashes in an independently protected inventory. Each binds the full revision, target, image ID, notices, component list and archive. A matching checksum alone gives no proof of the publisher's identity. Use only locally produced, trusted archives for these exercises. Require the [signed update procedure](desktop.md) and the applicable distribution decision for transfers.

## Verify and load an authorized archive

On the target machine use the matching checkout and archive. Set TRUSTED_MANIFEST_SHA256 to the recorded 64-character digest from the build host, independently of the files being checked. Set arch to amd64 for x86-64 Linux. Use a dedicated local Docker environment. Loading an archive installs the named tag. Keep any earlier version under its own name.

```sh
arch=arm64
revision=$(git rev-parse HEAD)
folder="build/v1/artifacts/$revision/$arch"
image="healthctl-1-qa:hospital-$(git rev-parse --short=12 HEAD)-$arch"
python3 scripts/preview_bundle.py "$folder" --verify "${TRUSTED_MANIFEST_SHA256:?}"
docker image load --input "$folder/app.tar"
python3 scripts/preview_bundle.py "$folder" --verify "$TRUSTED_MANIFEST_SHA256" --staged
export HEALTHCTL_IMAGE="$image"
```

Use that image instead of the development core in the [site guide](site.md). The separate database image must match the digest in deploy/hospital.compose.yaml. The backup image must be built at the same revision for the site architecture. Stage the CA and site files privately. The operator must pre-stage these before going offline. The app archive cannot initialize a whole hospital by itself.

## Check the browser against a retained archive

Use a test checkout that supports the preview option. After the load and verification above, make sure the pinned PostgreSQL image and browser dependencies are staged. The browser driver and fictional fixtures are built from this checkout and may need access to their build dependencies. On a dedicated verification host, from the same shell, run the following.

```sh
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19746 python3 scripts/verify.py browser \
  --preview "$folder" --manifest-sha256 "${TRUSTED_MANIFEST_SHA256:?}"
```

To include [spoken checks](decision.md#check-the-linux-screen-reader) after staging the reader image, also set `HEALTHCTL_ORCA=1`. Replace `browser` with `sources` to repeat only the eight desktop and mobile research checks. Keep the original full browser and backend runs. Do not add these flags to the backend suite.

Record both the application revision and the test checkout, including any changed test files. The runner verifies the inventory and loaded tag, blocks building or pulling a replacement app, and checks the running image ID and container before and after testing. Each run has a separate results folder. On mismatch keep the result failed, review the build inventory and stage the correct archive. Do not obtain a replacement trusted digest from an unverified directory.

For the 22 December 2026 history comparison and private QR exercise use [16fa4a1](inventory-16fa4a1.json). With these files already verified and loaded locally, the commands for the full ARM64 run and the focused emulated AMD64 run are below. Use a clean local checkout of the same revision for the driver. Run them separately.

```sh
revision=16fa4a1e4e197e711142ac0579440b20a18e3672
files="$PWD/build/v1/artifacts/$revision"
HEALTHCTL_MODEL_FREE=1 HEALTHCTL_ORCA=1 CLINICAL_QA_PORT=19746 python3 scripts/verify.py browser \
  --preview "$files/arm64" --manifest-sha256 6de54e6cf866803b868b257822cfcdf527066cec0bbf1c7a97bf9fa2b5b302fc
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19747 python3 scripts/verify.py sources \
  --preview "$files/amd64" --manifest-sha256 bc625fe63c62b6416654fbb13dc13a5f93aed35d65f401dccbe14a5c7fc1b5e5
```

## Identify the running build

For a newly built image, run the check below on the correct host. The output must end with `+git.` and the entire intended revision. In the owner journal open **Readiness and operations → Check installation** and compare **Running build** with the inventory. The downloaded checks and the provider metadata in a new assessment must match. A restored assessment keeps the build that originally generated it. Older assessments recorded only the base version. A matching identifier describes a build input. Always verify the signed inventory and image digest separately.

```sh
docker run --rm --pull never --network none "$image" version
```

An ordinary development build without a recorded revision displays `+unversioned`. The beta version and license have not changed. The offline evaluator writes its build to standard error, separate from the fixed scripted model metadata in the deterministic comparison. Preserve that line with the run and source inventory.

## Rehearse a migration

The local test operator stages the two approved historical images under the following names. See [the earlier log](runs.md) for their construction. Use a separate Docker host with ports 18441–18443 available and the development readers, test browser, fixture and schema validator present. On the matching checkout run each drill in sequence. Each uses temporary credentials and project volumes. The fixture build may need dependency access. The candidate must already be present. The tests compare the running application ID with the staged image at upgrade and restore.

```sh
export HEALTHCTL_MODEL_FREE=1
python3 scripts/verify_release.py --study-pair --baseline-image healthctl-v1-beta7:core --staged-preview "$image" --out "build/v1/beta7-$arch/upgrade-$arch.json"
python3 scripts/verify_release.py --study-pair --baseline-image healthctl-1-qa:baseline-32b5104 --staged-preview "$image" --out "build/v1/first-$arch/first-$arch.json"
```

Keep the baseline, replacement and their backups together. A mismatch stops the exercise. Escalate any changed warning, unexpected automatic action, record discrepancy or deletion replay failure. Restore the previous application and its **own** verified snapshot in isolation. Follow the [reconciliation steps](site.md) before reconnecting anything.

## Check one full experimental build

Compare all files with the independently retained [inventory](inventory-16fa4a1.json) for the selected revision. Keep the original trusted copy separate from the files being checked. Use the output folder from the original build, including both Mac disks, both Linux directories and the components directory. Generated disk files and other build outputs can differ on a new build. Retain new results separately.

```sh
revision=16fa4a1e4e197e711142ac0579440b20a18e3672
python3 -m tests.check_distribution "$revision" "build/v1/artifacts/$revision" \
  docs/v1/inventory-16fa4a1.json \
  docs/v1/recovery-291.json docs/v1/recovery-amd-291.json \
  docs/v1/recovery-first-291.json docs/v1/recovery-first-amd-291.json
```

The local checker reads files only. It compares sizes and digests for exactly 35 files, verifies the component list and both SPDX inventories, and requires one 41-step result per baseline and architecture. Each result must identify the same revision, architecture-specific image and image ID as the corresponding archive manifest. Keep the four original reports. A missing, partial or repeated report requires investigation before staging. Never generate replacement results by copying passing entries.

This checks consistency with the supplied records. It cannot authenticate their publisher, establish that an independent user can install the application or grant clinical or distribution approval. The Windows results cover cross-compilation only. The two Mac disks use ad hoc signing.

## Repeat the packaged Mac and recovery tests

These commands are specific to the retained 16fa4a1 engineering build on the Apple silicon development Mac. Use the repository root, a private account, Docker with Compose, Python 3.11 or newer, the previously staged build dependencies and an independent trusted inventory. Do not substitute another disk, running site, image tag or real workspace. A different revision requires its own receipts and digests.

The desktop verifier checks the source revision against the mounted software. The following procedure uses a fresh local copy at that revision and leaves the active checkout unchanged. It exercises both read-only disks with disposable fictional accounts. The Docker desktop package requires the approved build dependencies. The site exercise needs the two recorded images and the pinned PostgreSQL image already loaded locally. It refuses a changed image ID before starting the disposable site.

```sh
(
set -eu
revision=16fa4a1e4e197e711142ac0579440b20a18e3672
files="$PWD/build/v1/artifacts/$revision"
python3 -m tests.check_distribution "$revision" "$files" \
  docs/v1/inventory-16fa4a1.json \
  docs/v1/recovery-291.json docs/v1/recovery-amd-291.json \
  docs/v1/recovery-first-291.json docs/v1/recovery-first-amd-291.json
review=$(mktemp -d "$PWD/build/v1/replay.XXXXXXXX")
git clone --no-checkout --local --no-hardlinks . "$review"
cd "$review"
git switch --detach "$revision"
test "$(git rev-parse HEAD)" = "$revision"
python3 scripts/verify_desktop.py "$files/healthctl-arm64-native-preview.dmg" --native --model-free
python3 scripts/verify_desktop.py "$files/healthctl-arm64-model-free.dmg" --model-free
app=healthctl-1-qa:hospital-16fa4a1e4e19-arm64
worker=healthctl-1-qa:hospital-backup-292
test "$(docker image inspect --format '{{.Id}}' "$app")" = sha256:cff6f73ca509b352791ac796e3a8eea44f6819cf545457b0837e02e5d84e737a
test "$(docker image inspect --format '{{.Id}}' "$worker")" = sha256:a1f47ef89084c612de48b013d9999c5da0cadffea9e1aa43d4458364a8685f08
python3 scripts/verify_site.py --image "$app" --backup-image "$worker" \
  --database-partition --storage-pressure --failover --primary-crash --retirement --objectives 120 60
)
```

Record each failure and the phase that failed. The Mac disks carry ad hoc signatures only. The script mounts them without opening an interactive session. This does not cover the experience of a new user installing a downloaded package. The recovery script simulates storage pressure, loss of the database connection and a crash of its own primary. It grades restoration against the exercise targets of 120 seconds for recovery and 60 seconds for exposure to lost writes. Verify that a sealed backup omits a deliberately later registration, promotion retains acknowledged writes and the independent final export includes the last registration. An earlier backup alone cannot recover later changes. Keep the application, database, worker, source and recovery receipts together. See [the operational limits](site.md).

<details>
<summary>Earlier 83d84c8 comparison and recovery commands</summary>

For the 22 December 2026 exercise the archive was [83d84c8](inventory-83d84c8.json). With these files already verified and loaded locally, the commands for the full ARM64 run and the focused emulated AMD64 run are below. They require the subsequent QA driver. Run them separately.

```sh
revision=83d84c8477012ad6f1b2c38f9dd3a799858ca2e9
files="$PWD/build/v1/artifacts/$revision"
HEALTHCTL_MODEL_FREE=1 HEALTHCTL_ORCA=1 CLINICAL_QA_PORT=19746 python3 scripts/verify.py browser \
  --preview "$files/arm64" --manifest-sha256 8a1ebe33704bc94e9c5e1a5adf2e65916ea14c53064176f70b1828e87a6ad7e9
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19747 python3 scripts/verify.py sources \
  --preview "$files/amd64" --manifest-sha256 24f85cab2140a530edc8e9f9053c9dff3334baf7561926a67a933c9382a5e05d
```

### 83d84c8 inventory

Compare all files with the independently retained [inventory](inventory-83d84c8.json) for the selected revision. Keep the original trusted copy separate from the files being checked. Use the output folder from the original build, including both Mac disks, both Linux directories and the components directory. Generated disk files and other build outputs can differ on a new build. Retain new results separately.

```sh
revision=83d84c8477012ad6f1b2c38f9dd3a799858ca2e9
python3 -m tests.check_distribution "$revision" "build/v1/artifacts/$revision" \
  docs/v1/inventory-83d84c8.json \
  docs/v1/recovery-276.json docs/v1/recovery-amd-276.json \
  docs/v1/recovery-first-276.json docs/v1/recovery-first-amd-276.json
```

The local checker reads files only. It compares sizes and digests for exactly 35 files, verifies the component list and both SPDX inventories, and requires one 41-step result per baseline and architecture. Each result must identify the same revision, architecture-specific image and image ID as the corresponding archive manifest. Keep the four original reports. A missing, partial or repeated report requires investigation before staging. Never generate replacement results by copying passing entries.

This checks consistency with the supplied records. It cannot authenticate their publisher, establish that an independent user can install the application or grant clinical or distribution approval. The Windows results cover cross-compilation only. The two Mac disks use ad hoc signing.

### 83d84c8 Mac and recovery exercise

These commands are specific to the retained 83d84c8 engineering build on the Apple silicon development Mac. Use the repository root, a private account, Docker with Compose, Python 3.11 or newer, the previously staged build dependencies and an independent trusted inventory. Do not substitute another disk, running site, image tag or real workspace. A different revision requires its own receipts and digests.

The desktop verifier checks the source revision against the mounted software. The following procedure uses a fresh local copy at that revision and leaves the active checkout unchanged. It exercises both read-only disks with disposable fictional accounts. The Docker desktop package requires the approved build dependencies. The site exercise needs the two recorded images and the pinned PostgreSQL image already loaded locally. It refuses a changed image ID before starting the disposable site.

```sh
(
set -eu
revision=83d84c8477012ad6f1b2c38f9dd3a799858ca2e9
files="$PWD/build/v1/artifacts/$revision"
python3 -m tests.check_distribution "$revision" "$files" \
  docs/v1/inventory-83d84c8.json \
  docs/v1/recovery-276.json docs/v1/recovery-amd-276.json \
  docs/v1/recovery-first-276.json docs/v1/recovery-first-amd-276.json
review=$(mktemp -d "$PWD/build/v1/replay.XXXXXXXX")
git clone --no-checkout --local --no-hardlinks . "$review"
cd "$review"
git switch --detach "$revision"
test "$(git rev-parse HEAD)" = "$revision"
python3 scripts/verify_desktop.py "$files/healthctl-arm64-native-preview.dmg" --native --model-free
python3 scripts/verify_desktop.py "$files/healthctl-arm64-model-free.dmg" --model-free
app=healthctl-1-qa:hospital-83d84c847701-arm64
worker=healthctl-1-qa:hospital-backup-276
test "$(docker image inspect --format '{{.Id}}' "$app")" = sha256:726100d27ca6d1876e4773e0000d71b3754a72b8c620dd9a4fbf3345df54053d
test "$(docker image inspect --format '{{.Id}}' "$worker")" = sha256:1e3ff753e57c93e135ee6bbd8bf3d2a01e3dcaaef6df04a8ec2b78027539ba04
python3 scripts/verify_site.py --image "$app" --backup-image "$worker" \
  --database-partition --storage-pressure --failover --primary-crash --retirement --objectives 120 60
)
```

Record each failure and the phase that failed. The Mac disks carry ad hoc signatures only. The script mounts them without opening an interactive session. This does not cover the experience of a new user installing a downloaded package. The recovery script simulates storage pressure, loss of the database connection and a crash of its own primary. It grades restoration against the exercise targets of 120 seconds for recovery and 60 seconds for exposure to lost writes. Verify that a sealed backup omits a deliberately later registration, promotion retains acknowledged writes and the independent final export includes the last registration. An earlier backup alone cannot recover later changes. Keep the application, database, worker, source and recovery receipts together. See [the operational limits](site.md).

</details>

<details>
<summary>Earlier 9b9bfa3 checks before the focused research correction</summary>

### Earlier inventory

Compare all files with the independently retained [inventory](inventory-9b9bfa3.json) for the selected revision. Keep the original trusted copy separate from the files being checked. Use the output folder from the original build, including both Mac disks, both Linux directories and the components directory. Generated disk files and other build outputs can differ on a new build. Retain new results separately.

```sh
revision=9b9bfa3bbd1fb95a352bf84ab2747ea657948e67
python3 -m tests.check_distribution "$revision" "build/v1/artifacts/$revision" \
  docs/v1/inventory-9b9bfa3.json \
  docs/v1/recovery-235.json docs/v1/recovery-amd-235.json \
  docs/v1/recovery-first-235.json docs/v1/recovery-first-amd-235.json
```

The local checker reads files only. It compares sizes and digests for exactly 35 files, verifies the component list and both SPDX inventories, and requires one 41-step result per baseline and architecture. Each result must identify the same revision, architecture-specific image and image ID as the corresponding archive manifest. Keep the four original reports. A missing, partial or repeated report requires investigation before staging. Never generate replacement results by copying passing entries.

This checks consistency with the supplied records. It cannot authenticate their publisher, establish that an independent user can install the application or grant clinical or distribution approval. The Windows results cover cross-compilation only. The two Mac disks use ad hoc signing.

### Earlier Mac and recovery exercise

These commands are specific to the retained 9b9bfa3 engineering build on the Apple silicon development Mac. Use the repository root, a private account, Docker with Compose, Python 3.11 or newer, the previously staged build dependencies and an independent trusted inventory. Do not substitute another disk, running site, image tag or real workspace. A different revision requires its own receipts and digests.

The desktop verifier checks the source revision against the mounted software. The following procedure uses a fresh local copy at that revision and leaves the active checkout unchanged. It exercises both read-only disks with disposable fictional accounts. The Docker desktop package requires the approved build dependencies. The site exercise needs the two recorded images and the pinned PostgreSQL image already loaded locally. It refuses a changed image ID before starting the disposable site.

```sh
(
set -eu
revision=9b9bfa3bbd1fb95a352bf84ab2747ea657948e67
files="$PWD/build/v1/artifacts/$revision"
python3 -m tests.check_distribution "$revision" "$files" \
  docs/v1/inventory-9b9bfa3.json \
  docs/v1/recovery-235.json docs/v1/recovery-amd-235.json \
  docs/v1/recovery-first-235.json docs/v1/recovery-first-amd-235.json
review=$(mktemp -d "$PWD/build/v1/replay.XXXXXXXX")
git clone --no-checkout --local --no-hardlinks . "$review"
cd "$review"
git switch --detach "$revision"
test "$(git rev-parse HEAD)" = "$revision"
python3 scripts/verify_desktop.py "$files/healthctl-arm64-native-preview.dmg" --native --model-free
python3 scripts/verify_desktop.py "$files/healthctl-arm64-model-free.dmg" --model-free
app=healthctl-1-qa:hospital-9b9bfa3bbd1f-arm64
worker=healthctl-1-qa:hospital-backup-235
test "$(docker image inspect --format '{{.Id}}' "$app")" = sha256:d3be23febd325b34ee352b1d57013debf27191468a162fd4d7c2bac26ae32004
test "$(docker image inspect --format '{{.Id}}' "$worker")" = sha256:bdcd7370420295d85424baa8e3c5f523b67a1ca3022b41e6ec07261f910fe9d1
python3 scripts/verify_site.py --image "$app" --backup-image "$worker" \
  --database-partition --storage-pressure --failover --primary-crash --retirement --objectives 120 60
)
```

Record each failure and the phase that failed. The Mac disks carry ad hoc signatures only. The script mounts them without opening an interactive session. This does not cover the experience of a new user installing a downloaded package. The recovery script simulates storage pressure, loss of the database connection and a crash of its own primary. It grades restoration against the exercise targets of 120 seconds for recovery and 60 seconds for exposure to lost writes. Verify that a sealed backup omits a deliberately later registration, promotion retains acknowledged writes and the independent final export includes the last registration. An earlier backup alone cannot recover later changes. Keep the application, database, worker, source and recovery receipts together. See [the operational limits](site.md).

</details>
