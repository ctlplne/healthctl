# Workspace and assignment checks

Local implementation decision, 2026-12-21. Extends 0007.

Keep owner ID 1 for the original installation. A scope row has no usable login password. Reserve ID 2 for a separate rehearsal with a fixed demo provider and allowlisted operations. Entering rehearsal exchanges the owner session. Leaving requires a new sign-in. Never promote fictional data. A reset deletes only rehearsal data. Staff identities are bound to one scope. Keep clinic visits out of the personal journal and reject cross-scope links, copies and direct object reads.

Pre-existing clinician accounts gain no new right to old visits. Require assignment before reading one. For a new visit a single eligible clinician can serve as the assigned solo clinician. Where there are several the desk must choose. Keep the owner responsible for account administration and recovery. Link issue, replacement and revocation serialize on the visit with session creation. A visit owns one history, created with its consent in the same transaction. Terminating clinic access must leave personal recovery intact.
