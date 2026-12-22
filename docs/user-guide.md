# User guide

For the experimental branch start with [fictional practice](v1/decision.md). Keep different installations in separate browser profiles. Use the [follow-up guide](v1/follow-up.md) to compare assigned results or review a handoff. For an incident or correction use [the local contact and request procedure](v1/requests.md).

healthctl helps you prepare for a healthcare visit. It takes your history in your own words, checks it for urgent warning signs, lets you correct it, and prints a brief for your clinician. It is beta software. Nothing in it has been clinically reviewed, it can be wrong, and it never replaces a clinician. For a possible emergency, seek local emergency care immediately.

## Start an encounter

Choose **New encounter**, describe what is bothering you, and answer the two intake questions. The app screens everything you write, at every step, for urgent signs. If it finds one it shows a warning straight away. It never waits for the model.

## The interview

Some questions come from the app and some from the model you connected.

- **The app's own questions** cover what every concern of your kind needs: when it started, how it has changed, how much it affects you, and safety questions such as "Have you coughed up any blood?". A yes to a safety question shows the emergency warning at once.
- **The model's questions** follow your story. The app writes the wording of most of them and checks every one. **Why this question?** is always the app's explanation. Where the model added its own note, it is labeled as the model's suggestion.

- **Background questions** ask about medicines, allergies, ongoing conditions and operations. A full interview also asks about hospital stays, traditional and home remedies, conditions in your close family, tobacco, alcohol and your work. Each has a one-tap "none" answer and can be skipped. What you write about your family is recorded as being about your relatives, not you.
- **Other symptoms** closes a full interview: for eight parts of the body, tick anything you have had in the past month, or **None of these**. A ticked symptom is recorded as your own report, and ticking one that can need urgent care shows the same warning as typing it.
- If you report two concerns, the app asks its questions for each one and names the concern in the question.

Answer in your own words or pick a choice. Outside the **Other symptoms** tick boxes, choices never name a symptom you haven't mentioned. You can stop at any time with **Review my history**; anything the app still expected is listed under **Not yet asked**, and goes into your brief.

## Prepare a return visit

From a saved encounter choose **Follow-up** to record what happened and the date. Go back to the journal and choose **Start a return visit**. Select a confirmed earlier visit in the same profile. A demo cannot supply history for a separate visit. Check the source, original wording and who each finding describes. Leave unrelated entries in the earlier visit. Use **Still applies**, **Changed**, **No longer applies** or **Uncertain**. A changed finding needs your current account. A family finding stays about your relative.

Review every checked passage carefully. Selecting one copies the original document into the new visit on this installation. Only selected extracts are approved for the displayed model. Confirm **Include my selections** after the last edit. Answer the current safety questions, review what was carried forward and confirm the new history. The [example](v1/screens/return-selection.png) leaves the earlier report and a medicine answer behind.

To withdraw a reviewed passage, open **Source reports** and choose **Withdraw entry**. Inspect earlier results marked outdated. Previous brief access stops working, though it cannot recall a copy already saved elsewhere. Review the change, confirm again, and choose whether to request new topics or issue a new brief grant. If a model call is interrupted, reopen the saved visit. Check for a completed result before retrying. A previous call may already have used your plan allowance.

## If your clinic sent you a link

Choose **Sign out of visit** at any time or **Finish and sign out** after confirmation. Save your changes first. Choose **Sign out now** and wait for [Signed out of this visit](v1/screens/visit-closed-mobile.png). Close all visit tabs before handing the device back. If sign-out is unconfirmed, keep the device private and retry, or ask the desk to revoke the link. Signing out ends this browser session. Anyone with a valid private link could still reopen the visit.

If another tab already started the history with different answers, the new submission is refused. Check what was saved, correct it and tell staff directly about anything urgent.

