# Keep specialist histories closed during recovery

21 December 2026 · ARCH-05, SAFE-03, OPS-05. Extends [0015](0015-interview-scope.md).

In [N67 and S46](../v1/runs.md) the isolated older program treated an earlier assessment as current after restoration even with both environment options cleared. Earlier permissions travel with the encrypted records. Clearing settings is insufficient.

Prevent an automatic return to an earlier program if the snapshot has a stored specialist permission, even on a currently unrestricted adult record. A later correction might depend on that permission. Require a read-only check of every encounter in the separately restored staging database using the replacement program and the installation key. Never migrate the staged schema in the check, print record values, accept an incomplete scan, change a record or fall back to an earlier checker. Preserve the retained program check as a separate gate. Record the successful check before switching and disallow unaudited resumption after a switch. Keep failed staging isolated. Leave original data, sealed snapshots and keys intact.

Use isolated forward recovery with a supported program when refused or uncertain. Older helpers, manual swaps, native directories and external recovery procedures can bypass tooling. Never reopen those copies with pre-fix software. Keep access closed and retain the original data until the history-only restriction and warnings are verified. Downgrade tests with known unsafe earlier software must use fictional data with networking disabled.
