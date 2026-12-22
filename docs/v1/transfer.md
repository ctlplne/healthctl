# Share one personal history for a consultation

Experimental beta · 21 December 2026 · fictional records only

Use this when the journal owner also has a visit on the **same** practice installation. A practice on another port with its own database is a different installation. There is no cross-site transfer. Only the main journal owner can use this path. The owner account also administers the installation. Never give someone the owner password for a visit.

The practice needs migration 034, an active visit link with recorded consent and an assigned clinician. Each history must be independently confirmed. Neither can be a demo or evaluation case. Keep household records separate. For a fictional exercise use the isolated [automated walkthrough](#verify-locally), which provides two synthetic histories through a test endpoint. The account-free demo cannot be shared.

## Visit user

1. On your own device, open the private invitation. Check the practice, notice and assignment. Complete the visit and confirm your history.
2. Open **Request a summary from my personal journal**. Check that this is your own history. Select **Create private reference** and check the assigned clinician. Keep this window signed in. A new reference replaces any previous handoff for the visit.
3. Enter the reference privately in your own journal using a separate browser profile. Keep it out of chat, support requests, URLs and screenshots. Closing the panel clears the displayed reference. It does not revoke it.

## Journal owner

1. Open the original confirmed personal visit. Under **Report**, choose **Share a personal summary with my practice**. Enter the exact registered name and reference. Select **Preview personal summary**.
2. Verify who the visit is for, who will read it, any identifiers and every line of the preview. The view can include sensitive wording, warning excerpts, earlier history, third-party statements, dates and reviewed results. Original files, unconfirmed findings and generated topics stay out. Use **Discard preview** if anything is wrong. Use **Withdraw handoff** on the visit to end an outstanding request.
3. Approve one read only if you intend to disclose the whole preview. Stay signed in on both devices. The time limit starts when the reference is issued. You can withdraw a granted read from either side before it opens. If a reply was lost, withdraw before starting again.

## Assigned clinician

After confirming the person and purpose independently, open the assigned history. Choose **Open a personal summary for this consultation**. Acknowledge the single read. Check the warnings, unresolved questions, source and confirmation status against the person and their originals. [Example at 360 px](screens/personal-consultation.png).

The view closes after two minutes, when hidden or on dismissal. It has no print, export, model or automatic draft route. Reading consumes the permission even if the connection fails. No system can recall information that someone has seen or copied. The original records stay separate.

## If access fails

Migration 036 ends existing permissions. Take a fresh preview after upgrading. Switching profiles also closes a pending share and invalidates its preview, including after returning to the same journal.

Check that both histories are confirmed, the link and sessions are current, and the assignment and registered name are correct. Authenticate again if prompted. An unavailable handoff gives no indication of other records. Edits, reassignment, recovery, key rotation, sign-out, timeout, withdrawal, a first read or ten minutes from issue can end access. Start with a new reference and a new preview. Continue with the original practice history if sharing is unavailable.

## Verify locally

Run from the repository root with Go, Docker Compose, Python and the approved QA dependencies. The browsers use separate contexts with synthetic data. The upgrade drill requires the locally retained model-free beta 7 image and staging described in the [verification log](runs.md). It does not log the reference.

```sh
python3 scripts/test_postgres.py 'TestConsultationBrief|TestConsultationSummary|TestRestoreReviewPostgres'
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19744 python3 scripts/verify.py handoff
HEALTHCTL_MODEL_FREE=1 python3 scripts/verify_release.py --study-pair --baseline-image healthctl-v1-beta7:core --out build/v1/transfer-restore.json
```

See the [decision](../decisions/0013-practice-brief.md) for the boundary. Use matching backup software after migration. Old scripts that omit sessions but include live permissions can produce unusable snapshots. Verify an isolated restore before any update. The exercise has no approval for real records.
