# Native preview and evaluation · 2026-12-21

This is a local, experimental build for fictional exercises on Apple silicon. Keep the Docker installation, its storage and its recovery kit intact. The disk image is ad hoc signed and unnotarized. Do not distribute it or disable Gatekeeper. Independent installation and release signing remain open.

## Using the Mac preview

In the journal, look for **Protect your journal**. The [desktop panel](screens/launcher-recovery.png) and [narrow view](screens/launcher-recovery-mobile.png) describe the launcher's encrypted copy. Use **Back up workspace** in the launcher, save the passphrase separately and choose **Recheck backup status** in the journal. A recent recorded copy is separate from a successful recovery test. Verify a restore into another workspace. If the check fails, retry it without leaving the journal. Check storage space and choose an unused filename if a backup fails. A fresh or restored workspace needs its own backup. Keep previous copies.

The native launcher and Mac Docker launcher include the installation key inside each encrypted copy. The source checkout uses a separate recovery kit and scheduled snapshots. Follow the instructions for your own installation. A backup from the launcher does not rotate older copies.

Select **Check this Mac before setup** to see the OS, architecture, logical CPUs, physical RAM, free space, required file presence and whether two local ports can be bound. The check creates no workspace, starts no database and contacts no service. While running, occupied ports are expected. Stop the workspace and check again to distinguish a conflict. Check the package signature and digest separately. Keep at least 1 GiB free for setup and allow extra space for restores. A resource observation cannot predict model capacity. The Windows source has the equivalent **Check this PC before setup** control, awaiting a Windows run.

For OCR practice use the native Mac preview built with the reader below or the model-free Docker build. Open **Source reports**, choose a fictional printed scan, declare the subject, read it locally and use **View original page** on a row. A [line outline](screens/printed-row.png) may appear on a unique match. Enlarge and check the actual page, digits, units and owner. Leave ambiguous rows out. Confirming an entry and disclosing it are separate actions.

On an authorized test Mac, verify the file digest against the build record and the platform signature. Copy the app from the disk image to a new location, keeping other versions separate. Open it and choose **Open journal or try the demo**. No separate database, compiler, subscription or Docker is needed for this path. Allow at least 1 GiB for first setup and space for data, private backups and a second restored workspace. Keep the Mac account and disk protected. Another person controlling that account controls the local service, API settings, files and password reset.

