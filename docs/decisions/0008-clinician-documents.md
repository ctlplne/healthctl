# Authored documents stay outside the reported history

Local implementation decision, 2026-12-21. Extends 0007.

Only an assigned clinician can create a draft for a confirmed visit. Keep encrypted snapshots of the template sentences, sources, warnings and separate attributed edits, each bound to author, encounter and revision. Derive currentness from the current revision under lock. Approval applies to the document alone. A stale document cannot be approved or rendered as current. A user correction never overwrites a draft. Follow encounter deletion and key rotation.
