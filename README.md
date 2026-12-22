# healthctl

**a ctlplne studio product · Free public preview (beta)**

healthctl is a self-hosted tool for taking a medical history before a visit. Start with a symptom in your own words or bring a lab report. The interview asks one question at a time. You can see the words or report entries behind a finding, correct what was misunderstood, and take a concise history to your clinician.

Use healthctl to organize your own account, spot misunderstandings and prepare questions for a medical visit. The symptom interview is designed for English-speaking adults. If you ask for topics to raise at your visit, the model suggests them before a clinician reviews your history. They are not a diagnosis. Suggestions and urgency warnings can be wrong or miss serious illness. None of the app's questions, checklists or warning rules has been clinically reviewed. Take the findings to a qualified healthcare professional for verification. Do not use the tool to diagnose yourself, change treatment or decide it is safe to wait. If you may be having a medical emergency, seek local emergency care immediately.

healthctl stores your journal on your installation. The model you choose reads relevant parts of your history, suggests follow-up questions and, if you ask, topics to raise at your visit. With a cloud model, your installation sends that information directly to the provider for processing. ctlplne studio does not receive it. Cloud model and transcription providers may charge separately. [Public preview and limitations](docs/use-notice.md) · [Where your data goes](PRIVACY.md) · [Report a software or safety problem using fictional details](SECURITY.md)

