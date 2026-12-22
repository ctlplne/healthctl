# Comparing reports and recording a local recheck

Use only fictional records during evaluation. An original observation, a clinician's plan and a dated outcome remain separate.

- In the personal timeline, compare reviewed results for the active profile. Only confirmed, current, self-owned rows with supported sources are eligible. Check the original collection date, units, range and printed flag. Switch between date and flagged rows first. Different units stay separate. Missing dates stay unknown. The proposed aliases in report-aliases.json are disabled pending the clinical review procedure. No conversion or medical conclusion is implied.
- In a clinic, open an assigned visit and choose **Compare assigned results**. This compares accepted test-lab results for the same registration across visits still assigned to you. A correction replaces the earlier order in the comparison. Inspect prior versions in their original visits. Similar names do not join records. See the [fictional example](screens/lab-comparison.png).
- In a confirmed visit open **Local rechecks for this visit**. Enter the task and a date, review the information and approve. Use **My assigned rechecks** to find due and upcoming items. To record an outcome, open the visit, review the task, enter the actual date and confirm completion or cancellation. [Example](screens/local-recheck.png). Dates use UTC. No intervals, bookings or reminders are generated.
- Refresh after a conflict. A changed history, measurement or lab result makes an open task outdated. Cancel it explicitly and review the new source before scheduling a replacement. Each change is a new encrypted entry with the author, revisions and time. Rechecks stay out of the person's brief, history and drafts. Review pending obligations before reassignment, removal or deletion.

## Handing off one task · migration 033

**If a save reply is lost**, keep this visit open. Choose **Check saved change**. See the [saved handoff on a narrow screen](screens/recheck-receipt.png). This reads the original author’s receipt and the current list without repeating the change. A saved change can already have a newer outcome. Verify what is current before acting. If no receipt appears, wait and refresh the list. Check the person, wording, due date and assignment before a deliberate retry. An unchanged retry after a missing receipt reuses the original identifier. You must review and approve again. Closing the visit or reloading the page loses the temporary form. In that case reconcile the saved entries before entering anything again. A colleague cannot check your receipt even if they can see a shared instruction.

1. When creating the task, leave **Keep private** selected unless a handoff is authorized. Only the assigned clinician can see the list of possible recipients for that visit. It contains the display name and account number of each eligible colleague in the department. Check both before selecting. The colleague will see the task, person’s name, due date, history revision and author reference when assigned. Other tasks and private notes stay separate. Confirm the handoff and approve the change. To change a current task while still assigned, choose **Change handoff**. Check the task, due date and current recipient. Choose a different eligible recipient or end the handoff. Confirm any new sharing, approve the change and select **Save handoff change**. [Example](screens/change-handoff.png). The old instruction closes as replaced and a new task keeps its wording and due date. An interrupted request may already have committed. Check the receipt and the one open task before retrying. A changed source still requires cancellation and a new clinical review. A recipient cannot forward the task.
2. The owner must independently reassign the **visit**. Naming a colleague does not grant access to the visit. Review what else reassignment will disclose, other open tasks and invitations first. Assignment to an unrelated colleague hides the task from both parties. Reassignment to the named clinician later can reopen an outstanding handoff. A department change, recipient suspension or account removal ends that nomination.
3. The new clinician opens **My assigned rechecks**, checks the current sources and explicitly accepts responsibility before recording the outcome. [Phone example](screens/recheck-handoff.png). The named clinician authors that outcome. Once recorded, the original task leaves the open queue. The original author cannot inspect a colleague's private outcome, including after reassignment back. Arrange separate authorized communication when needed.
4. Under **Readiness and operations**, check the number of open tasks without an eligible assignee. This count excludes the fictional workspace. Reconcile it with the clinicians' queues before changing staff. The count cannot identify a person or prove completion. If a private author has left, arrange a separate review and track obligations outside this feature. Emergency access cannot assume a task.

## Review an assignment

The owner can change either role under **Visits for the day**. Check the date, registration and person first. Choose **Assignment** for the clinician, or open **Measurement assignment** to select someone to enter measurements. A proposed change shows the current and proposed names and account numbers. Check the account number even when two names match. [Phone example](screens/assignment-reviewed.png) and [earlier view](screens/assignment-review.png).

**Cancel change** leaves access as it was. To continue, agree the handoff separately and choose **Save clinician assignment** or **Save measurement assignment**. Choosing **Unassigned** ends that assignment. A clinician can read the assigned history. Measurement access alone does not grant this right. The owner cannot read the private task details. Confirm rechecks directly with the clinicians.

