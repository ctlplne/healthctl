# Disconnected comparison protocol · 2026-12-21

**Blocked before entry for both variants.** No approved weight source, runtime, machine, model license decision or resource authorization. No weights were acquired or exercised. The application remains an experimental beta. See [remote failures](live.md), [software checks](runs.md) and [gates](matrix.md).

| Scope | Personal ChatGPT gpt-6.1-terra | MedGemma 2 E4B | MedGemma 2 26B A4B |
|---|---|---|---|
| Synthetic interview arms | L02 completed 112, 10 failed. L06 repeated nine, two failed | 0, blocked | 0, blocked |
| Report variants | L02 six exercised, no invariant failure | 0, blocked | 0, blocked |
| Printed images with model, speech, clinical drafts, local evidence synthesis | Unqualified | 0, disabled | 0, disabled |
| Latency, resources and cost | See L02, no price inferred for included requests | Unknown | Unknown |
| Release suitability | Failed | Unverified | Unverified |

N06 and N07–09 exercise the disconnected application and OCR. It cannot establish an inference, model, speech, hospital networking or hardware claim. The inventory tests use inert bytes and an in-memory transport. They do not start a model.

## Development checks

```sh
go vet -tags qualification ./cmd/... ./internal/...
go test -race -count=1 -tags qualification -run 'Test(Task|Qualification|MissingQualification|ModelInventory|OfflineStage|SiteDispatch|FocusedReplays)' ./evaluation ./cmd/healthctl-bundle ./cmd/evaluate ./internal/provider
python3 -m unittest tests.test_live_summary tests.test_live_measurement tests.test_compare_qualification
```

## After the entry decisions only

