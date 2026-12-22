# Daily model request limits

Engineering preview · migration 035 · use fictional data only

[Mobile confirmation](screens/request-limits.png)

Open **Readiness and operations** in the main journal and select **Check installation**. Find **Daily model request limits**. Check the task, reservation count, reset time and date last changed. The installation owner can change a limit with recent sign-in. The account administrator can read aggregate status. An ordinary staff account or the owner inside a household profile cannot change these limits.

1. Choose the task and select **Change**. Enter zero to pause it or a positive whole number to set a daily ceiling. Check the displayed remaining allowance. A request might arrive between checking and saving.
2. Review the action and authorize the change for **all workspaces and destinations on this installation**. Save. Changing the input resets the acknowledgment. Removing a limit needs its own selection and confirmation.
3. Select **Recheck now**. Check the task and timestamp. A rejected stale edit requires a fresh check. Changes take effect at the next reservation. Requests already reserved may finish. The service records the task, limit, owner action and revision without a clinical record.
4. If paused, use the saved history or export while waiting. Ask the installation owner to check both the local count and the provider account before any deliberate retry. Do not change recipients to bypass a limit. A new UTC day resets the count, unless restore review or another restriction still blocks the task.

| Task | What consumes a reservation |
|---|---|
| Connection test | Nonclinical format probe. A subsequent fictional interview check uses the interview allowance. |
| Interview | Each model request for a question or extraction, including the fictional interview check, repeated attempts and repairs. |
| Optional assessment | Each request for topics, including a second stability check and its own retries. |
| External transcription | Each separately authorized cloud transcription request. Local recording and written input do not use it. |

The database reserves one request before each attempt. All replicas share the same count. A cancelled request, a failed account lookup, a transport failure, a repair and a reply lost after reservation can each consume a slot. No automatic refund. The scripted demo and local OCR do not use model slots. Profile changes, provider changes and account removal do not reset counts. Old installations start with no new daily ceiling or guessed previous counts. Existing consent, routing and per-operation limits still apply.

The unit is one reservation. It has no fixed token, currency or plan percentage equivalent. Provider settings and an approved allowance are separate. The application cannot see purchases elsewhere, account-wide spending or the remaining fraction of a subscription. No daily setting overrides a provider decision. Standalone command-line tools without the installation database require their own controls. The synthetic ChatGPT evaluator keeps its separate run guard in addition to this database check.

**After restoring a backup**, keep model destinations disconnected. For each cap in the snapshot, requests stay paused until the owner confirms the reconciled limit again. Check the independent change register for any caps set since the snapshot or missing from older archives. Reapply those before reconnecting. If the restored count is three, the cap was ten and two later requests were made elsewhere, set eight to allow at most five more today. Use zero when uncertain. Revisit the approved daily amount after midnight UTC. A database clock behind its stored reservation day blocks work until corrected. Never move the clock to gain requests.

## Read a local operations report

Use **Readiness and operations → Check installation → Current demand**. [Desktop](screens/queue-demand-desktop.png) · [Phone](screens/queue-demand-mobile.png). The main workspace queue, wait and running totals span servers. A direct request can count as running without using a background worker. The worker line counts only main workspace jobs on the responding process and its live background capacity. Other journals can use the same pool without being counted here. A low number alone does not establish free capacity. Operator checks do not start work or send a model request.

1. If all local workers are busy and jobs wait, inspect the other servers and the oldest wait. Compare model latency and the provider allowance before adding capacity.
2. Inspect the **Job queue** check. An expired claim is a running task whose deadline passed. An older running job can lack a deadline. Check database reachability, clocks and worker health. Use **Recheck now**. Future timestamps make wait and failure figures unreliable.
3. If a server stopped mid-request, check the saved history and provider usage first. A request may have reached the destination. Do not replay a batch, edit a deadline or assume no cost. After recovery, the person can choose a deliberate retry. A later success leaves the original interruption visible for the rolling 24-hour window.
4. The version 1 download adds workers.busy, workers.capacity, expiredJobs, unleasedJobs, unknownOutcomes and futureJobs. Treat missing fields as unavailable. The unknown-outcome count is a subset of failures. It covers expired claims closed by recovery. Other failures can also consume allowance. Starting with the job reporting correction, a saved recoverable rejection counts as a failed job. Earlier completed rows were not reclassified. One job can make several provider attempts, and a connection probe is outside the encounter queue.

See [one filtered backup check](screens/check-owner.png). Under **Installation checks**, use **Responsible role** to show one role's checks. **Find a check** matches area, scope, status, evidence, role and action. The filter runs locally and resets on a new check. **Clear filters** shows the full list. Review the time displayed above the checks. **Download fresh checks** requests the complete current report even if you have selected one role. The report never authorizes clinical use or deployment. A blocked deployment stays visible when filtering.

**Recorded model work by task** covers recorded operations in the main workspace over a rolling 24 hours. Migration 038 adds separate groups for connection testing, the fictional interview check and separately authorized external transcription. The two connection steps consume different reservations. Local dictation and demonstrations stay outside these remote request counts. The additional groups do not contribute to the encounter qualification page. Earlier installations did not record them and cannot reconstruct historical totals. A failure can occur without a transport request. Earlier records remain in an unknown group. Timing, retries, repairs, incomplete usage and priced subtotals cover only recorded operations. They cannot reconcile all reservations or certify model quality. The operations download omits prompts, endpoints, account names, visit IDs and text.

The JSON report has a pricing object. Use its state, operations, priced, incomplete and subtotalUSD together. The legacy estimatedUSD field sums available prices and can be zero when no prices are known.

| State | Interpretation |
|---|---|
| empty | No recorded operation during this period. Subtotal is null. |
| unavailable | Operations were recorded without prices. Subtotal is null. |
| partial | At least one price is present. Incomplete usage or missing prices prevent a total. |
| estimated | Every recorded operation has complete usage and an estimated price. Zero can be an actual estimate. |

For subscription testing, check the plan's own usage controls separately. An estimate cannot establish the remaining percentage. Wait for confirmed authorization before any new test.

## Synthetic checks

```sh
go test -race ./internal/provider -run '^TestLimit'
python3 scripts/test_postgres.py 'Test(RequestLimits|Operations|OperationsPricing|ConnectionAccounting|EncounterUsage)Postgres'
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19756 python3 scripts/verify.py operations
HEALTHCTL_MODEL_FREE=1 CLINICAL_QA_PORT=19744 python3 scripts/verify.py limits
```

The fixture transport simulates a repair and a server retry. The database test contends for five remaining reservations from 24 goroutines. The browser checks the owner workflow and the account administrator's read-only view.