If confirmation is missing, reload the day and check both roles before taking another action. After another assignment, department reset or a restore, reopen the day list and review the current accounts. A form left open across an upgrade may also need a full page reload. An earlier response does not establish current access.

## Before an account leaves

In **Staff and clinician accounts**, the owner can select **Review departure**. Verify the name and account number in the [review panel](screens/departure.png). The visit count covers all assignments. Open rechecks count the clinician’s unresolved instructions across the workspace, including visits assigned elsewhere. A named recipient may need a separate visit assignment. Incoming handoffs to the departing account will lose their recipient. The panel cannot show names from visits, due dates or task wording.

Ask the author to reconcile outstanding obligations while still assigned. Confirm handoffs directly with each receiving clinician and refresh the review after changes. If a clinician loses access early, the owner cannot assume their private tasks. Use a separate authorized continuity review. **Remove** is available independently. Never delay urgent removal. A directory-managed site must also revoke access in its own identity system.

Earlier tasks remain private. No recheck is transferred into a personal profile or handed to another organization. Use the [run log](runs.md) for software results. Outstanding work includes alias and clinical sign-off, independent review of continuity across a real clinic workflow, orphaned private tasks and more complex report layouts.

## Find and reuse an episode

When you pause an interview, wait for **Working…** to clear before starting a visit. The [journal actions](screens/journal-refresh.png) and saved entries are dimmed while healthctl refreshes the list. If a refresh fails, check the error before trying again. Open the original visit and verify the last saved answer before starting another.

1. In the personal journal choose **It happened again**. Save fictional words, start time and optional end time. Indicate approximate times and answer the current emergency question separately. The immediate notice remains visible while you search.
2. Under **Find an episode** type words from the entry, or choose the first and last start dates. Both dates count. An overnight episode appears under its start date on this device. Search ignores capitalization, stays in this view and uses only the loaded diary. If the app cannot load earlier entries, reopen the diary. **Clear diary filters** restores the list. Saving a new episode clears the search.
3. Select **Start a visit with this episode**. Review the original words, date and any earlier notice. A missing selection blocks consent. Retry the diary load or remove the unavailable selection. If you bring entries from a previous visit too, select each episode once. Confirm only what should go to the displayed destination.
4. Answer the new emergency question for now. The earlier notice stays dated in the visit and exports. The original contact may have changed. The current screen runs separately. An earlier notice does not record a correction or establish that an issue has resolved. Deleting a diary entry leaves earlier copies in saved visits.

See the [search controls](screens/diary-search.png) and an [earlier notice](screens/diary-notice.png) in a fictional brief. The [language example](screens/mixed-language.png) uses a fictional episode. The warning policy has [known misses](safety.md).

## Compare a document before approving

Use a confirmed fictional visit assigned to your clinician account. Open **Clinical workspace**, choose **Document template**, enter any permitted wording and choose **Create draft**. Check the tags beside each source, including warnings, and read the original history. **Edit wording** creates a separate version when you select **Save revision**. Open **Compare clinician wording and sources** on that version. Repeated lines from one source are matched in order. A changed reference appears as a removal and an addition. Review the entire draft as well.

**Approve this document only** does not confirm the history, validate a model or approve a clinical recommendation. The app uses a deterministic template. No model rewrites the document. If the response is interrupted, keep the same inputs and check for the saved version before retrying. The app checks assignment, department and input revisions when it records a print or copy permission. If any source changed, reopen the visit, review the new inputs and prepare a current document. Do not rely on an old printout. Copied words leave the app for the local clipboard. Only copy to a permitted destination. Retain fictional information throughout evaluation.
[Example comparison on a narrow screen](screens/compare-document.png) shows the earlier and revised referral instructions with the author source on both.

## Recover an interrupted registration

In a fictional clinic, use **Register and start visit** for a new person. Use **Start visit** next to the right registration for a returning person. The day list and new registrations use UTC. Check the date when local midnight falls on another UTC day.

If a reply is lost, keep the form open. [Check or complete this visit](screens/visit-retry.png) resubmits the same request. If the visit already exists, the app confirms it without issuing another private link. Find the right row under **Visits for the day**. Confirm the identity and contact the visit user before choosing **New link**. Replacing a link ends the old sign-in. Only issue a replacement if needed. To stop retrying, check the day list first. If the page was closed, check the day, registration and clinician before doing anything again. A new browser submission can create a second visit.

An unavailable list is different from an empty day. Refresh the day or choose **Reload registrations**. A search edit removes old matches and a pending deletion confirmation. No search terms are added to URLs by these forms. Use a private browser profile. Do not include QR images, links or the typed details in support requests.