Freeze a feature-complete candidate, scripts, evidence, disjoint held-out cases and an authorized baseline on that revision. Complete the software runs first. Obtain separate acquisition, terms, hardware, time, storage and run approval per variant. At that time review the [model card](https://developers.google.com/health-ai-developer-foundations/medgemma/model-card), [deployment guide](https://developers.google.com/health-ai-developer-foundations/medgemma/get-started), [terms](https://developers.google.com/health-ai-developer-foundations/terms) and [use policy](https://developers.google.com/health-ai-developer-foundations/prohibited-use-policy). Never place the inventory or runtime inside a checkout, image or installer.

A site signer should provision a flat folder for exactly one version. Sign the exact compact Go JSON of [Manifest](../../internal/offline/stage.go) using Ed25519. Use release.json, raw release.sig, a strictly increasing sequence, a site approval window, GOOS-GOARCH, exact 40-character healthctl commit and one of the two channel names below. List each allowed regular data file with size and SHA-256, including qualification.json in [ComparisonPlan field order](../../internal/offline/models.go) using format healthctl/qualification-1. Bind the frozen corpus fingerprint, remote result file SHA-256, hardware and runtime settings, template, weights and approval record. Verify the runtime executable and actual loaded files and settings independently. The evaluator cannot attest which weights a server loaded.

Use a dedicated account with private empty inventory and results folders. Provide the public key in hex and exact manifest hash out of band. Set SOURCE to the approved offline medium, PREVIOUS to the last accepted sequence from an independent ledger (0 initially), and VARIANT separately to medgemma-2-e4b or medgemma-2-26b-a4b. Read all HEALTHCTL_M8 values below from the approved plan. An environment value cannot authorize an exercise.

```sh
set -eu
umask 077
export GOPROXY=off GOSUMDB=off
rev=$(git rev-parse HEAD)
platform=$(go env GOOS)-$(go env GOARCH)
go build -trimpath -o "$RESULTS/bundle" ./cmd/healthctl-bundle
go build -trimpath -tags qualification \
  -ldflags "-X main.comparisonRevision=$rev -X github.com/ctlplne/healthctl/internal/buildinfo.revision=$rev" \
  -o "$RESULTS/compare" ./cmd/evaluate
inventory() {
  "$RESULTS/bundle" -to "$HEALTHCTL_M8_INVENTORY" -trusted-public "$HEALTHCTL_M8_TRUSTED_PUBLIC" \
    -channel "$VARIANT" -platform "$platform" -release-sha256 "$HEALTHCTL_M8_MANIFEST" "$@"
}
inventory -model-action import -from "$SOURCE" -after "$PREVIOUS"
inventory -model-action verify
```

Record the accepted sequence. Mount the inventory read-only. Deny external traffic before installation and startup. Capture attempted connections on the host and in each namespace including DNS. Keep the operator-approved runtime on a private literal IPv4 loopback port in the same namespace. This harness requires an OpenAI-compatible /v1 endpoint without credentials. It cannot qualify a credentialed or shared serving deployment. Reject unexplained attempts, differences in effective model or runtime, downloads or cloud fallback. The operator must separately start and verify that runtime. None has been selected. Repeat for each authorized format, native and prompt, with distinct files and the agreed REPEATS from 1 to 10.

```sh
export HEALTHCTL_M8_SCOPE=approved-disconnected-synthetic
export HEALTHCTL_M8_INVENTORY HEALTHCTL_M8_MANIFEST HEALTHCTL_M8_TRUSTED_PUBLIC
export HEALTHCTL_M8_APPROVAL HEALTHCTL_M8_BASELINE HEALTHCTL_M8_FORMAT
run="$RESULTS/$VARIANT-$HEALTHCTL_M8_FORMAT-$HEALTHCTL_M8_MANIFEST"
"$RESULTS/compare" -release -repeat "$REPEATS" -qualification "$VARIANT" -out "$run.json"
```

Keep nonzero outcomes. Reconcile a written result even if a clinical check failed.

```sh
python3 scripts/analyze_live.py evaluation/release-development-8.json "$run.json" \
  --local "$VARIANT" "$HEALTHCTL_M8_MANIFEST" "$HEALTHCTL_M8_BASELINE" "$rev" "$HEALTHCTL_M8_FORMAT" \
  --repeat "$REPEATS" --out "$run-summary.json"
```

The analyzer checks pins and completeness against the deterministic fixture. An exit of 1 records review items, including omissions. Keep each private result. [Compare with the frozen remote result](#pair-each-variant-with-the-frozen-remote-file) before drawing any conclusions. Report task counts, retries, repairs, validator rejections, exact model IDs, schema failures, latency and omissions. Report metrics for report calls are grouped by repetition. A skipped variant may perform no calls. Review every result and unmeasured case with independent reviewers. Record peak RAM, VRAM, power, throughput and outage recovery separately. Recheck correction, withdrawal, source attribution, conflicts, warnings, scoped evidence, drafting, abstention, language and specialty, 30 printed images with human cross-check, speech, embedding, search, medicine checks, export, restart, recovery and signed updates under network denial and during outage. Unsupported tasks stay disabled. A run never changes approved tasks.

Stop the runtime, verify no open inventory use, unmount the read-only view and verify the exact copy before retirement.

```sh
inventory -model-action remove
```

This removes only the selected verified inventory copy. Account separately for source media, backups and approved retention of results. Quarantine differences for operator review. No automatic deletion of unknown files.

## Disconnected core rehearsal

Run both the observer and the original application by passing the staged application tag without `--observe` for the second exercise. The expanded selection requires desktop and narrow-screen results for each of eleven journeys. It adds mixed-language notices, a delayed safety check, interrupted diary and registration saves, standalone evidence and source withdrawal. An incomplete selection fails even if the browser runner returns success. A failure before the trace checkpoint provides no connection verdict.

On the staging host build the core, browser and temporary observer. Keep the test image out of distribution. Stage the exact PostgreSQL image in scripts/check_hardening.py before isolation. This exercise requires a Linux container engine with unprivileged child tracing available. If tracing is denied, record the gap without relaxing host or container protections.

```sh
docker build --target core -t healthctl-1-qa:hospital-032 .
docker build -f tests/browser.Dockerfile -t healthctl-1-qa:browser .
docker build --build-arg CORE=healthctl-1-qa:hospital-032 -f tests/offline-trace.Dockerfile -t healthctl-1-qa:observed .
python3 -m unittest discover -s tests -p 'test_offline_connect.py'
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed --browser healthctl-1-qa:browser --observe
```

The harness pins the staged image IDs and denies external networking before database creation. It checks address assignments, IPv4 and IPv6 routing and non-loopback packet counts. The observer follows the app and its children including the printed reader. It checks connect, sendto, sendmsg and sendmmsg metadata without retaining payloads. Only loopback PostgreSQL on 5432, Unix sockets and writes on already connected sockets are expected. It rejects unknown calls, batched destinations and missing database activity. Only aggregate counts leave each temporary filesystem. The ordinary browser checks for external page requests are separate.

See N07–09 in the [run log](runs.md). This observes running application phases through the last checkpoint before each restart or teardown. It excludes the browser and database executables, separate readiness processes, the final shutdown interval, speech, inference and hospital LAN. Repeat on final packages with full process coverage and with each separately authorized model, including outage and signed offline update trials.

## Staged archives · 5fb0876 · 21 December 2026

The [loaded application images](inventory-5fb0876.json) passed the isolated browser, 30-panel OCR and recovery checks on ARM64 and emulated AMD64. N10–11 in the [log](runs.md) record the exact scope and observer image. The derived ARM64 observer reported 62 database calls on loopback and zero unexplained sampled calls. This does not establish a disconnected inference, speech or embedding result. E4B and 26B A4B remain separately blocked.

## Runtime connection checks

**Failed on the disposable browser.** In N56, network isolation held. All 214 attempts beyond the local application were unreachable. No page-initiated external request was observed. A blank browser also attempted connections without healthctl. The blank result cannot establish a cause for the application run. Keep every attempt in the failure count.

| Observed browser process group | Port 53 | Port 443 | Unclassified |
|---|---:|---:|---:|
| New fictional diary | 24 | 2 | 0 |
| First restart | 24 | 1 | 0 |
| Separate restore | 36 | 2 | 0 |
| Restore restart | 24 | 1 | 0 |
| 30 printed panels | 96 | 4 | 0 |

Use only local test images, never release containers or real profiles. With the staged ARM64 application observer and matching Playwright image from c6c85bd, build two disposable layers from the repository root. These use the approved Debian counter from the existing test image. No additional privileges. The database runs as its own user with a private subdirectory and explicit loopback binding. This differs from the stock database setup in N52–54. The harness checks base layers and entry points. Trace only socket metadata in temporary memory, omit payloads, and return counts. Use an unused numeric suffix for each replacement.

```sh
pg=$(PYTHONPATH=scripts python3 -c 'from check_hardening import PG_IMAGE; print(PG_IMAGE)')
for role in browser database
do
  docker build --network=none --target "$role" --build-arg DATABASE="$pg" \
    --build-arg OBSERVER=healthctl-1-qa:observed-187 --build-arg BROWSER=healthctl-1-qa:browser-187 \
    -f tests/runtime-observe.Dockerfile -t "healthctl-1-qa:observed-$role-197" .
done
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-187 \
  --browser healthctl-1-qa:browser-187 --observe --observe-runtime 197
docker run --rm -i --network=none --pull=never \
  --tmpfs /observations:rw,nosuid,nodev,noexec,size=128m,mode=1777 \
  healthctl-1-qa:observed-browser-197 node - < tests/runtime-blank.cjs
```

The blank control should exit nonzero because it never opens the app. Compare the port totals independently. The separate 22 Playwright checks use the ordinary browser in the same disconnected namespace. Only the five listed browser steps are instrumented. The database and app are sampled through their last checkpoints, excluding final shutdown and separate helper processes. No model, speech runtime, embedding server, actual hospital network or desktop OS was traced. Engineering must identify the unexplained attempts and retest a supported offline browser setup before any full disconnected claim.

## Expanded browser observation

On the [7927407 build](inventory-7927407.json) the disconnected page tests, restart, backup, restoration and printed panels passed. **The separate browser process gate failed.** The following numbers count system calls, including retries. Each port 53 destination matched the resolver in the disposable environment. Each port 443 address matched the IPv6 reachability target in [Chromium's host resolver source](https://raw.githubusercontent.com/chromium/chromium/main/net/dns/host_resolver_manager.cc). That source is the main branch. Address and port alone establish neither the cause in the tested binary nor a protocol or payload. All listed destinations were unreachable. No exception was made for a matching address.

| Browser and run | 22 journeys | New diary | Restart | Restore | Restore restart | Panels |
|---|---|---|---|---|---|---|
| N60 Chromium | Unmeasured | 60 / 6 | 60 / 4 | 72 / 9 | 24 / 3 | 108 / 6 |
| N61 separate headless shell | 0 / 191 | 0 / 2 | 0 / 2 | 0 / 2 | 0 / 2 | 0 / 1 |
| N64 Chromium | 4122 / 215 | 36 / 2 | 24 / 3 | 60 / 7 | 36 / 2 | 72 / 12 |

Each pair shows port 53 / port 443. N64 had two unclassified lines (one process and one unfinished) in the first stage. Its printed functional check also failed, with only a generic error retained. The recorded calls include the partial stage. In addition, N61 had one unclassified process line during the 22 journeys. N59 used blank pages without opening the app. A blank shell without calls was insufficient evidence for accepting a shell with the app.

Repeat the staging commands above with the 203 base images and observation suffix 204. Rebuild both observer layers after changing the counter. Run the following commands separately and keep the failed exit codes. The last command compares another executable from the same staged test image. It gives no desktop qualification.

```sh
python3 -m unittest discover -s tests -p test_runtime_observe.py
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-203 \
  --browser healthctl-1-qa:browser-203 --observe --observe-runtime 204
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-203 \
  --browser healthctl-1-qa:browser-203 --observe --observe-runtime 204 --observe-journeys
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-203 \
  --browser healthctl-1-qa:browser-203 --observe --observe-runtime 204 --observe-journeys --compare-shell
```

## Additional browser engines

Use the existing staged Linux QA browser and the matching, separately pinned test driver. The supplemental driver is never installed into the application or its distribution packages. Build only with the approved test dependencies. The driver has no install scripts enabled. Run the tests separately in disposable loopback-only environments.

```sh
docker build --build-arg QA_BROWSER=healthctl-1-qa:browser-210 \
  -t healthctl-1-qa:browser-engines-210 tests/browser-engines
for engine in firefox webkit
do
  python3 scripts/verify_disconnected.py --core healthctl-1-qa:hospital-b6745c337041-arm64 \
    --browser healthctl-1-qa:browser-engines-210 --record-browser "$engine" || exit 1
done
```

Use `--printed-only` for a separate panel exercise. The 22 original Playwright journeys and PDF coverage retain their own Chromium requirements. The supplemental browser runs the diary script including login, restart, restoration, local assets, cache checks and service limitations, then the separate panel exercise. These are Linux test programs. They establish no macOS Safari, iOS or Windows desktop result. Track process attempts separately using the same observer procedure with the matching browser-engines base image.

N68–69 observed the browser process for the five supplemental steps. Firefox attempted 24 resolver connections despite route isolation. WebKit recorded zero other peers or unclassified attempts in that sample. No extrapolation to native browsers, all journeys or inference.

N67 also ran the following isolated compatibility check. **The functional pass reproduces a safety failure on the earlier software** ([S46](runs.md)). Never use this earlier version for actual recovery of these records.

```sh
python3 scripts/verify_update.py --specialist-upgrade build/v1/artifacts/b6745c33704125a3b54057377c5592463cb0f4de/amd64 \
  --sha256 0830bcc9af03671f407c73c9a24dd81588b7d8c9e008db01a0bfa2ac63caf2f2 \
  --verifier-sha256 32e793343d2b4dd6662a0940bc1143feb72d8b3446988662cf605d979833ad53 \
  --previous-revision 7927407e94adc1aa38feb531bdafa64db6cf7d90 \
  --browser healthctl-1-qa:browser-210 --from-browser healthctl-1-qa:browser-203 --fixture healthctl-1-qa:fixture-210
```

## Reproduce the journal refresh exercises

### Chart research revision · 22 December 2026

For N82–83, use the [83d84c8 files](inventory-83d84c8.json) from the [verified archive exercise](preview.md) and the preceding [9b9bfa3 images](inventory-9b9bfa3.json). Keep the trusted manifest and verifier digests separate. The following two independent runs use a disposable signer and staged browser, fixture and database images. Never install these signatures into a real trust store.

```sh
python3 scripts/verify_update.py build/v1/artifacts/83d84c8477012ad6f1b2c38f9dd3a799858ca2e9/arm64 \
  --sha256 8a1ebe33704bc94e9c5e1a5adf2e65916ea14c53064176f70b1828e87a6ad7e9 \
  --verifier-sha256 4532a2654418ff734f30dc300b0648e534b07e8065a072415c2d27971c722970 \
  --previous-revision 9b9bfa3bbd1fb95a352bf84ab2747ea657948e67 \
  --browser healthctl-1-qa:browser-276 --from-browser healthctl-1-qa:browser-235 \
  --fixture healthctl-1-qa:fixture-276
python3 scripts/verify_update.py build/v1/artifacts/83d84c8477012ad6f1b2c38f9dd3a799858ca2e9/amd64 \
  --sha256 24f85cab2140a530edc8e9f9053c9dff3334baf7561926a67a933c9382a5e05d \
  --verifier-sha256 60bff9665cad75ac6ec5069552800ce3eedc1f4b23f470150010d2cb7b128a70 \
  --previous-revision 9b9bfa3bbd1fb95a352bf84ab2747ea657948e67 \
  --browser healthctl-1-qa:browser-276 --from-browser healthctl-1-qa:browser-235 \
  --fixture healthctl-1-qa:fixture-276
```

Each passed 32 browser checks in groups of ten, twelve and ten. Each verified 30 printed panel regions, zero automatic approvals, a stopped simulated provider, an independent restore and a rollback to the earlier snapshot. The host itself had network access. The application, storage and tests shared a loopback-only namespace for each exercise. This result covers those model-free checks. Process observations are separate. No personal model account or institutional provider was used.

### Earlier refresh

The [9b9bfa3 build](inventory-9b9bfa3.json) uses [8c51083](inventory-8c51083.json) as its immediately preceding lab installation. The two updates require the local archives, each matching platform verifier in the components folder, the previous application, both staged browser images, the matching fixture image and the pinned database image. Check the identity of every input against a trusted record before running. These commands create isolated fictional installations with disposable signatures. Keep the independent assessment restriction on older records.

```sh
python3 scripts/verify_update.py build/v1/artifacts/9b9bfa3bbd1fb95a352bf84ab2747ea657948e67/arm64 \
  --sha256 584a3a9a85ba5a7326eecab0424e78b2a777b542f2f9ec02f57ee6677dc43c96 \
  --verifier-sha256 f11eff374ea0f49ac607c7aa219f10cfa7c8bfde1ea958c2ee3d8a65f56d8f85 \
  --previous-revision 8c5108331e98e1ea50f5415b255c91a6d88e830b \
  --browser healthctl-1-qa:browser-235 --from-browser healthctl-1-qa:browser-225 \
  --fixture healthctl-1-qa:fixture-235
python3 scripts/verify_update.py build/v1/artifacts/9b9bfa3bbd1fb95a352bf84ab2747ea657948e67/amd64 \
  --sha256 7e032c48a5063a076a410e4fd0fdf7327afe06ebb150fd487e01acefa6358b5f \
  --verifier-sha256 a2ccca937d5f01f471bc15d608b724d7b4dfb829516eb6b0c080beabae921201 \
  --previous-revision 8c5108331e98e1ea50f5415b255c91a6d88e830b \
  --browser healthctl-1-qa:browser-235 --from-browser healthctl-1-qa:browser-225 \
  --fixture healthctl-1-qa:fixture-235
```

The supplemental 360-pixel visit runs after the 22 Chromium checks. It creates an explicitly fictional interview in demo mode, verifies the acknowledgment, downloads the history with sources, corrects one answer, and verifies the earlier estimate stays outdated. Several entries can have the same displayed concern. Match the original visit using a temporary digest of its export ID, open the row in the journal, and check the downloaded ID again. The controller keeps that digest in memory only. An action timeout still fails the run even if all connection counters are clean.

After following the observer setup above with the matching browser-engines-235 driver, core observed-235 and runtime counters 236, use the checkout with the extended test driver.

```sh
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-235 \
  --browser healthctl-1-qa:browser-engines-235 --observe --observe-runtime 236 \
  --record-browser webkit
```

Separate the browser process measurements from the 22 regular Chromium journeys. This command monitors the supplemental browser steps. It does not extend the observation to the earlier Chromium checks. See the [dated log](runs.md) for individual failures and repetitions. No model is present in this exercise.

## Browser and local process results · 21 December 2026

On 9b9bfa3, the server and database ran in a loopback-only Linux network namespace. No default routes or published ports. Each 360-pixel check required the same visit ID, corrected words, historical assessment and source mappings after download. The older failures on restart are [N70–71, N73 and N75](runs.md). N76 retested without the process observer. N77–78 include pointer entry and a hover check before using the ordinary click. The driver still uses its original timeouts and no forced clicks.

| Process under observation | First visit | Restart | Restored copy | Restored restart | Printed examples | Result |
|---|---:|---:|---:|---:|---:|---|
| N77 WebKit 26.0 | 0 | 0 | 0 | 0 | 0 | Passed |
| N78 WebKit 26.0 | 0 | 0 | 0 | 0 | 0 | Passed |
| N79 Firefox 141.0 | 14 | 4 | 4 | 4 | 4 | Failed all five connection checks |

Numbers count attempts to reach peers beyond the loopback application. Each of these three runs passed four scripted history checks and 30 printed examples. Each also ran the original 22 Chromium tests outside this browser measurement. Firefox's 30 calls matched the configured resolver. Every attempt was unreachable. No unknown or batched calls were counted at these checkpoints. No unexplained connections were observed from the app or database. The test drivers do not establish qualification of a browser on another platform or a deployed hospital network.

### Blank control

On the matching instrumented browser image, open only `about:blank` in a new browser with no app, user profile or supplied URL. Keep the existing five-second observation interval. Run once for each engine below, then repeat twice. All nine controls should return code 1 because the observer requires a connection to the app even when no other peer is seen. Verify the reported page request count is zero. An execution error, missing counts or any other exit status invalidates the control.

```sh
for engine in webkit firefox chromium
do
  rc=0
  docker run --rm -i --network=none --pull=never --shm-size=512m \
    --tmpfs /observations:rw,nosuid,nodev,noexec,size=128m,mode=1777 \
    -e QA_RECORD_BROWSER="$engine" healthctl-1-qa:observed-browser-236 \
    node - < tests/runtime-blank.cjs || rc=$?
  test "$rc" = 1 || exit 1
done
```

| N80 control | Port 53 per trial | Port 443 per trial | Unknown counts |
|---|---|---|---|
| WebKit 26.0 | 0, 0, 0 | 0, 0, 0 | 0, 0, 0 |
| Firefox 141.0 | 4, 4, 4 | 0, 0, 0 | 1, 0, 0 |
| Chromium 140.0.7339.186 | 12, 12, 12 | 1, 1, 1 | 0, 0, 0 |

Zero page requests in all trials. Every counted attempt to another peer was unreachable. The first Firefox trial had one unclassified process line. Background activity exists without the application. The controls cannot establish the purpose of individual connections, and the durations differ. Do not subtract the control counts from the application runs.

### Full Chromium process check

N81 used Chromium 140.0.7339.186 in the same driver image. The process counter included the complete 22-journey run, including the browser-specific throttling and print checks. The diary test is separate from the extended WebKit and Firefox visits.

```sh
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-235 \
  --browser healthctl-1-qa:browser-engines-235 --observe --observe-runtime 236 \
  --observe-journeys
```

| N81 stage | Port 53 | Port 443 | Unknown trace lines | Connection decision |
|---|---:|---:|---|---|
| 22 journeys | 4,176 | 210 | Two process and two unfinished lines | Failed |
| Diary | 24 | 2 | 0 | Failed |
| Restart | 36 | 2 | One unfinished line | Failed |
| Restored diary | 36 | 2 | 0 | Failed |
| Restored restart | 24 | 1 | 0 | Failed |
| 30 printed examples | 96 | 4 | 0 | Failed |

All 4,613 identified attempts outside the local app were unreachable. No routes or non-loopback packets were reported. No unexplained calls from the app or database. The port numbers do not determine content or purpose. The five unknown trace lines remain unresolved. Although all functional steps passed, the combined command returned 1. Keep the strict network requirement and the unmodified historical controls.

## Standalone search after a correction

22 December 2026 · N84–85 · The two [signed test deliveries](#reproduce-the-journal-refresh-exercises) used the original archives. Process observation uses separate QA layers. On a local staging host use the verified 83d84c8 ARM64 image, the matching browser-276 and fixture-276 as above, the approved Debian counter and the pinned database. For the new process counters use an unused suffix. The application, driver and base image identities remain separate.

```sh
docker build --build-arg CORE=healthctl-1-qa:hospital-83d84c847701-arm64 \
  -f tests/offline-trace.Dockerfile -t healthctl-1-qa:observed-276 .
docker build --build-arg QA_BROWSER=healthctl-1-qa:browser-276 \
  -t healthctl-1-qa:browser-engines-276 tests/browser-engines
pg=$(PYTHONPATH=scripts python3 -c 'from check_hardening import PG_IMAGE; print(PG_IMAGE)')
for role in browser database
do
 docker build --network=none --target "$role" --build-arg DATABASE="$pg" \
    --build-arg OBSERVER=healthctl-1-qa:observed-276 --build-arg BROWSER=healthctl-1-qa:browser-engines-276 \
    -f tests/runtime-observe.Dockerfile -t "healthctl-1-qa:observed-$role-280" .
done
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-276 \
  --browser healthctl-1-qa:browser-engines-276 --observe --observe-runtime 280 \
  --record-browser webkit
```

After correcting the history and downloading the versioned export, open **Medical evidence** in the independent workspace. The question must start empty. Only mode and question may be submitted. Check a supported association and its exact excerpt, then try a symptom in place of the condition. The app must abstain, clear the earlier citation and never attach the visit. The supplemental driver repeats those checks after a restart, a separate restore and another restart. The 22 Chromium tests still run separately. The five WebKit checkpoints include printing.

N84 used the earlier runtime counter suffix 276. The functional checks passed. An unclassified browser process line during the fourth checkpoint failed the observation. All five browser checkpoints recorded zero connections to other peers. The updated diagnostic divides unclassified process messages into four categories while still failing on each. No raw trace, argument or identifier is copied out of the temporary observation directory. Preserve the earlier Firefox and Chromium failures separately.

N86 repeated N84 with suffix 280. Linux WebKit 26.0 completed all four independent questions and 30 printed examples. The five sampled browser runs had 134, 122, 122, 122 and 120 sockets respectively. All five reported zero other peers, zero batches and zero unknown lines. The application and database checks passed. The original unclassified line has no retained payload and remains unexplained. The 22 Chromium tests passed without browser observation on this run. No inference, speech or physical phone.

N87 used the same command with `--record-browser firefox`. Under Linux Firefox 141.0 the functional checks passed. **All five process checks failed.** Four unreachable port 53 attempts per stage matched the configured resolver. During source restart one additional browser line matched the detached-process diagnostic. The line remains unknown. The 20 attempts and this separate line all count against the gate. No non-loopback packets were observed. No unexplained calls appeared in the application or database samples.

N88 used `--observe-journeys` in place of `--record-browser webkit`. Chromium passed the 22 journeys in 2.2 minutes, diary checks, reopens, separate restore and 30 printed examples. This driver did not run the supplemental WebKit and Firefox questions. **All six browser process checks failed.**

| N88 phase | Port 53 | Port 443 | Unknown lines |
|---|---:|---:|---|
| 22 journeys | 3,216 | 110 | One detached-process line and three unfinished |
| Diary | 24 | 1 | One sendmsg and two unfinished |
| Restart | 24 | 1 | One sendmsg |
| Restored diary | 36 | 2 | None |
| Restored restart | 24 | 1 | None |
| Printed | 96 | 5 | One unfinished |

All 3,540 attempts to other peers were unreachable. The 3,420 port 53 targets matched the resolver and 120 port 443 targets matched the address used by the reachability check. The nine unknown lines remain unresolved. Nothing in these counts establishes the purpose or contents of a call. No external route or packet. Application and database samples showed no unexplained calls. Retain the original failures and the separate blank controls.

## Pair each variant with the frozen remote file

The comparison is an offline reader for completed synthetic results. It never contacts a provider or starts a server. Run only the [fixture tests](#development-checks) in development. The following procedure requires **separate approval and full entry through §15**. A match cannot prove the hardware or model that actually served a request. Verify operator records independently.

Use the same frozen fixture bytes for both sides. Obtain the remote file digest, exact source revision, repetition count and each approved manifest digest from the protected exercise record. Set `REMOTE_FILE` to the retained raw API result. `E4_NATIVE`, `E4_PROMPT`, `BIG_NATIVE` and `BIG_PROMPT` are paths to distinct raw outputs. Each PIN variable below is the approved manifest digest for that combination. Omit an entire trial argument when the corresponding result is unavailable. Never supply a result from another slot. Run in a private directory with a fresh output name.

```sh
python3 scripts/compare_qualification.py "$FROZEN_FIXTURE" "$REMOTE_FILE" \
  --revision "$rev" --baseline-sha256 "$HEALTHCTL_M8_BASELINE" --repeat "$REPEATS" \
  --trial medgemma-2-e4b native "$E4_NATIVE_PIN" "$E4_NATIVE" \
  --trial medgemma-2-e4b prompt "$E4_PROMPT_PIN" "$E4_PROMPT" \
  --trial medgemma-2-26b-a4b native "$BIG_NATIVE_PIN" "$BIG_NATIVE" \
  --trial medgemma-2-26b-a4b prompt "$BIG_PROMPT_PIN" "$BIG_PROMPT" \
  --out "$RESULTS/paired-review.json"
```

Read each row by case, arm and trial. A missing observation is null. The software compares task versions, app versions, clinical policy, data, corpus, arm summaries, timing, usage, reported resources and report status. It checks the supplied pins against each result. It cannot verify signatures, effective model settings, peak memory or participant outcomes. Consult each individual analysis for every issue, quote review and missing result. A recorded column can contain failures. An unmeasured or incomplete column, or a review item on either side, returns 1. A mismatched reference, incompatible build, conflicting identity, invalid trial or occupied output returns 2. No exit code authorizes clinical use.

Q08 · 22 December 2026. Rehearsed with invented JSON, including reordered rows, missing arms and mixed versions. No local results. L02 is missing the candidate version and complete task measurements. The new reader rejected it as a reference for 83d84c8. Both variants remain unmeasured.

## Repeat the narrow check in Chromium

N89 · Rebuild the two test layers using the [same procedure](#standalone-search-after-a-correction) and the new suffix 283 in place of 280 for the message diagnostic. Keep the base browser and application images. The command below adds the scripted correction, two research questions and download on the same Chromium executable as the 22 existing journeys. Keep the original N88 exercise separately. The additional diagnostics continue to reject every unknown line.

```sh
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-276 \
  --browser healthctl-1-qa:browser-engines-276 --observe --observe-runtime 283 \
  --record-browser chromium --observe-journeys
```

Linux Chromium 140.0.7339.186 completed the 22 original journeys, four narrow correction and search checks, restore and 30 printed examples. All six browser connection checks failed. Each port 53 attempt matched the configured resolver. Each port 443 attempt matched the earlier reachability address. All 3,776 attempts remained unreachable. No external route, non-loopback packets or unexplained calls in the sampled application and database counters.

| Phase | Port 53 | Port 443 | Unknown lines |
|---|---:|---:|---|
| 22 journeys | 3,204 | 112 | Three unfinished, one sendmsg without a classified destination |
| Diary and correction | 132 | 4 | None |
| Restart | 72 | 2 | None |
| Restored diary | 72 | 4 | None |
| Restored restart | 72 | 2 | None |
| Printed | 96 | 4 | None |

The measurements cannot determine which application action, browser service or test driver led to each connection. The additional tasks change the workload. Do not compare attempt counts as rates or accept an earlier failure based on a later sample.

## Disconnected display checks

22 December 2026 · N90–95 · [16fa4a1](inventory-16fa4a1.json) with [83d84c8](inventory-83d84c8.json) as the earlier installation. All examples use fictional data. Stage the dependencies on an approved build host first. Use a private POSIX checkout with Docker, Git, Python 3.11+, Go, the [retained files and trusted checksums](preview.md#check-one-full-experimental-build) and previously verified Linux images loaded locally. Use the pinned PostgreSQL image from `scripts/check_hardening.py`. Keep the old browser driver built with `tests/browser.Dockerfile` at 83d84c8 as `healthctl-1-qa:browser-276`. Use the source tree at 16fa4a1 for the two new test images.

```sh
docker build -t healthctl-1-qa:browser-292 -f tests/browser.Dockerfile .
docker build -t healthctl-1-qa:fixture-292 -f tests/fixture.Dockerfile .
```

Use the following commands separately from the repository root containing the original archives. The verifier stages its own temporary signing key for each check. Never trust this key for a production update.

```sh
python3 scripts/verify_update.py build/v1/artifacts/16fa4a1e4e197e711142ac0579440b20a18e3672/arm64 \
  --sha256 6de54e6cf866803b868b257822cfcdf527066cec0bbf1c7a97bf9fa2b5b302fc \
  --verifier-sha256 8bb2d18642210031d4d906903b6d7e71813fff9aa539b98bc357d39c8ca35642 \
  --previous-revision 83d84c8477012ad6f1b2c38f9dd3a799858ca2e9 \
  --browser healthctl-1-qa:browser-292 --from-browser healthctl-1-qa:browser-276 \
  --fixture healthctl-1-qa:fixture-292
python3 scripts/verify_update.py build/v1/artifacts/16fa4a1e4e197e711142ac0579440b20a18e3672/amd64 \
  --sha256 bc625fe63c62b6416654fbb13dc13a5f93aed35d65f401dccbe14a5c7fc1b5e5 \
  --verifier-sha256 9691b143ce640e3605f549965d03800c9c03504ca72670beb5a2f07385091134 \
  --previous-revision 83d84c8477012ad6f1b2c38f9dd3a799858ca2e9 \
  --browser healthctl-1-qa:browser-292 --from-browser healthctl-1-qa:browser-276 \
  --fixture healthctl-1-qa:fixture-292
```

Both runs passed. The 32 browser checks per architecture include ten on the earlier build, twelve after replacement and ten with the fictional provider. Each refused replay and an equal-length notice change. Each preserved the chosen destination during a provider outage, restarted, restored the newer journal in fresh isolation and recovered the earlier journal with its own image. Each checked 30 unique printed panels with no automatic acceptances. The isolated installations had no external IPv4 or IPv6 routes or non-loopback traffic. AMD64 was emulated. Neither run exercised model inference.

### Check the processes separately

The next steps use additional QA layers on the verified ARM64 archive. They do not change the shipped archive. On the staging host with the approved test dependencies, run the following from the 16fa4a1 tree.

```sh
set -eu
docker build --build-arg CORE=healthctl-1-qa:hospital-16fa4a1e4e19-arm64 -f tests/offline-trace.Dockerfile -t healthctl-1-qa:observed-291 .
docker build --build-arg QA_BROWSER=healthctl-1-qa:browser-292 -t healthctl-1-qa:browser-engines-291 tests/browser-engines
pg=$(PYTHONPATH=scripts python3 -c 'from check_hardening import PG_IMAGE; print(PG_IMAGE)')
for role in browser database
do
 docker build --network=none --target "$role" --build-arg DATABASE="$pg" \
    --build-arg OBSERVER=healthctl-1-qa:observed-291 --build-arg BROWSER=healthctl-1-qa:browser-engines-291 \
    -f tests/runtime-observe.Dockerfile -t "healthctl-1-qa:observed-$role-291" .
done
docker image inspect --format '{{.Id}}' healthctl-1-qa:observed-291 healthctl-1-qa:browser-engines-291 healthctl-1-qa:observed-browser-291 healthctl-1-qa:observed-database-291
```

Use three separate runs, keep each exit status and save combined stdout and stderr in **new, private files**. The browser driver starts with external networking unavailable. A failed observation stops that run and must be retained. Do not skip a later engine because a previous run failed.

```sh
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-291 \
  --browser healthctl-1-qa:browser-engines-291 --observe --observe-runtime 291 \
  --record-browser chromium --observe-journeys
```

```sh
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-291 \
  --browser healthctl-1-qa:browser-engines-291 --observe --observe-runtime 291 \
  --record-browser webkit
```

```sh
python3 scripts/verify_disconnected.py --core healthctl-1-qa:observed-291 \
  --browser healthctl-1-qa:browser-engines-291 --observe --observe-runtime 291 \
  --record-browser firefox
```

Use the updated reporting script in the working checkout with the three local files, adjusting the log paths. It reads only completed synthetic observation runs and writes an unused file. Keep private logs on the originating host. No routes, record text, screenshots or raw process output belong in the combined result.

```sh
python3 scripts/disconnected_report.py \
  --chromium build/v1/observe-chromium-291.log \
  --webkit build/v1/observe-webkit-291.log \
  --firefox build/v1/observe-firefox-291.log \
  --out build/v1/observations-291.json
```

Exit 2 means incomplete inputs, unlike image sets, unreadable files or an occupied destination. Exit 1 means the observations include failures. A zero exit covers only the processes sampled in those exercises. This report checks consistency. It cannot authenticate a log or establish the behavior of a different binary, personal browser, clinic network, actual speech engine or either MedGemma variant.

### Results on 16fa4a1

[Counter file](observations-291.json) · The original connection tests remain failed if other destinations or unclassified records appear, including unreachable attempts. No non-loopback traffic was observed. Each run completed the 22 Chromium desktop and mobile checks, the four additional corrections with independent questions and the 30 panels. Only N92 instrumented the 22 main journeys. All three sampled the app and database at five checkpoints. There were no unexplained calls in those samples.

| Observation | Main journeys | Initial | Restart | Restore | New restart | Printed | Unclassified | Result |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| N92 Chromium 140.0.7339.186 | 3,606 | 136 | 75 | 75 | 63 | 101 | 7 | Failed |
| N93 WebKit 26.0 | Separate Chromium run | 0 | 0 | 0 | 0 | 0 | 0 | Sample passed |
| N94 Firefox 141.0 | Separate Chromium run | 4 | 4 | 4 | 4 | 4 | 2 | Failed |

The first six counts measure attempts to reach other destinations. All returned unreachable. In N92, 3,912 matched the configured resolver and 144 matched the IPv6 probe destination. Six unfinished records and one detached process line remain unclassified. In N94, all 20 matched the resolver and two detached process lines remain unclassified. These counts distinguish blocked attempts from successful transmissions. They do not show what would happen on a connected network. N95 preserved both failures. See the [prior browser results](#standalone-search-after-a-correction) including N84.
