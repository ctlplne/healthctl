# Worker ownership across replicas

Local implementation decision, 2026-12-21. Extends 0006.

Use PostgreSQL time and a per-attempt lease. Preserve the existing queued jobs and resume legacy interrupted rows without a lease. Never reissue a new-style call automatically after an uncertain outcome. Fence writes on revision, attempt and current lease. Starting another process cannot invalidate a current lease. Keep the provider outside the database transaction. Leave the submitted history available for a deliberate retry.

Direct requests now reserve their own running attempt before dispatch. Background requests reserve a queued row. Reservation and startup recovery both lock the saved encounter. Recovery checks the job list after obtaining the lock. Any attempt lost before reservation can be recovered without dispatch. A write that waits on the encounter must pass the expiry and visit-session checks again at completion. An interrupted call or a revoked queued task can leave an incomplete history. Workers reconcile that state only while the revision still matches and no active reservation exists. Never automatically replace a closed attempt. The interface warns of possible usage on a deliberate retry. See [J17–19](../v1/runs.md).

## Outcome recording · 21 December 2026

A durable failure state is still a failed job. Save the encrypted revision and close its exact claim in one transaction. Only store the fixed reason `task_failed` for that outcome. Preserve the separate `outcome_unknown` code for recovery after expiry. Do not rewrite old completions. Server-local background use excludes direct calls. Cross-server queue counters cover the main workspace only. See the [operating instructions](../v1/request-limits.md#read-a-local-operations-report).
