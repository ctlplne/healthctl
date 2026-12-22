# Refuse incompatible schema history before migration

21 December 2026 · ARCH-05 and OPS-05. Extends the [rollback scope check](0017-rollback-scope.md).

The application has a single ordered sequence of transactional database migrations. A future or divergent installation might have extra tables, permissions or invalidation rules this version cannot enforce. Checking only that every known file was applied would accept an unfamiliar future database.

Validate the complete ordered list of recorded file names against the beginning of the embedded migration list before applying anything. Reject unknown entries, renames and missing intermediate migrations. Valid prefixes, including a fresh database, can continue. Repeat the same check in the read-only staged rollback inspection. Never renumber or auto-repair recorded names. Do not report their contents to a user. Names alone do not prove schema integrity or source authenticity.

On refusal, stop, retain all copies and verify the exact software and backup pair. Use the supported later program for a newer database or isolated recovery with an intact snapshot for inconsistent history. Do not edit the migration list manually. Warn desktop users before changing builds. Keep all earlier copies closed when the specialist status is uncertain. Previously released programs cannot be retrofitted by changing this checkout.
