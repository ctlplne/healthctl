# Delegating a clinic · engineering preview · 2026-12-21

Use fictional data only. These are explicit installation-wide privileges. Department labels alone cannot limit their scope. Do not grant a role where the intended department is narrower than its capabilities.

## Before upgrading

Review [open rechecks and individual handoffs](follow-up.md) with each author before disengaging staff. Migration 033 preserves pre-existing privacy. A recipient requires explicit nomination and independent visit assignment. An administrator cannot assume a clinician's task.

Inventory every account and assigned clinician with the owner. Announce a pause in intake. Retain a verified backup and the old application. Have users save work. Migration 027 adds three choices and extends the audit vocabulary for future entries. No existing account gains a role. Migration 028 **expires existing visit links and ends visit sessions**. Earlier records cannot reliably identify the most recent issuer. The visit and its saved answers remain. Reissue a link only after checking the intended recipient. Expect the old QR and browser session to fail. Make sure no pending model operation was silently repeated. Restore the old database and application together for rollback, then reconcile deletions, account changes and invitations before use.

## Owner procedure

Enable clinic mode for a separate synthetic deployment. In Clinic, find Staff and clinician accounts. Provision separate sign-ins. If organization login is required, use the [directory](identity.md) and map one exact group to one role and department. Local clinic passwords cannot override organization login. Keep the owner recovery procedure under separate custody. A new owner should rehearse recovery and review the account list, assignments, logs, site policies, keys and deletion ledger on an isolated restore before succession.

| Choice | Directory role | What to check |
|---|---|---|
| Account administrator | operator | Check installation and download aggregate operations. Without directory login, create or remove local front desk and measurements accounts only. Verify both privileges are appropriate. |
| Auditor | auditor | Review the last 500 access events and [verify and export the monitoring file](audit.md). Keep identifiers and checkpoints protected. |
| Clinical lead | clinical_lead | Inspect institutionally scoped versions under Clinic evidence review. Enter a reason, activate a staged version or withdraw an active version. The server checks the exact hash and rights. Ask the owner to resolve replacement across audiences or rollback. |

An owner stages a pack with clinic audience under Model settings and confirms local rights. The clinical lead cannot upload a pack, approve personal content, change warning rules, approve a clinical document or access a visit history. Library availability has no effect on clinical validation. The owner retains existing evidence management privileges. Sites requiring two-person approval or department-level evidence isolation cannot rely on this preview.

Remove the account as owner or disable the directory identity. Check that its active sessions end, its most recent invitations and visit sessions close and another issuer's replacement continues working. Outstanding links can also be revoked directly. Reassign open visits deliberately. Check previous personal and clinic access, use the privacy register for incidents and record ownership changes outside the installation. No messages are sent.

## Verification

```sh
python3 scripts/test_postgres.py 'Test(Delegation|VisitLink|EvaluationReset|Directory|WorkspaceBoundaries|ScopedLibrary|AuditIntegrity|Operations|ClinicRoles)Postgres'
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19744 python3 scripts/verify.py rehearsal
```

See the [run log](runs.md). A successful exercise does not validate an organization's sign-in service or a real deployment.

## One-time emergency cover · migration 031

Migration 036 revokes outstanding unread cover. A switch of profile by the issuing owner closes the grant. Return to the main journal and obtain fresh authorization before reissuing it.

This is a synthetic exercise for a staffed installation. Review the new visit notice with the deployment owner and clinical lead before considering any real use. This route cannot substitute for emergency services or clinical escalation. It does not apply to household profiles, personal records or isolated rehearsal accounts.

1. Use distinct owner, assigned clinician, covering clinician and auditor accounts. The two clinicians must be available in the same department. Confirm a fictional history. Unconfirmed histories are ineligible.
2. In the owner's day list, open **Emergency read** beside that visit, choose a named recipient and reason, verify authority and allow one read. In **Emergency access** verify the visit reference with the recipient via an approved channel. Leave the owner signed in. To withdraw an unused grant select **Revoke emergency read**.
3. In the covering clinician account open **Emergency access**, compare the visit reference and choose **Open once**. This requires recent authentication. Only the confirmed summary appears. Check identity, source quotations, attribution, warnings and gaps. Neither this grant nor its identifier opens the full history, other records, draft, attachment, export or assignment. The view clears after two minutes, when hidden or when closed. This cannot recall information someone has already seen or copied.
4. The grant expires after 15 minutes. A read consumes it, even if the connection then fails. Verify the audit event before deciding whether another read is justified. An owner logout, recovery that clears sessions, change to the assigned clinician or encounter revision, or removal of the recipient also prevents a later read. A changed record requires fresh review.
5. An auditor compares the access log and the event under **Emergency access**. Record acceptance or escalation after closure, read or expiry. Escalate separately through the site's incident procedure. The app sends no messages. Pre-position an auditor and agree on a review deadline. Preserve the reviewed audit checkpoint before retirement or deletion. Deleting the source removes its queue entry.

This procedure requires an available owner and a separate covering clinician. It does not establish authorization under local law, a clinician response time or an independently tested incident workflow.

Migration 032 closes open grants from 031. Use a new backup from 032 or later. Never restore 031 archives containing unexpired grants over an existing installation. The session table is intentionally absent from portable archives. Grant history retains an independent, non-authenticating reference. A new login cannot revive access on the restored installation. W08 exercises this with an open grant.

## Administrator succession

Keep installation custody separate from day-to-day account administration. The account administrator can see aggregate operations and manage certain staff accounts. That role does not own the installation or journal. Never reuse an individual's account. Record the responsible people, approved transfer time, affected installation and role, dated changes, retained recovery material and witnesses in the site's protected register. Do not include clinical content or credentials in the register.

1. The deployment owner and privacy lead verify authority and scope. Plan for an absent predecessor. Name a new operator and a separate custodian of the recovery kit. Inventory pending invitations, rechecks, connector secrets, keys, local backups and any restored copies. Preserve the original installation and an isolated verified snapshot.
2. For local accounts, sign in as the owner and create a distinct account with **Account administrator**. For a directory use the appropriate group, department and MFA procedure. Sign in separately. Confirm aggregate operations and the permitted staff roster. Verify that clinical history, private diary, appointment list and audit export remain unavailable.
3. Remove the old local account as owner or deactivate the directory account. Check the old session has ended. Record the account removal, time and affected snapshot in the separate deletion and access-change register. Verify the new operator can still work. Review outstanding grants and assignments separately. A directory change cannot revoke an exported file.
4. Restore the snapshot on an isolated host. Keep ingress closed. A prior account can reappear in the restored roster. Confirm login remains unavailable. Reapply every intervening removal **before** finishing recovery. Never reopen if the register is unavailable or a removal cannot be reproduced. Check new credentials and scope after recovery. Compare the audit history with a separately stored checkpoint. Reauthorize replacement connectors individually.
5. Where installation custody also changes, restrict host access first. Review legal authority over the entire installation including any personal journal. Do not transfer a private journal with an administrative role. If authority is incomplete, leave it sealed and provision a separate clean installation. The authorized custodian rehearses [offline password recovery and key rotation](../operations.md) on a separate copy, replaces host and service credentials, records who controls earlier keys and backups and verifies that old sessions and permissions fail. Keep the old keys protected for as long as approved backups need them. Update the incident contacts and confirm that the successor can restore without the predecessor.

[R11–13](runs.md) tested the local operator replacement and isolated restore with fictional accounts, including a departure after backup. The harness also changed the installation key and recovered the owner. It did not test human possession of recovery material, a real directory, loss of the host or authorization over a real journal.
