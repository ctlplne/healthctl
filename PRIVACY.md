# Where your healthctl data goes

Open Privacy requests and incidents in the main journal to manage the local request register. Signed-in clinic visit users may submit a request category and read a public office mailbox. The primary owner reviews requests. No automated notifications. Open visit requests retain an internal visit identifier until closure or visit deletion. Closed tickets expire after 30 days. Minimal audit events and earlier archives can remain.

## Experimental 1.0 branch

The installation records the purpose and outcome of connection checks and separately authorized external dictation, including failed attempts. It keeps model identifiers, a destination digest, versions, counts, time and estimated cost when available. These activity entries contain no audio, transcript, credential, prompt or response text. They can persist in backups. The operations download reports aggregates. It excludes account and model identifiers. A deployment owner must set access and retention rules for these records.

If a clinician loses a reply while recording a recheck, the open form keeps a temporary request identifier and the proposed change in memory. Checking the receipt sends only the identifier in the request body to this installation. Only the original author can check that receipt while assigned. This does not notify the recipient or give anyone access to a colleague’s private outcome.

The server checks text locally before sending a model request. It masks common contact information, some identity numbers, labeled birth dates, and matching clinic registration details. The checks include Unicode decimal digits and common printed spacing. A PAN with spaces relies on a label because numbers followed by a single letter can be measurements. Unlabelled, handwritten, split or unfamiliar formats may pass through. The preview covers the text shown. Other reviewed rows and answers may be included later. Unusual identifiers, names and circumstances may still identify someone. Check each disclosure yourself. Text masking does not apply to a recording sent for transcription. Audio requires its own decision.

The journal and the fictional clinic have separate records and sessions. Rehearsal uses scripted replies. Reset removes its working records, staff and links. Copies in downloads, prior backups or on another device can remain. Assignment controls clinician access. Private QR links grant limited access until expiry or revocation. Keep links and images private.


Your healthctl installation stores your journal. When you use AI, your installation sends relevant parts of your history directly to the model you choose. That model reads your answers, identifies findings for you to review, suggests follow-up questions and, if you ask, suggests topics to raise at your visit. The results come back to your installation. ctlplne studio does not receive your encounter or relay these requests. A default installation also sends no analytics or crash reports to the studio.

## Who can read the journal?

The installation owner can read the journal. Someone with administrator access to the machine, database and encryption key can also read it. When someone else runs the server for you, ask who administers it and how long they keep backups. Encryption at rest protects clinical records and original uploads. Some account and operational metadata, including timestamps, stays visible to the database operator.

## Trying the demo or connecting a model

The synthetic demo runs a fictional script on your installation and makes no model requests. If you run a model offline on your own computer, the AI processing can stay on that computer. If you connect a model running on another machine, that machine receives the request and its operator controls its logging.

With a remote API or a linked ChatGPT plan, the provider processes the request on its servers. It can receive your concern, answers, findings gathered so far and any report extracts you approved for that destination. A linked plan uses your selected OpenAI account and its applicable terms. The provider controls its logs, retention and account settings. Changing the provider or endpoint for an existing encounter requires confirmation. Disconnecting a provider cannot recall earlier requests.

## Uploading a report or reading a health portal

Local report tools may write the upload, rendered pages, recognized text and coordinates to a private temporary directory during processing. They request cleanup on return. A crash or storage failure can leave temporary files. Protect the host and its temporary storage and check them after an interruption.

Your installation stores the original uploaded report and extracts text locally. Check who the report belongs to. Inspect the extract preview for identifiers and leave out any entry you do not want the model to receive. The model request includes approved extracts alongside interview context. Anything you type directly into an interview can also reach that model.

If you connect a health portal, you sign in at the hospital. The hospital sees the authorization and laboratory read requests. Your installation temporarily previews results and saves the ones you select. Importing results and allowing a model to see selected extracts are separate choices. The connector does not send your interview back to the hospital.

## Voice, witnesses and shared reports

Ask permission before recording another person. Local transcription sends the clip from your browser to your installation, where it is processed temporarily. Optional cloud transcription sends the recording to the OpenAI platform API only after you select and confirm that destination. A linked ChatGPT plan does not provide audio transcription here. You can type instead. Review the draft before including it in the history.

