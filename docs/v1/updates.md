# Stage software and content updates

Engineering exercise · synthetic files only · 21 December 2026

The connected transfer host and the installation can be different machines. Both use the same signed inventory. The disconnected verifier has no download command. No process checks for updates during startup or sends installation information to a publisher. Only an operator running healthctl-fetch requests files from an explicitly chosen HTTPS directory. Keep that command off disconnected and clinical hosts. It has no access to the application database through these instructions.

There is no public update service or trusted distribution key for this preview. Do not download a product or choose a signer based on this guide. A signed transfer can still contain unsuitable material. Check intended use, rights, publisher, platform code signatures and clinical review separately before activation. Do not use the software or content channel for model acquisition. Use the separately gated [qualification process](qualification.md).

## Before any transfer

1. Identify the accountable release owner and destination. Preserve the approved build identity, signer public key, channel, platform, highest accepted sequence and withdrawal notices independently of the delivery and database. Obtain the exact commitments out of band. Check both clocks.
2. Stop on missing authorization, changed scope, an expired or retired key, or an unknown highest accepted sequence. Replacing a key requires trusted reprovisioning. The tools have no online revocation check. Use zero only for the first delivery to that target.
3. Choose new folders under a private staging directory. Allow space for the full delivery, the staging copy, backups and the previous installation. Keep these separate. Do not stage personal information, site keys, environment files, record exports or backups as components. Do not share a writable staging parent.

For a development checkout with the pinned Go dependencies already available, build the commands on the appropriate hosts.

```sh
mkdir -p build/v1/transfer-tools
GOPROXY=off go build -trimpath -o build/v1/transfer-tools/ ./cmd/healthctl-bundle ./cmd/healthctl-fetch
export PATH="$PWD/build/v1/transfer-tools:$PATH"
```

## Prepare an unsigned inventory

The release owner selects a complete set of approved files from a dedicated directory. Use explicit basenames, no subdirectories. Use **software** for binaries and **content** for reviewed reference collections. Supply the 40-character source revision, next sequence, target such as linux-arm64 and an RFC3339 expiration. File names, sizes and digests are visible to the receiving operator.

```sh
healthctl-bundle -prepare -from "${DELIVERY:?}" -channel "${CHANNEL:?}" -platform "${TARGET:?}" \
  -revision "${REVISION:?}" -sequence "${NEXT_SEQUENCE:?}" -expires "${EXPIRES_UTC:?}" \
  -- app.tar app.spdx.json manifest.json LICENSE THIRD_PARTY_NOTICES.md use-notice.md
```

The example selects a software preview. Replace the selection for other deliveries. Review the generated release.json independently against the build record. The authorized signing process signs those exact bytes with Ed25519 and provides a detached binary release.sig. Keep private keys outside the directory. Neither command holds a signing identity. An unsigned or changed delivery must fail.

## Optional private mirror

On a separate connected staging host, use an approved HTTPS directory that serves the two metadata files and the listed components as ordinary files. Use a dedicated CA file for a private authority. Omitting -ca uses system trust. No redirects, URL parameters, credentials, proxy environment configuration or compression. The operator controls which directory to trust. The server can observe the client network address, request time and selected filenames. It receives no application record, model credentials or account details from the tool. Choose the maximum total component bytes before downloading. Allow up to 1 MiB of inventory and 64 bytes of signature separately.

```sh
healthctl-fetch -mirror "${APPROVED_DIRECTORY:?}" -ca "${MIRROR_CA:?}" -to "${DOWNLOADED:?}" \
  -channel "${CHANNEL:?}" -platform "${TARGET:?}" -after "${LAST_SEQUENCE:?}" \
  -max-bytes "${PAYLOAD_LIMIT:?}" -trusted-public "${TRUSTED_PUBLIC_HEX:?}"
```

The tool checks the signature, scope, sequence, validity and total size before requesting components. It checks each file's length and digest while transferring and checks expiry again before staging. The one-hour operation deadline includes the full transfer. An error leaves the running application unchanged. Inspect the clock, TLS trust, private path, sequence, payload limit, available disk and complete signed inventory. Never lower the recorded sequence or disable verification to retry. An interrupted host may leave a private temporary folder. Treat it as incomplete, account for its contents and start again in a new folder.

