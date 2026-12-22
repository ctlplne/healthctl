# Separate household histories

Local implementation decision, 2026-12-21. Extends 0006 and 0007.

The single installation owner retains recovery. Reuse the owner-scoped storage boundary for each authorized adult profile. No implicit transfer, relationship-based grant or merge. Rotate the authenticated session on a scope change to prevent a stale tab writing to a different profile. Separate profile deletion removes its records and derived data. The existing owner remains in the original scope after migration.