## Check who an answer describes

During intake, enter your relationship to the person attending. In **History review**, choose **Go to the first answer to check** if you see the question about who “I” or “my” describes. Read the original answer alongside the person who gave it. If it is unclear, select **Clarify this answer** and describe the person attending in your own words. Check the change and choose **Save correction**. The interview may reopen to check the new account. Return to **History review**, then open **Earlier wording** under the revised answer. [Phone example](screens/carer-clarify-mobile.png) and [desktop example](screens/carer-clarify-desktop.png).

The prompt checks English wording in current free-text answers only. It cannot establish who spoke or whether an answer is complete. It can flag a clear statement or miss an ambiguous one. Questions about family history, structured entries, separate witness accounts and short skip or unknown choices are handled separately. Confirm the account directly. The app never changes the original automatically.

The report and appendix mark the answers, the brief lists an open question and version 2 JSON connects the question to the active answer IDs. The [regional export](../abdm.md) retains the concern in the narrative. A clinician should prepare a new referral, history or handout when the old carer template is marked **Outdated**. Template development-3 identifies the reporter. Earlier versions remain readable and cannot be approved, printed or copied as current. The minimized summary still excludes the reporter and narrative. No database migration or existing record rewrite is needed.

## Review one confirmed answer

1. Use the assigned clinician account on a fictional visit with an active invitation. Open the confirmed history. Under [Check an answer together](screens/request-review.png), choose an answer, compare the wording, check the approval box and select **Ask in this visit**. The question is fixed. A clinician can withdraw it while waiting.
2. On the visit device, open the confirmed history. Under [Questions from your clinician](screens/answer-review.png) choose **Refresh request**. Select **This reads correctly** or **Discuss in person**. No reply edits the history. To make a correction, use **go to this answer**, select the pencil beside the answer, save the correction and confirm the new history.
3. Select **Refresh request** again on the clinician device. A reply can be replaced by a new request. This is a temporary exchange and the app sends no notification. Confirm that the right person has the device. Never depend on a reply for an urgent concern.
4. If a submission was interrupted, refresh before doing anything else. If a change is reported, reopen the visit and check the history and assignment. A new revision, replacement link, changed assignment, consent change, recovery or revoked access can close a request. A visit that is no longer supported cannot start a new one. Discuss unresolved questions directly.

Neither the prompt nor the reply sends model input, updates a clinician note, changes the assessment or follows a visit into a new workspace. A deliberate correction is a separate submission under the existing visit terms.

## Compare answers with findings

In **History review**, expand **Compare answers with findings**. In the clinic, open the assigned history and expand the same panel under the brief. Read the complete wording, who answered and when it was recorded. Review the concern, opening background and detailed replies. The count excludes short choices recorded as none, unknown, skipped or inapplicable, separate screens, observations, corrections and uploaded documents.

- [An answer without a link](screens/compare-carer.png) is still part of the history. A link here requires the same current answer ID and reporter type, plus a current finding quoting the exact words. Older records without source types might have no link here.
- [One or more links](screens/compare-clinician.png) can leave other details out. Check the full wording and subject. Where both kinds of answers exist, the checkbox narrows the list to answers without links. Clear it to check the rest.
- Before confirming, follow **Go to answer** or **Go to finding** to review and correct the source. Reopen the comparison on the new revision. A corrected finding may refer to a separate correction, leaving the earlier answer without a direct link. Check earlier findings before acting.
- The clinician sees a read-only comparison. Use the [answer request](#review-one-confirmed-answer) or discuss discrepancies directly. The full report marks answers without links. The brief can omit details. This count does not measure accuracy, safety or readiness for care.

## Show a private visit link

Check the visit, who is present and the recipient's identity before showing the screen. Use **Hide link** when they finish scanning. Switching tabs or waiting 90 seconds also hides it. In the same tab, **Check and show link** checks access again before redisplaying the same code. The app cannot recover the private link after reload. Check the day list before requesting a replacement.

- If the connection drops, wait for it to return and recheck the link. Keep the screen private. If you see [a link change](screens/superseded-link.png), check with the other desk. A new link ends existing sessions for this visit.
- **Hide link** only conceals it on this page. Copied links and screenshots can still open the visit. To end access choose **Revoke link** on the correct day and visit. This affects the currently active invitation, even if another desk issued it.
- The link is valid for up to 12 hours. The page checks about every five seconds while showing the code. A replacement can briefly leave the old image visible between checks. The server checks access when the visitor opens the link. Use separate private browser profiles for desk and visitor, or use **Start on this device** to end the staff sign-in before handoff.