1. Create the local owner. Open **Setup and troubleshooting** and save a fictional text report. Practice with fictional information only. Use the scripted demo before considering any connection.
2. Use **Connect a model** for destination and cost review. Subscription use needs explicit consent and an available plan. API keys are optional and separately billed. This build includes the English Tesseract data for printed text. It has no generative model, local transcription or embeddings. Password-protected PDFs require a separate readable copy. If extraction fails, use a shorter excerpt or paste a transcription. The browser connects to the local service while it is running.
3. **Back up workspace** writes a passphrase-protected archive. Keep the passphrase separately. A password reset cannot open a lost archive. On the Mac use **Check or restore a backup** then **Restore a copy**. On Windows use **Restore a backup to a new workspace**. A restore verifies the archive, imports it separately and stops the old workspace after successful startup. Reconcile all subsequent removals and access changes while isolated. Confirm recovery in the journal, sign in again, and compare the restored report and diary. Host-specific subscription credentials and API keys must be reconnected separately. Earlier native workspaces remain on disk until removed.
4. Quit closes the launcher. Use **Stop the workspace** to stop both local services before changing the app or moving the disk image. Reopen the same app and journal to resume. **Save diagnostics** reports only the runtime type, OS, architecture, readiness and free-space threshold. If setup stops, free disk space, close any other controller and reopen. Never delete a data directory to force a restart.
5. Follow the [protected update procedure](#update-a-native-workspace) for a compatible replacement. Before an update, take and test a backup. Stop the old app, retain its binary and use a separately verified build. Keep PostgreSQL major versions the same. Read the [rollback restriction](../decisions/0017-rollback-scope.md) first. An old program can reopen a specialist assessment even if both old options are cleared. For an unaffected and verified snapshot only, use its matching program in a separate test account. Do not point an older binary at upgraded storage. Delete affects only the active native workspace. Remove all affects every workspace in this preview, including old restored copies. Neither action erases copies exported elsewhere.

## Building and retesting locally

The local developer stages the [PostgreSQL 16.16 source](https://www.postgresql.org/ftp/source/v16.16/) and [published checksum](https://ftp.postgresql.org/pub/source/v16.16/postgresql-16.16.tar.bz2.sha256) under build/v1/pg-source. The script verifies SHA-256 before extracting. It installs only to the project staging tree, links the bundled library relative to the executable, and uses system libraries. The Go server and backup controller use the existing PostgreSQL schema and encrypted desktop archive format. No redistribution decision or license change is implied. Review notices and the runtime inventory separately.

On an Apple silicon Mac with Xcode command line tools, CMake, Go, Node, npm and Python 3 installed, stage the following in build/v1/reader. Use a fresh project checkout for these commands.

- [Leptonica 1.87.0](https://github.com/DanBloomberg/leptonica/releases/download/1.87.0/leptonica-1.87.0.tar.gz) as lept.tar.gz
- [Tesseract 5.5.3](https://github.com/tesseract-ocr/tesseract/archive/refs/tags/5.5.3.tar.gz) as tess.tar.gz
- Approved English OCR data as eng.traineddata, SHA-256 7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2. The verified local build reused the file from /usr/share/tesseract-ocr/5/tessdata in the staged model-free core image.

The staging script verifies all three digests. The [build wrapper](../../scripts/build-staged-mac.sh) reads only the output paths from both successful builds in this run. If a build stops, inspect the logs in the latest build/v1/mac-inputs directory and rerun after correcting the error. Earlier partial directories are ignored. The runtime uses PDFKit, Core Graphics and ImageIO for digital text, rendering and pixel decoding. It links the English print reader statically with Leptonica and Tesseract. The helper has a limited lifetime, fixed arguments, a minimal environment and no network client of its own. macOS does not give it the Linux network namespace. No claim of operating-system isolation. The Mac and Linux engines can produce different rows, line breaks or image bounds. Check every original, especially scans, mixed pages and tables. This is a printed writing exercise only.

```sh
go mod download
npm --prefix web ci --no-audit --no-fund
bash scripts/build-staged-mac.sh
python3 scripts/verify_desktop.py build/v1/native/healthctl-arm64-native-preview.dmg --native --model-free
HEALTHCTL_QA_DMG="$PWD/build/v1/native/healthctl-arm64-native-preview.dmg" go test -race -count=1 -v ./cmd/healthctl-bundle
```

## Windows native engineering build · pending

Use an isolated x64 Windows account with long paths enabled, Python 3.12+, .NET Framework 4.8 including csc, Git, Go matching go.mod, Node and the cached module and web dependencies. Use a checkout with automatic line ending conversion disabled. Keep the Docker launcher and storage separate. No Windows PostgreSQL distribution or Authenticode release has been approved or built here.

An independent packager must stage a vetted, relocatable PostgreSQL 16.16 x64 runtime with its dependencies and notices. Include bin, lib, share/postgres.bki and notices/PostgreSQL.txt. The trusted inventory digest covers a sorted compact JSON mapping from case-sensitive relative forward-slash filenames to lowercase SHA-256 digests. Use ASCII JSON escaping and no final newline. Verify the upstream signature, package rights, path lengths and the digest via an independent trusted channel. Do not derive trust from the unverified local copy. Neither this source tree nor the installer fetches that runtime. Environment variables below name the staging folder and the separately verified digest.

For a printed report build, also stage a separately reviewed x64 reader tree. Supply portable ASCII names, no links or case collisions, a complete DLL set and the following files.

- Put pdfinfo.exe, pdftotext.exe, pdftoppm.exe, pdfimages.exe and tesseract.exe under bin.
- Include tessdata/configs/tsv and tessdata/eng.traineddata with SHA-256 `7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2`. English print only.
- Put Poppler.txt, Tesseract.txt, Leptonica.txt, English.txt and the other required notices under notices. Include the required source and distribution materials separately for rights review.
- Use a versions.json object at the root with entries for Poppler, Tesseract, Leptonica and each dependency. Use the exact version strings beginning with a digit. Verify this tree independently using the same digest method as PostgreSQL.

```powershell
python scripts/build_native_windows.py --pg "$env:HEALTHCTL_NATIVE_PG" --approved-tree-sha256 "$env:HEALTHCTL_APPROVED_PG_DIGEST" --reader "$env:HEALTHCTL_NATIVE_READER" --approved-reader-sha256 "$env:HEALTHCTL_APPROVED_READER_DIGEST"
$revision = git rev-parse --short=12 HEAD
$package = "build/v1/native/healthctl-windows-x64-native-$revision.zip"
Get-FileHash -Algorithm SHA256 $package
Expand-Archive -LiteralPath $package -DestinationPath build/v1/windows-drill
python scripts/verify_desktop.py build/v1/windows-drill/healthctl --native --model-free
Start-Process "build/v1/windows-drill/healthctl/Open healthctl.exe"
```

Omit both reader flags for a text-only build. PDF and image tools then stay disabled even if present on the machine. The full build checks the reader inventory in setup and before first use in the running app. If a tool fails verification, keep the original and replace the complete app from the reviewed copy. The full verification command exercises six synthetic documents and checks their originals after restore. P33–34 cover builds and Linux CLI compatibility only. No Windows reader runtime or redistribution has been approved.

Run only the reviewed local artifact. Keep Windows protections enabled. Unzip fully into a new private location before opening. The shared controller uses the local user profile under LOCALAPPDATA, with loopback-only services. Use the same backup and removal steps as for the Mac. Keep both the application and private files on a local NTFS disk. Save backups to a new filename. Copy them separately for recovery. No release support until the exact signed artifacts, privacy controls, failure paths and recovery are verified by independent operators.


## Local component verification

See the [staging guide](updates.md) for inventory preparation, optional private mirror transfer and withdrawal.

Use a new private staging directory and the trusted key obtained independently of the package. Obtain the last accepted sequence from a separately protected inventory. Refuse missing or unclear provenance. The same validator accepts authorized downloaded and removable-media deliveries. It does not fetch, install, execute, sign releases or change clinical approval.

```sh
go run ./cmd/healthctl-bundle -from "$BUNDLE" -to "$NEW_STAGE" -channel "$CHANNEL" -platform "$TARGET" -after "$LAST_SEQUENCE" -trusted-public "$TRUSTED_PUBLIC_HEX"
```

The release authority signs the exact compact Go JSON encoding of the manifest in cmd/healthctl-bundle with Ed25519. Save the bytes as release.json and the detached signature as release.sig. The format is healthctl/offline-1. It binds channel, platform, source revision, increasing sequence, validity period and each component basename, length and SHA-256 digest. Verify clock accuracy first. Only listed regular files enter staging. Check platform signatures, content rights, release approval, backup, rollback rehearsal and revocation before activation. Maintain the highest accepted sequence outside the archive. A withdrawal or old snapshot requires an explicit site decision, isolated recovery and a newly authorized delivery. A passing fixture-key test is no release signature.

## Fictional clinic

Use **Evaluate healthctl** and enter the separate fictional clinic. Begin a timed exercise before the handoff. Pick general practice, respiratory or metabolic practice. The sample files are fictional prompts. They do not enable new clinical pathways. Create separate staff and clinician accounts, assign a visit, issue a private link, replace it, and practice review from another device on a trusted clinic network. Save gaps from the fixed list and mark any assistance. The saved worksheet survives sign-out. Finish and compare mean confirmed time with your supplied usual time. The clock includes waiting. The comparison covers all confirmed visits since reset. The fixture charges no inference fees. Review the fields and download the local report only if permitted. Reset before changing department or beginning another exercise. Reset never erases previous downloads. Rehearsal accounts, timings and records do not transfer into a real clinic.

### Review a fictional exercise before sharing

Choose **Review rehearsal results** and expand **Preview feedback fields**. Inspect the totals, time and any selected exercise fields. Even the timestamps can identify a team. **Download local report** rechecks access and compares the latest results before saving exactly the JSON you reviewed. A running clock alone does not replace those bytes. Choose review again for a later clock reading. If registrations, answers affecting the counts or worksheet settings change, inspect the new preview and download again. No report is transmitted to a maintainer.

### Read a history export

In **Report**, keep a copy using **Download JSON** for the existing format or **Save history with sources (v2)** for origin mappings. An unfinished history can be saved while a response is pending. It cannot include later changes. If the revision has changed, reopen **Report**, check the warnings and revisions and download again. Protect downloads separately from the installation. They are readable files.

Version 2 retains the original fields. In the clinical-history/origins-2 profile, each sentenceOrigins entry points to a text field. A spanPointer on a finding identifies the original answer. Slice its UTF-8 bytes from startByte through the byte before endByte. A missing span may instead have an original report row, locator or earlier encounter reference. Do not treat a question, an unknown detail or a proposed explanation as a reported observation. Current is a property of the exported snapshot. Recheck the cited publication, permitted use, findings and revisions before any reuse.

The Go reader in internal/interchange validates the mapping by recomputing it. It reads clinical-history/1, the earlier unprofiled clinical-history/2 and this named profile. It rejects unsupported profiles and changed mappings. A consistent mapping cannot authenticate the file or restore a workspace. Use an encrypted backup for recovery. No automatic import or merge is provided.

## Printed line review under load

The [retained Mac rehearsal](preview.md#repeat-the-packaged-mac-and-recovery-tests) can print a Leptonica warning about PNG support and a BMP fallback. The [native build](../../scripts/stage-mac-reader.sh) uses macOS for image decoding and PNG previews and omits the optional library codecs. Check the rendered preview, recognized text, line coordinates and restored original separately. A missing image, wrong location or altered original fails the rehearsal. The Mac disk tool also reports a deprecation warning on this development host. A failed mount or detach requires investigation.

A scanned image or scanned part of a PDF is always uncertain. Check the original and correct any extraction before selection. If there is no matching highlight, use the full page. Identical or ambiguous lines, invalid coordinates and missing location metadata cannot identify a unique region. A highlight does not check identity, units, decimals or meaning.

The development reader obtains the original plain text and line locations from one recognition. Coordinates are optional and the existing short-budget path reads only text. The Mac reader keeps the combined stream within its one MiB pipe. The command-line reader uses a separate private temporary directory per page and reads at most one MiB per output. Both keep only the original text as the transcription. Run `python3 scripts/verify_print_tools.py --revision "$(git rev-parse HEAD)" --constrained` after staging the corresponding native-architecture Linux preview. It repeats the normal check under a 0.05 CPU quota. This is an artificial scheduling exercise. It cannot qualify Windows or size a site.

## Update a native workspace

Use fictional workspaces only. These development builds do not have a production release signature. A matching file inventory checks consistency. It does not establish the publisher's identity. Keep platform protections enabled.

1. Close all journal tabs and other launchers. In the original app choose **Back up workspace**, save the archive outside the managed workspace and keep the passphrase separately. Test recovery in a separate local account. Stop the original workspace. Keep that app and the backup.
2. Verify the replacement package and install it alongside the earlier one in a new folder. Keep the platform and bundled PostgreSQL major version unchanged. Choose **Check this Mac before setup** or **Check this PC before setup**. Compare the displayed build with the expected revision. Allow space for a complete second workspace and another backup.
3. If the earlier build differs or lacks a build marker, choose **Update workspace** in the verified replacement. Choose a fresh file outside the workspace and a new backup passphrase. Keep the window open. The app stops the earlier service, saves an encrypted copy, reads it back into a new database, checks readiness and switches the selected directory. It keeps the original directory. No network download or model is needed. A second attempt on the same build is refused.
4. Sign in again. Review deletions, users and retention before enabling access. Check the build, diary, history, reports, provider and backups. Plan sign-ins and local platform keys need new authorization. Verify the selected service and cost controls separately. The backup and earlier workspace still contain sensitive material. Apply retention rules to every copy.
5. If anything stops partway through, reopen setup and check the selected build and saved records. If the original is still selected, keep it closed until its scope restrictions have been verified. Use isolated forward recovery for any uncertainty. Keep every backup. Resolve storage or file errors before repeating with a fresh filename. Do not delete workspace folders by hand.
6. Keep pre-fix software closed if specialist permissions could have been enabled. For a verified unaffected rollback, first back up later entries with the new app. Stop it. In a separate private account open the verified original app and restore the matching pre-update archive. Earlier previews can label this **Restore a backup into a new workspace**. Verify and reconcile as above. The earlier snapshot excludes later writes. Recover those separately with their own app and archive. Never open a newer database directly with an earlier build. Old preview controllers cannot enforce this restriction.

For engineering checks on a Mac use two verified disk images. On Windows use the two native ZIP files built for that machine. Both files must be local and model-free. Supply independently recorded SHA-256 values. The [update rehearsal](../../scripts/verify_native_update.py) uses only temporary directories and checks both snapshots and actual app versions.

```sh
python3 scripts/verify_native_update.py "$PREVIOUS" "$REPLACEMENT" --previous-sha256 "$PREVIOUS_DIGEST" --sha256 "$REPLACEMENT_DIGEST"
```
[P73](runs.md) exercised both mounted native Mac packages from 96ed271 to 252da82 including a rollback and an independent restore of work saved after the update. Only the new controller can enforce the build check. Windows verification is outstanding.

## Check a backup before rollback

Use the newer verified native program on the matching platform with free space for the whole restored database. This check is for healthctl native archives. Older, untrusted or unrelated programs must stay closed. Only use backups from a trusted installation.

1. On Mac choose **Check or restore a backup** then **Check before rollback**. On Windows choose **Check a backup before rollback**.
2. Select the exact pre-update archive. Enter its passphrase. The controller verifies the complete file before importing it into a temporary database, checks the migration history and reads encrypted histories. It starts no journal server in that copy and never selects it.
3. Wait for the result. If specialist permissions are present, a step fails or cleanup is incomplete, keep the earlier application closed. Keep the original file and recover separately with a verified compatible newer build. A matching passphrase cannot resolve incompatible migrations.
4. A clear result covers only that file and the earlier specialist permissions. Verify the release, keys, later deletions, access and intervening work separately. Repeat if the archive changes. The check cannot stop someone from manually starting an older program.

See [the recovery rule](../decisions/0017-rollback-scope.md) and [migration history checks](../decisions/0018-recovery-preflight.md).