## Offline receipt, activation and rollback

Use the signed files from approved media or the mirror staging host. On the destination check local time, revocations and the independent record again. The trusted key is 64 lowercase hexadecimal characters. Keep the same last accepted sequence until registering this delivery. Each independently managed target keeps its own record.

```sh
healthctl-bundle -from "${BUNDLE:?}" -to "${NEW_STAGE:?}" -channel "${CHANNEL:?}" \
  -platform "${TARGET:?}" -after "${LAST_SEQUENCE:?}" -trusted-public "${TRUSTED_PUBLIC_HEX:?}"
```

Register the verified sequence and hashes in the independent inventory before activation. Keep original signed files for audit. Only staged components are eligible. Separate release.json and release.sig from the six preview files when using the [strict image inventory check](preview.md), which rejects extra files. Verify the image ID again after loading. For software, quiesce writes and ingress, verify a final encrypted backup, test migration on an isolated copy, confirm record and warning equality, then follow the [site procedure](site.md). Recheck platform signatures and authority before opening access. For content, follow the [evidence review](../evidence.md) including rights, permitted population, expiry and withdrawal. Transport approval cannot activate a collection.

On a mismatch keep ingress closed. Preserve the affected versions. Withdraw the package, notify the responsible operators through the approved incident process and use the previous binary with its own verified pre-update snapshot. Account for later writes, replay restrictions and deletions, check restored scope and keep the sequence floor. A new distribution of old software needs a new authorization and sequence. Never downgrade a migrated database in place.

## Reproduce the local exercises

Run the following only in a disposable test checkout with the local build dependencies, Python 3.11 or newer, OpenSSL supporting Ed25519 and the two tools above. Set TARGET to the host OS and architecture, for example darwin-arm64. The test signs only fictional exercise files using ephemeral keys and serves them only on loopback.

```sh
go test -count=1 -race ./cmd/healthctl-fetch ./cmd/healthctl-bundle
python3 scripts/verify_transfer.py build/v1/transfer-tools --target "$TARGET" --revision "$(git rev-parse HEAD)"
```

For the software replacement test, first [build and stage](preview.md) two trusted preview revisions of the same architecture and the matching candidate components. Use a private Docker test host. Keep the checker and image hashes from a separately protected source. Supply PREVIOUS_REVISION as the full earlier commit. Prepare the browser and Python protocol fixtures locally before isolation. Preload the exact PostgreSQL image specified by the [disconnected test](../../scripts/verify_disconnected.py). The test loads the same verified candidate tag, runs its verifier without network access and replaces only its temporary application. The previous application and a separate pre-change snapshot test rollback. There is no local inference service.

```sh
mkdir -p build/v1
docker build -f tests/browser.Dockerfile -t healthctl-1-qa:browser-update .
docker build -f tests/fixture.Dockerfile -t healthctl-1-qa:fixture-update .
python3 scripts/verify_update.py "${CANDIDATE_FOLDER:?}" \
  --sha256 "${MANIFEST_SHA256:?}" --verifier-sha256 "${VERIFIER_SHA256:?}" \
  --previous-revision "${PREVIOUS_REVISION:?}" --browser healthctl-1-qa:browser-update \
  --fixture healthctl-1-qa:fixture-update
```

The one-use signer, previous software, candidate, architecture and fixture names are specific to this exercise. The QA channel cannot confer release approval. The Docker host itself is outside the isolated network namespaces. Review [observed limits](qualification.md) and [recorded outcomes](runs.md) before drawing any deployment conclusion.

When the interface changed, also build the previous revision's matching browser fixture. Use a clean checkout of PREVIOUS_REVISION as the build context and pass `--from-browser healthctl-1-qa:browser-earlier` to the command above.

```sh
docker build -f "${EARLIER_CHECKOUT:?}/tests/browser.Dockerfile" -t healthctl-1-qa:browser-earlier "$EARLIER_CHECKOUT"
```

The earlier browser performs the original ten checks before replacement. The candidate browser performs the twelve new checks on the upgraded database. Both viewports are mandatory. Keep the outage fixture and the independent restart, rollback, printed report and restore checks enabled.