A witness or clinician can fill out a downloaded offline form and return it directly to you. You choose what to import. Anyone you give a PDF, JSON, FHIR document or brief-access token to may see sensitive details. Revoking access stops future authorized reads. Recipients retain their own copies.

## Removing information

Deleting an encounter removes its primary records from the installation. Check separately for journal or diary entries, downloaded reports, shared copies, backups, snapshots, database recovery history and provider-held records. Manage those copies with the person or service that holds them. Restoring an older backup can restore a deleted visit.

## When a clinic runs healthctl

A desk showing a QR code checks its status with this installation while it is visible. The check sends the visit ID and the usual staff session. It omits the private invitation. The installation returns a display version and remaining time to the authorized issuer for an active link. Hiding the code leaves the link valid and does not clear copies from the clipboard. A lost link needs revocation.

Only your assigned clinician and someone using the current visit can exchange a request to check an answer. The app refers to an existing answer. It keeps internal references, keyed comparisons and a time for the current request, plus limited audit events. No new clinical text is stored for the exchange. The check stays off model requests, reports, drafts and supported backup copies. An expired invitation prevents further access. A reference may remain until a change or deletion. If you separately edit the history, the usual visit terms apply.

When registration and a first visit are submitted together, the app saves a receipt to prevent an accidental duplicate after a connection failure. Deleting the visit removes its link to that receipt. Two codes stay in this workspace until removal. They contain no typed registration details, visit link or history. Earlier client versions can put search words in an address. Keep request addresses and bodies out of logs.

An installation-wide counter can limit the number of model attempts each UTC day. An authorized administrator can inspect aggregate counts. The counters omit record IDs, account names and clinical text. Switching household profiles closes pending consultation and emergency permissions from that session.

On a shared installation, an optional one-time summary shows an assigned clinician the exact preview you authorize. It may include personal details in quotes and earlier warnings. Both histories stay separate. Access events remain. Withdrawal prevents a future read and cannot remove information already seen or copied.

In clinic mode the clinic, not you, runs the installation and decides where it sends your answers. Before you start, the app shows the clinic's notice: who keeps your answers and for how long, who can read them, which service they are sent to so the next question can be chosen, and who to ask to see, correct or delete your record. You agree to that notice before the first question, and the visit records which version you agreed to.

Front desk staff see your name, record number, year of birth and, if you gave one, your ABHA number. They cannot open your history. The assigned clinician can read your history and prepare separate notes, reviewed outputs and local tasks. A clinician cannot change your own statements. A colleague can receive a particular task when the author explicitly names them and the visit is reassigned. The new clinician must accept responsibility for an outcome. A restricted covering clinician can see a confirmed summary once under a separate, audited emergency grant. An assigned measurements account can enter observations without opening the whole history. Operations staff can see an aggregate count of unassigned tasks. Neither their role nor an audit role confers general chart access. The clinic's owner account can delete your record with every visit and history taken for you, and the clinic can set a period after which records are deleted automatically. Each sign-in, each history opened and each deletion is logged with who did it. Backups made before a deletion still hold the record until the clinic removes those backups. The wording of the notice has not been reviewed by a lawyer.

## Getting help

There is no automatic support upload. Only if you choose to report a problem do GitHub and the people handling your report receive the account information and text you submit to GitHub. Use a made-up example. Keep user details, recordings, report files, real screenshots, passwords and access tokens out of every support channel, including private reports. Use a healthcare professional or local emergency service for concerns about your own health.

Downloading software or opening an external source or support link contacts that service and discloses ordinary connection information such as your IP address. If you run a modified installation, use browser extensions, or access it through a proxy, those systems can have their own data practices.

## Photos of visible changes

The owner can save a photo of an eye, hand, foot or another visible change to show a clinician. The installation decodes the pixels, scales large images and stores an encrypted PNG copy without the original camera metadata. The model receives no image or photo filename. Words you explicitly add to the interview become part of the history sent to the selected model. The owner can reopen saved images in Source reports. Removing a photo or deleting the encounter removes the stored image from the active journal. Written observations remain in the history until corrected or the encounter is deleted. Installation backups and copies you saved elsewhere can retain them.
