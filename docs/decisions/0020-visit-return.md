# Returning a clinic device and reopening a visit

22 December 2026 · Extends [0007](0007-clinic-mode.md) and [0010](0010-workspaces.md).

A shared tablet could display a saved history after the person was told to return the device. Reopening a visit could report the installation's newer default model. A second intake with different answers could receive the first history as if the new answers were saved. These behaviors do not meet the handoff, consent and reliable submission requirements.

## Decision

- A visit user can sign out before starting, while answering or after confirmation. Explain which edits remain unsaved before leaving. Conceal the history during sign-out and on failure. Use the existing server logout and verify the browser has no active session before showing a successful return. Never sign out a replacement account from a stale tab. If the reply is lost, check the current session before retrying. Keep the device private until the outcome is known.
- Check the current session passively without renewing idle expiry. Hide stale tabs when the session ends or changes and recheck on return to a tab. An unavailable check cannot certify that the device is signed out. Do not persist record or invitation data in the browser. Close private tabs after handoff. Other browsers and the original invitation retain their existing scope and expiry. Staff can still revoke or replace a link.
- For an existing intake, read the provider from the saved encounter. Report the saved consent version. If the notice cannot be reproduced exactly, withhold its wording. Never backfill missing consent or change a saved destination. A new intake still checks the current provider and notice.
- Compare an intake retry with the original submission receipt, including the consent, emergency response and reporter. An identical repeat with a fresh submission ID may reopen the same history. Refuse a different intake or an unverifiable receipt. Keep explicit corrections available through the saved history. Never start more model work on a replay.

## Migration and recovery

No schema changes. Preserve historical receipt keys, field order, links, encrypted history, brief grants and audit entries. Test existing visits with the old receipt format and missing metadata. Update all replicas together, close previously open tabs and reissue any exposed invitations. Keep older builds isolated during rollback. A browser cannot recall earlier downloads, screenshots or a copied link.
