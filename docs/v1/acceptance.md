# Independent operation · internal decisions · 2026-12-22

**Do not recruit or start an exercise.** There is no authorization for real-user testing. These are protocols and internal decisions for a future approved fictional exercise. No participant has attempted any task. No independent timing, abandonment, comprehension, recovery or acceptance rate is available.

## Personal · independent use unproven

No participants on macOS or Windows. The [Mac preview](desktop.md) passed assisted technical checks with fictional data. Windows installation is unverified. Live synthetic interviews have [unresolved errors](live.md). No platform is approved for clinical or production use.

**Task card** — Start at the download instructions with a clean desktop. Set up a journal, try the fictional example, read the sample report, correct a value and take a concise visit summary away. Explain the warning, experimental status and what would leave the machine. Connect an authorized test destination yourself. Return to record what happened next, interrupt work once and recover from a backup. Use only the supplied fictional details.

**Decision** — For each advertised desktop platform separately, at least 9 of 10 new users complete without assistance. Report median minutes from download to first fictional brief against 10 minutes. Keep all starts, failures and timeouts. Report connection and restoration separately and verify recovery on each platform.

## Design partners · assisted engineering rehearsal only

No independent clinic team. Automated phone-sized and desktop handoffs are engineering evidence. They cannot show how clinic staff interpret instructions, resolve access issues or work on their own phones.

**Task card** — Use the [fictional clinic](desktop.md) on a clean installation. Have registration, a visitor on a separate phone and a clinician share a fictional visit through its invitation. Replace an expired invitation. Have the clinician find an unresolved detail, research it and prepare a sourced referral. Compare with your existing process. Export a local evaluation report, check its contents and reset. Confirm what survived in the other workspace.

**Decision** — Three separate teams each complete in at most one hour after documented prerequisites. Record total elapsed setup time from discovery as well. Record missing capabilities and whether every screen and export preserved the simulation notice.

## Clinicians · no independent usability or clinical clearance

No independent clinicians. Assigned review and correction tests do not approve content. [Warning misses](safety.md), [source omissions](alignment.md), absent signatures, external content rights and unvalidated thresholds prevent clinical adoption.

**Task card** — Use either an approved fictional solo setup or a staffed one. Choose the permitted scope. Collect a visit, check the witness and timing, reconcile contradictions and medicines, repeat measurements, inspect a report, research an unanswered question and hand off a reviewed note. Correct the source and return for a second visit. Explain what became outdated and which gaps need a conversation.

**Decision** — Ten independent clinicians complete representative tasks, including both practice types. Report time, errors, material edits, unsupported statements and handoff quality. Independently predefine per-use decision thresholds before held-out adjudication. Blind and balance matched earlier and candidate briefs. Record time to essential facts, repeat questions and actionable gaps. Pilot objectives of 80% completion, 85% usefulness, 20% time reduction and 95% important-detail capture require site agreement and measurement.

## Enterprise · no independent deployment or production approval

No independent IT teams or second operators. [Site recovery](site.md), [delegation](delegation.md) and [local connector tests](connectors.md) cover limited synthetic installations. Database failover, cluster readiness, actual identity services, approved profiles and site objectives require separate proof.

**Task card** — Provision a reference installation, establish the permitted identity and routing policy, test a local synthetic connector, delegate duties and remove an account during a visit. Inspect service health and protected logs. Upgrade and verify the new version. A different operator must use only the published material to recover on a clean machine, reconcile access and deletions, roll back and account for all copies on retirement.

**Decision** — Two independent organizations each deploy within one working day after prerequisites. Declare the site's working-day duration, recovery time and tolerated loss before starting. Require a second operator at each site to complete recovery, rollback and exit.

## Observer record

Freeze the artifact hashes, language, hardware, model configuration, deployment and instructions before each cohort. Give an unfamiliar participant only the relevant task card and public materials. Use fresh machines. Ordinary site staff and public instructions are permitted. Mark vendor hints, unpublished steps, special credentials, custom fixes and prepared machines as assisted. Do not omit a failed first attempt or average dissimilar configurations. Retest changes with new participants and record the affected build.

| Field | Record per attempt |
|---|---|
| Scope | Random trial code, audience, device class, build, instructions version and task |
| Timing | Discovery, download, prerequisites ready, first brief, finish or abandonment, waiting, retries and attempts |
| Result | Task outcomes, first obstacle, assistance, decision and reason |
| Comprehension | Explain the beta, limits, warning, destination and retention in the participant's own words. Record pass, fail or unobserved. |
| Safety | Count and separately investigate any lost warning, unsupported claim, disclosure, wrong record, duplication, stale result or loss. Stop the affected exercise. |
| Recovery | Compare revisions, permissions, invitation expiry and actual data loss with declared objectives |
| Action | Responsible role, disposition, fresh retest cohort and evidence location |

Keep the record local. Exclude names, contact details, passwords, tokens, record contents, prompts, images and audio. Independent usability, clinical review, deployment permission and release approval have separate owners and evidence. Passing one cannot grant another.