[![Watch a user describe a concern in their own words](docs/media/history-interview-cover.jpg?v=choir)](https://healthctl.com/#walkthrough)

**[Watch the recorded interview (1 min 23 sec)](https://healthctl.com/#walkthrough)** · [Download the MP4](docs/media/history-interview.mp4?raw=true&v=choir) · [English captions](docs/media/history-interview.en.vtt)

A fictional user describes an echo in their left ear at choir practice. The user types what brings it on, and the connected ChatGPT model asks whether everyday hearing has changed. Watch the user correct the timing, confirm the history, and export the record. The questions came from the running app. Typing and model waits are shortened.

**[Watch the first-run walkthrough (1 min 55 sec, narrated MP4 with captions)](docs/media/healthctl-walkthrough.mp4?raw=true)** · [English captions (WebVTT)](docs/media/healthctl-walkthrough.en.vtt) · [Try the demo](#try-the-demo)

Follow a fictional user from creating the local owner account to reopening a saved visit. See how one approved lab result shapes the interview, what happens to suggested topics when the user corrects their history, and what goes into the exported brief.

**[Watch how to connect your ChatGPT plan (1 min 6 sec)](https://healthctl.com/#chatgpt-setup)** · [MP4 in this repository](docs/media/chatgpt-setup.mp4?raw=true) · [English captions](docs/media/chatgpt-setup.en.vtt)

The setup film starts in the local journal and shows the plan permission, model selection, connection test, and destination for a new encounter. It uses an example account and illustrates the private sign-in step.

## Local development preview

Use only fictional information on this branch. Read the [1.0 decision](docs/v1/decision.md), [open failures](docs/v1/safety.md) and [verification matrix](docs/v1/matrix.md) before testing. The experimental branch has no public release authorization.

On a private POSIX checkout with Python 3.11+ and Docker Compose v2, run `python3 scripts/synthetic.py up` to open the [personal lab](http://127.0.0.1:19742/). Choose **Evaluate healthctl** for an isolated timed clinic exercise. For a separate local practice use `python3 scripts/synthetic.py up --clinic` and [port 19743](http://127.0.0.1:19743/) in a different browser profile. After a stop, repeat the same command to start the existing containers. To change the installed software, use the [protected upgrade](docs/v1/decision.md#start-from-a-private-checkout). These builds omit speech and generative models. The practice blocks model routing. The [operator guide](docs/v1/site.md) covers private HTTPS installation and recovery.

## Guides

- [Content review and withdrawal](docs/v1/content.md) for the maintainer and clinical reviewer

- [User guide](docs/user-guide.md) for using the app
- [Operator guide](docs/operator-guide.md) for installing and running it
- [Hospital onboarding](docs/hospital-onboarding.md) for a clinic assessing the software
- [Verification log](docs/verification-log.md), generated from the release scorecard and the safety corpus
- [Changelog](CHANGELOG.md) and [decision records](docs/decisions/README.md)

## Why we built healthctl

A user might start with “I get tired on the stairs.” A useful next question is “What could you do before this started?” The difference between always pausing and needing to stop for the first time last week is worth bringing to a visit. Users should be able to tell that story without having to know in advance which details matter.

In a randomized study of 50 physicians working from six written cases, the median diagnostic-reasoning score was 76% for physicians with access to GPT-4 and 74% with conventional resources. That difference was statistically inconclusive. GPT-4 alone scored 92% in a separate exploratory analysis. The cases already supplied a history, examination findings, and test results. The researchers did not compare complete and incomplete histories or evaluate live interviews. [Goh et al., JAMA Network Open](https://jamanetwork.com/journals/jamanetworkopen/fullarticle/2825395)

A second study examined what happens when people describe a medical scenario to a chatbot. In some conversations, important details never reached the model. That’s the problem healthctl is designed to address. It asks follow-ups, shows where a finding came from, and lets users correct the account before sharing it. Whether healthctl improves diagnostic accuracy or user outcomes still requires clinical evaluation. [Reliability of LLMs as medical assistants, Nature Medicine](https://www.nature.com/articles/s41591-025-04074-y)

## Install healthctl

The public beta 7 paths below use Docker. The experimental branch has separate [native preview instructions](docs/v1/desktop.md). Use the development instructions above to avoid downloading speech weights.

| Path | What you need | How to start |
| --- | --- | --- |
| Docker Compose | Git, Python 3 and a running Docker engine with Compose v2 | Build from source or load the verified image for your architecture. [Docker instructions](#docker-compose) |
| Windows desktop launcher | An Intel or AMD x64 Windows PC with Docker Desktop using WSL 2 and Linux containers. SmartScreen may block this unsigned beta. | [Download the Windows EXE](https://github.com/ctlplne/healthctl/releases/download/v0.2.0-beta.7/healthctl-windows-x64.exe), double-click it, and select **Open journal or try the demo**. [Windows installation](docs/windows.md) |
| macOS desktop launcher | An Apple silicon Mac and Docker Desktop. The beta download is unnotarized and macOS may block it. | [Download the beta DMG](https://github.com/ctlplne/healthctl/releases/download/v0.2.0-beta.7/healthctl-0.2.0-beta.7-macos-arm64.dmg), drag healthctl to Applications, then choose **Open journal or try the demo**. The first launch uses the internet to build the services. [Desktop installation](docs/desktop.md) |

### Docker Compose

The first build needs internet access to fetch dependencies, container images and the English speech model used for offline dictation.

```sh
git clone https://github.com/ctlplne/healthctl.git
cd healthctl
git checkout v0.2.0-beta.7
python3 scripts/init.py
docker compose up -d --build --wait
```

The desktop launchers and the prebuilt image are beta 7; the [changelog](CHANGELOG.md) lists what it changed. To build the exact beta 7 desktop revision, check out `v0.2.0-beta.7` before building. To use the prebuilt image on a fresh checkout, run `python3 scripts/init.py`, then:

```bash
docker pull ghcr.io/ctlplne/healthctl:v0.2.0-beta.7
docker tag ghcr.io/ctlplne/healthctl:v0.2.0-beta.7 clinical-history-app
docker compose up -d --no-build --wait
```

The public image supports AMD64 and ARM64. To transfer it as a file, download the archive for your Docker engine’s architecture ([AMD64](https://github.com/ctlplne/healthctl/releases/download/v0.2.0-beta.7/healthctl-linux-amd64.tar.gz) or [ARM64](https://github.com/ctlplne/healthctl/releases/download/v0.2.0-beta.7/healthctl-linux-arm64.tar.gz)) and [verify its checksum](https://github.com/ctlplne/healthctl/releases/download/v0.2.0-beta.7/SHA256SUMS). From the initialized checkout, run the following, replacing `arm64` with `amd64` on Intel or AMD machines.

```bash
docker load -i healthctl-linux-arm64.tar.gz
docker tag healthctl-release:0e70f49c69f33b2a951d5787af3882c4f50498a9-arm64 clinical-history-app
docker compose up -d --no-build --wait
```

Open [healthctl on your computer](http://127.0.0.1:8437) and create the local owner account. To use a different port, set `CLINICAL_PORT` in `.env` before starting Compose. The setup script generates a private `.env` containing the database password and encryption key. Keep a secure backup. [Backup and recovery](docs/operations.md)

To stop this installation, run `docker compose stop`. To resume it with your saved encounters, run `docker compose up -d`.

## Try the demo

To try the interview shown in the featured video, connect your model, open **New encounter**, and leave **Answer style** set to **My own words first**. Type a fictional concern and answer in your own words. The follow-ups depend on the history you give.

On a fresh installation, choose **Try the offline demo**. If you already have a model configured, select **Synthetic demo** in Model settings and open **New encounter**. Choose **Practice with your own fictional concern**. The named demo cases use scripted questions and answer choices. You can review, correct, and export a history in either mode.

After setup on any of the three installation paths, the built-in demo runs locally with a fictional user. It requires no model account, API key or separate inference server.

<details>
<summary>Follow the report-first case from the video</summary>

1. **Set up the journal (0:00).** Create the owner account. Choose **Configure a provider**, select **Synthetic demo**, then test and save the connection.
2. **Start the encounter (0:19).** Choose **Start with a report**. For this scripted example, enter “It burns when I urinate.” Set the age to 34, answer **No** to both screening questions, and acknowledge the notice.
3. **Review the lab result (0:35).** Upload the [fictional lab PDF used in the video](docs/media/fictional-urinalysis.pdf). Select **Mine** and **Read report locally**. Review the leukocyte esterase entry, confirm the printed value **Trace** and collection date **2026-11-18**, then preview and approve the selected extract.
4. **Answer the interview (0:52).** Choose **Before the sample**. The video also shows how to record no medicines, uncertainty about allergies, a condition question that doesn’t apply, and a skipped surgery question. [See the report-linked question](docs/media/interview-question.png)
5. **Review and correct the history (1:06).** Confirm the history, acknowledge the notice, and request the optional topics to raise at your visit. In **History review**, edit the onset finding to “The burning started the evening before I gave the sample.” Save, confirm again, and request topics again. In this scripted case, the app then asks for more information. [See the corrected timing](docs/media/correct-a-finding.png)
6. **Export and reopen (1:32).** Under **Report**, select **Clinician brief** to print or save a PDF. **Download JSON** saves the encounter data. Return to the journal and reopen the visit to find the correction again. [See the fictional clinician brief](docs/media/clinician-brief.png)

</details>

For a shorter symptom-only example, try the prefilled runny-nose case.

1. In **Model settings**, select **Synthetic demo** and **Save provider**.
2. Choose **New encounter** and use the prefilled runny-nose example. Answer the intake questions for the fictional adult, then choose **Yesterday** and **After being outdoors** when asked. For follow-ups, you can use your own words, say you’re unsure, or skip.
3. In **History review**, choose the pencil beside **Runny nose**. Add when it stopped in **Corrected wording**, save the correction, then choose **Confirm my history**.
4. Open **Report** and choose **Clinician brief**. Look under **Reported positives** for the wording you just saved. You can print the brief or save it as a PDF. The report also offers a JSON download. For optional experimental topics to raise at your visit, confirm your history, read the limits, check the acknowledgment box, and choose **Suggest topics**. You can export your history and see any active urgent warnings without checking the box.

When a connected model takes time to respond, the journal shows the task, model and elapsed wait. You can return to the journal and reopen the same encounter while it runs. If the connection drops, healthctl checks again automatically.

## Keep track between visits

Choose **It happened again** to record an episode while you remember it. You can type or dictate, review what was heard, and save the entry locally. A return visit lets you choose which diary entries, reviewed report passages, and earlier findings to bring forward. Mark findings as ongoing, changed, resolved, or uncertain. The shorter interview asks up to two follow-up questions and carries the remaining gaps into the handoff.

In **Visit preparation**, you can compare records with what actually happened, record how you take a medicine alongside a photograph of its label, and invite a witness to contribute their own account. The clinician brief carries your main question, changes, warnings, and outstanding questions. [Voice input and transcription choices](docs/model-providers.md#dictation-and-account-billing)

## Document a visible change

In **Source reports**, or alongside a relevant interview question, open **Optional photo of a visible change**. Use your camera or select a JPEG or PNG of your own eye, hand, foot or another area. A resized copy stays on your installation for you to show a clinician. With a connected model, you can add your own description to the interview with or without a photo. The model reads your words. A photo cannot establish jaundice, a nail disorder or its cause. If the whites of your eyes or your skin look newly yellow, seek urgent medical advice today.

## Bring your records

Choose **Start with a report** to add a PDF, Word document (.docx), image (JPEG or PNG), or plain text. healthctl extracts text locally, including English OCR for scans. Check dates, values, and units against the original, then choose which entries the model can use. For example, when a urine report includes a collection date, the interview can ask whether symptoms began before or after the sample.

You can revisit encounters on a timeline, record what happened after a visit, and export a clinician brief or a FHIR R4 document. A configured SMART on FHIR portal can also import lab results you select. [Visit briefs and exports](docs/handoff.md) · [Health portal setup](docs/ehr.md)

## For clinics

On the same installation the personal owner may [authorize one read](docs/v1/transfer.md) of a previewed history by the assigned clinician. Both visits stay separate.

Clinic mode is optional and off by default. It first shipped in beta 7. With `CLINICAL_CLINIC_MODE=on`, front desk staff register a person and start a visit, the person or carer fills in the history from a link on their own phone, and a clinician reads it before the consultation. Without it, healthctl is the single-user app described above.

- Front desk accounts cannot open a history, clinician accounts cannot change one, and a visit link reaches only that visit and expires after 12 hours.
- Before starting, the person reads the clinic's notice and agrees to it. The visit records which version they agreed to.
- The owner can delete a person's record, set how long records are kept, and read a log of who opened what.
- A clinician can download an [ABDM outpatient record or preliminary history with PDF](docs/abdm.md). Three fictional samples passed the offline profile check. Individual downloads and hospital gateways remain unverified.

Nothing here has had clinical or legal review. The checklists, warning rules and visit notice are development content until a named clinician and the clinic's counsel sign them off. [Operator guide: clinic mode](docs/operator-guide.md#clinic-mode) · [Hospital onboarding](docs/hospital-onboarding.md) · [Clinical review form](docs/clinical-review-form.md) · [Questions for counsel in India](docs/legal-brief-india.md) · [ABDM record](docs/abdm.md) · [What is built and what still needs people](docs/history-gap-analysis.md)

## Models and privacy

Your installation stores the encounter and original uploads. You choose where inference runs.

| Model connection | What you need |
| --- | --- |
| Local or remote OpenAI-compatible server | A model ID and an endpoint you explicitly allow in `.env` |
| OpenAI or Anthropic API | A server-side API key and a supported model ID |
| ChatGPT plan | An eligible ChatGPT account linked from **Model settings** on a personal loopback installation |

Use the best model you have access to. healthctl sets the reasoning effort for each task where it can. A cloud connection sends relevant history and approved report extracts directly from your installation to the selected provider. Moving an existing encounter to another provider or endpoint requires your confirmation. [Model setup](docs/model-providers.md) · [Architecture and data boundaries](docs/architecture.md)

## Verification and releases

On this branch use the [local verification commands](docs/v1/decision.md#verification-and-limits) on a private test machine. Keep `HEALTHCTL_MODEL_FREE=1` and `MODEL_LIVE=0` for development. The browser, release drill, restore and full hardening commands require an explicit build selection. The restore drill creates and removes two disposable projects. It does not use the personal configuration. [Missed warnings](docs/v1/safety.md) cause the hardening check to exit with an error.

GitHub Actions runs the software, safety, dependency and synthetic case checks on every push to `main` and pull request targeting it. Weekly and tagged builds also exercise recovery, accessibility and both installer image architectures. Version tags prepare a draft release for maintainer review. [CI and release workflow](docs/ci.md) · [Verification results](docs/combined-verification.md) · [GitHub Actions](https://github.com/ctlplne/healthctl/actions)

## Project and license

healthctl is a [ctlplne](https://github.com/ctlplne) project maintained by [@imfeelingtheagi](https://github.com/imfeelingtheagi). For clinical scope and limitations, see the [intended use notes](docs/release.md). The [evaluation guide](evaluation/README.md) explains how the synthetic cases test history capture and safety warnings.

healthctl is source-available under the Business Source License 1.1. Each version converts to the Mozilla Public License 2.0 on the earlier of its specified Change Date and the fourth anniversary of its first public distribution under BUSL. The free grant covers personal use and internal use, including by clinics. Third-party hosting or embedding in a commercial service requires separate permission during the BUSL period. [License](LICENSE) · [Release parameters](docs/release.md#source-available-license)