After confirming, you can [check a question from your clinician](v1/follow-up.md#review-one-confirmed-answer) in the same visit. Choose **Refresh request** to see changes. You can ask to talk in person or correct an answer and confirm again. If your concern is urgent, speak to staff directly.

The practice and journal stay separate. On a shared installation the owner may [preview and authorize one summary](v1/transfer.md) for the assigned clinician.

A clinic that runs healthctl can give you a link, or hand you a device, to fill in your history before you are seen. You do not need an account. The link opens only this visit. It expires after 12 hours or sooner if the desk replaces or revokes it. If it stops working, ask the desk to check the saved visit before starting over. First you see the clinic's notice: who keeps your answers and for how long, who can read them, and who to ask about your record. Tick the box to agree, then describe what brought you in. The interview, warnings and review work as described here, any question can be skipped, and your clinician reads the result. To see, correct or delete your record, ask the contact named in the notice.

## Warnings

If you added a comment during report review, its warning can stay active after you withdraw the entry or change the owner. It concerns your own words. [Phone example](v1/screens/warning-note-mobile.png) and [desktop example](v1/screens/warning-note.png). If the report belongs to you and your comment was mistaken, open the entry and give the corrected wording in **Correction or disagreement**. Leaving it blank cannot retract the warning. Never claim someone else's report to change a comment. If you can no longer review the entry, the reminder stays visible.

- **Seek emergency care** interrupts the interview. It stays until you correct the words it came from. Several urgent phrases share one warning that lists each of them.
- **Get this checked promptly** stays visible and lets you continue.

The model can raise a warning, but it can never clear one.

## Review and confirm

Use [Compare answers with findings](v1/follow-up.md#compare-answers-with-findings) to read each detailed interview answer alongside the words the app used. Check the whole answer even when a finding appears. The comparison can miss details.

Check every finding against what you said, correct anything that is wrong, and answer the quick safety question. Then confirm the history. Any safety question still unanswered is shown on this screen.

**How complete this history is** shows the app's count of what it expected against what it has: answered, asked and not answered, and never asked. It is a count against the app's own lists, which have not been clinically reviewed, and not a measure of how good the history is. If your concern matches none of the app's checklists, it says so. The same count goes into your report and the clinician brief.

## Topics to raise at your visit (optional)

After you confirm, you can ask for **Topics to raise at your visit**. This is not a diagnosis. The topics are possibilities generated by software from what you reported, and only a qualified healthcare professional who examines you can diagnose or rule out a condition. Topics are listed alphabetically, not by how likely they are, and carry no scores. The app does not suggest treatment or medicines. Topics on the app's condition list use the app's names and descriptions; any other name is labeled as the model's own suggestion. For some concerns the app adds **Ask your clinician about** lines for dangerous causes the topics left out. You can ask for the request to run twice; topics that change between the runs are marked uncertain, and the page says whether the second run happened. If the second run fails, it says so, and you should treat every topic as uncertain. Urgent warnings come from the app's own rules and are shown separately.

## Briefs, exports and your account

The clinician brief lists your history, warnings, open questions and anything not yet asked. Viewing the report on screen never asks for your password. Downloading it, sharing, deleting and changing where your history is sent ask for your password if you signed in more than ten minutes ago. Sessions end after an hour without activity, and **End every session** signs you out on every device at once.

## Forgot your password?

There's no email reset, because healthctl runs on your own computer. Reset the password on the computer that runs it. In the Mac or Windows app, open the healthctl launcher and choose **Reset owner password…**. For a Docker installation, run `python3 scripts/maintenance.py recover-owner` in the healthctl folder. The sign-in page and the password prompt show the same steps under **Forgot your password?**

A reset signs you out on every device, ends shared brief links and disconnects ChatGPT accounts, so connect ChatGPT again afterwards. Your encounters, diary and uploads are kept.

## Keeping your records

On the desktop apps, choose **Back up now** regularly and keep the backup passphrase safe. A Docker installation backs up on a schedule; the journal shows when the last backup succeeded. See the [operator guide](operator-guide.md) for the details.

### Household and product rehearsal

Open **Household profiles** in your journal. Use a fictional name, the person recording the history and their relationship. Confirm authority only for a profile you can manage. Save work before switching. Check the banner after switching. Use **Return to my journal** before deleting the profile. Retained backups can still contain the old journal. A profile has no independent login. The installation owner controls every household profile.

In the medicines question, add a separate entry. Try **Example Orchid Amber** to compare two fictional compositions. Leave the product unmatched or select the uncertainty option when the label is unclear. A match does not establish what someone takes. Changing the name clears the selection. Confirmed entries with identical printed test names and units can be compared in the journal. Distinct labels stay separate. A missing flag has no clinical interpretation.

### Recording a fictional clinic measurement

The owner creates a **Measurements only** account and assigns it to one visit in **Measurement assignment**. That account can see the assigned name, submit a reading and get a numbered receipt. It cannot read earlier measurements or the history. The assigned clinician can inspect prior readings, enter a correction and trace the replacement. Choose the unit and measurement context explicitly. Check local time before saving. Reopen the day view if a simultaneous edit prevents saving. Do not use this rehearsal for care. Automated threshold warnings are unavailable.

For solo practice the owner can explicitly create a **Clinician with registration and visit links** account. Each visit it creates is assigned to that account. Ordinary clinicians retain their original permissions. A changed measurement makes earlier documents outdated. Open the latest history and create a fresh draft before approving a document.
For a lost registration reply or an unavailable day list, follow [Recover an interrupted registration](v1/follow-up.md#recover-an-interrupted-registration) before submitting another visit.