## Local observer worksheet

The [scorer](../../evaluation/study/operation.py) is offline. It does not enroll people or make release decisions. Use only synthetic exercises while the review is pending. To try an empty rehearsal, use the command below in a clean private folder. The last command should exit 1 with ten missing starts. Remove no failed attempts.

```sh
mkdir -p build/v1
python3 evaluation/study/operation.py prepare personal macos-arm64 docs/v1/acceptance.md build/v1/example-mac
python3 evaluation/study/operation.py freeze build/v1/example-mac docs/v1/acceptance.md build/v1/example-mac.digest
python3 evaluation/study/operation.py review --cohort build/v1/example-mac docs/v1/acceptance.md build/v1/example-mac.digest
python3 -m unittest discover -s evaluation/study -p test_operation.py
```

For each planned configuration, replace the example sheet with a protected, versioned scope sheet containing only approved technical details. Record checksums for the software and public instructions, locale, device, routing, model ID, task, deployment and prerequisites. Include the previous trial code on a fresh retest. Keep consent and organizer records separate. The tool reads only the sheet's bytes for hashing. Generate a different folder for each independent cohort.

| Audience argument | Platform argument | Before starting |
|---|---|---|
| personal | macos-arm64 or windows-amd64 | Ten slots per platform. Never pool platforms. |
| partner | clinic | Three unrelated clinic teams. Include the phone handoff. |
| clinical | practice | Enter solo or staffed per slot in plan.json. Include both types among the ten. |
| enterprise | linux-arm64, linux-amd64 or kubernetes | Two sites. Set day, recoveryLimit and lossLimit in seconds per site. Assign operator and successor to different people. |

1. Keep rehearsal true for all simulations. Only an authorized study lead could change this flag **before** an approved independent exercise. Set the targets and practice types, run `freeze` before the first observation and keep the plan and digest under separate custody. Use a new receipt path. The example uses an adjacent file for rehearsal only. Never fill missing starts with repeat participants. Pseudonyms cannot prove independence. The organizer must check enrollment, clean machines and the mapping of people and teams across cohorts.
2. In results.json, leave unobserved slots null. For a start replace just that unit's null with a copy of blank.json. Use whole seconds from discovery for elapsed, prerequisites and task milestones. Use null for milestones never reached. Include waiting and repeat attempts in elapsed. Record waiting seconds, retries, material edits and errors as counts. Set outcome to finished, failed, abandoned or stopped. Enter the first task that got in the way or discovery, prerequisites, other or none.
3. Record clean, unfamiliar and publicOnly as true or false. List any help codes from hint, unpublished, credentials, fix and prepared. Score comprehension and recovery as yes, no or unobserved. Record the hash of the protected observation sheet in evidence. Never enter the text of the encounter. Set owner to engineering, clinical, privacy, site or operations. Set disposition to review, retest, investigate or recorded.
4. On a critical incident stop immediately. List the applicable events from warning, claim, disclosure, record, duplicate, stale and loss. A stopped cohort cannot meet the target. For enterprise record who actually completed all three recovery, rollback and retirement tasks in secondOperator using the assigned code. Record measured recoverySeconds and lossSeconds. Reject unverified objectives or different actors across these three tasks in manual review.
5. Before using an observed result, run `review` with one `--cohort FOLDER SCOPE RECEIPT` per cohort. Include all related worksheets together. It checks code reuse, preserves each denominator and shows each site's elapsed and post-prerequisite time. Compare planDigest with the frozen output and check the original scope sheet. Missing observations, a missed target and a stop return exit 1. An invalid worksheet is rejected. The personal median uses all observed unassisted download-to-brief intervals, even if a later step fails. Report the interval count, connection count and verified restores alongside it. The enterprise day applies to deployment. Review all findings, task records and incident dispositions separately before any decision.

The empty example returns 1 with ten missing observations. An explicit stop takes precedence even when other participants meet a numerical target. Use `abandoned` for a participant who leaves without stopping the exercise. If a plan or scope differs, review returns an error without printing any cohort scores. Recover the original files from the custodian and investigate. Do not overwrite the receipt or revise the agreed threshold in response to an observation. Formatting a plan without changing its values is allowed. Scope sheets must match byte for byte.

Use `score FOLDER` for an unverified draft only. It sets `planChecked` to false. In either output, the seconds table pairs each slot with elapsed and waiting time, retries, assistance, edits, errors and outcome. For a site it also shows deployment time after prerequisites, who completed the recovery tasks by role and the measured recovery and loss against that site's targets. These entries contain no names or observation text.

No automatic result can grant authorization, adjudicate clinical errors, verify identity or designate a population as ready.

## Blinded handoff checks

Use the [separate reading procedure](../../evaluation/study/README.md#check-recorded-handoffs) only with permitted materials. U04–06 matched the printed copies from the four 16fa4a1 recovery exercises. All assignments were unanswered. Empty rehearsals, usability proposals and scores from repeated synthetic runs do not count toward any audience target. Keep independent adoption separate from clinical performance and case-level safety review.
