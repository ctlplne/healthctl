# Identify and withdraw clinical content · 21 December 2026

Use this procedure with fictional histories. The review tool cannot authorize clinical deployment. A named clinical lead must judge the content, wording, sources, rights, populations and intended use, including the [open failures](safety.md). An independent owner must verify the site and software separately. All 30 shipped files are still in development.

## Identify a build and the affected histories

Open the installation checks, find **Clinical review** and compare its full reference with the [review sheet](../clinical-content.md), [form](../clinical-review-form.md) and the local inventory below. Also compare the application revision. Two binaries can contain identical content while executing different code.

From the matching private source checkout, use a new private directory on a protected volume. The commands below only read compiled content and local exports. They need Go 1.26 and the project's dependencies. A local file digest identifies bytes. Verify the release, signature, chain of custody and prior inventory through an independent trusted channel.

```sh
umask 077
review_dir=$(mktemp -d)
git rev-parse HEAD > "$review_dir/revision"
go run ./cmd/contentreview status
go run ./cmd/contentreview inventory > "$review_dir/edition.json"
go run ./cmd/contentreview compare "$review_dir/edition.json"
```

Preserve that directory and the exact executable with the signed decision record. From a new checkout, compare the old inventory against the new executable. Use the authorized download from one fictional visit at a time. Set HISTORY to an absolute path on the same protected volume.

```sh
go run ./cmd/contentreview compare "$review_dir/edition.json"
go run ./cmd/contentreview affected "$review_dir/edition.json" "${HISTORY:?Select the local JSON history export}"
```

- **Compare** lists old and new entries for changed content, review, scope, additions and removals. A policy change includes every entry. File hashes include review metadata and whitespace. Content hashes omit the review block and canonicalize JSON keys.
- **Affected** counts warnings and assessments by their original edition, including inactive and older items. Read `unverified` as requiring manual review. Review other editions separately because they may share a rule. Counts do not identify which individual rule fired or prove a history is safe. Output omits history text, paths and names. Supply only regular local files up to 1 MiB for inventories and 32 MiB for exports. No import or server upload occurs.
- In an exported history, `runningContent` describes the software at export. Each new warning and assessment has its own `contentEdition` and policy. Earlier decisions can lack an edition. The report shows a short reference on [desktop](screens/content-edition-desktop.png) and [mobile](screens/content-edition-mobile.png). Use the full digest in the JSON to compare. “Current” describes the confirmed history revision. It conveys no clinical endorsement. Preserve earlier alerts even after withdrawal.

## Preserve a decision

Do not fill in a decision from a software exercise. The clinical lead signs a separate copy of the form with exact site, function, users, population, locale, revision, expiry, source rights, evidence and change triggers. Retain scope restrictions, dissent, superseded forms and withdrawal reasons. Declines and conditional decisions stay in development. Keep personal reviewer information under the site's access policy. A reviewer name and date entered into source become part of subsequent builds. Obtain approval for that disclosure first.

The maintainer verifies the scope and signature independently, checks the file and full content digest against the form and uses an exclusive, clean review checkout. The command records a reference to the decision, without validating who signed it. Only after approval, set FILE to the relative inventory path, DIGEST to its full content digest, FORM to the protected signed record, REVIEWER to the permitted name and registration and DAY to the review date in YYYY-MM-DD. Store each original in a separate file. The existing history directory must be private to the operator.

```sh
go run ./cmd/contentreview sign -file "${FILE:?}" -digest "${DIGEST:?}" \
  -decision "${FORM:?}" -history "${review_dir:?}" -reviewer "${REVIEWER:?}" -date "${DAY:?}"
```

Each decision saves the previous and proposed file bytes, prior edition, decision reference and time in a separate private file before replacing the source. Verify the resulting content and preserve a new inventory separately. An interruption may leave a proposed change without replacement. Compare the actual file digest before retrying. Archive these records with access and retention controls outside the repository. No signed record alone can lift the real-care block.

## Withdraw or recover

1. Stop distribution and affected workflows. Preserve access to authorized history and exports. Keep existing warnings visible and take affected routing out of service. Collect the exact installed and superseded inventories. Review all matching or unknown versions, including paper, handoffs and copies already delivered. Use the site's authorized incident process.
2. Obtain the accountable lead's withdrawal record. From the exact last reviewed source, before editing a reviewed file, identify that row and set WITHDRAWAL to the new protected record. Preserve the original. For an unreviewed file, quarantine the affected build directly. The command below only withdraws a recorded file review.
3. Bump applicable policy and content versions, update the policy log and regenerate both documents. Review every affected approval. Verify data compatibility, run the [release checks](decision.md#verification-and-limits), test restoration and stage a corrected build in isolation. Compare inventories again.
4. Revert only to a verified, unaffected build with a matching snapshot using the [recovery procedure](site.md). Reconcile subsequent writes, deletions and revoked access. A withdrawal stays in effect across restore. Do not reopen without new clinical, site and release decisions. This is a source and deployment procedure. It cannot remotely disable an already distributed binary.

```sh
go run ./cmd/contentreview unsign -file "${FILE:?}" -digest "${DIGEST:?}" \
  -decision "${WITHDRAWAL:?}" -history "${review_dir:?}"
UPDATE_REVIEW_SHEET=1 go test -count=1 ./internal/clinical -run '^TestReviewSheet$'
go test -race -count=1 ./cmd/contentreview
go test -race -count=1 ./internal/clinical -run 'TestContentEdition|TestReview'
```
