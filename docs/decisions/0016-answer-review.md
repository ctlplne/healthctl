# A local request to review one answer

21 December 2026 · CLN-01. Extends the [visit access rules](README.md) and the [separate disclosure decision](0013-practice-brief.md).

The assigned clinician can ask the person using the current visit to check one of their own confirmed answers. A free-text message could introduce unreviewed advice or expose a private note. Use a fixed question about the already visible answer. Do not send anything externally or to a model. There is no assurance the other person will see the request. Never depend on it for an urgent concern.

The clinician previews one active concern, background entry or interview reply and explicitly approves an in-app request. Only the current visit user can record that it reads correctly or that they would like to discuss it in person. A separate correction uses the existing history editor, warning screen and reconfirmation process. Neither requesting nor replying changes the history, adds a fact, confirms a revision, discloses a clinician note or counts as a clinical review. Restrict to supported interviews. Keep warnings and ordinary corrections accessible independently.

Migration 040 starts empty. Keep at most one current request per visit. Bind a change to an observed version, active invitation, account assignment, consent, encounter, revision and authenticated session. Keep only opaque references and keyed comparisons, no clinical text or new bearer links. Authorize each read and write. Record fixed audit events atomically. Reject stale submissions and recover a lost reply by reading the current request without sending it again. Never replace a pending question silently.

A change to the encounter, assignment, link, registration or consent retires the request. Revocation, expiry, restoration, deletion and offboarding must stop further use. Reassigning back to the earlier person must not reopen the question. Keep clarification out of model inputs, visit documents, shared briefs, personal journals and exports. A downgraded program cannot read this workflow. Restore its own snapshot and repeat the review with the appropriate people.
