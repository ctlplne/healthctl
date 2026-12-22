# Organization audit · migration 022

Sign in as the installation owner with clinic mode on. Under **Access log** choose **Check audit integrity and export**. Run Verify audit history. Copy the returned checkpoint to a separate access-controlled monitoring system. Keep its date and deployment with it. Never paste credentials or clinical text there. Periodically repeat with the prior checkpoint. Each attempt records an event. Verify after restoring and before returning the installation to service.

The recent-password download provides newline-delimited JSON. Feed each line with an index into the site's SIEM file collector. Use installation and index as a duplicate key. Each event carries only a timestamp, index, role and allowlisted category. No identifiers or raw activity text. Route the last line to the checkpoint store instead. When more is true, request the next page using the last event index. Do not assume the terminal count equals the last downloaded index. Restrict monitoring access and log retention.

The PostgreSQL trigger records primary owner events, including historical rows present at upgrade. It fingerprints source details and links event commitments in order. Normal updates and standalone deletions of installation audit rows fail. Removing an encounter through its supported deletion flow can remove source rows. The minimal trail retains a deletion entry and a digest. Household and evaluation owners stay separate. The application verifies all retained sources, recorded deletions, sequence and tail in a consistent snapshot. Independent checkpoints are authenticated using a domain-specific submission receipt and survive ordinary key rotation.

A trusted external checkpoint is necessary for rollback detection. This cannot establish accuracy before upgrade, prevent a privileged system operator from altering storage or detect a full host compromise. Do not infer compliance. Keep encrypted backups and protected copies outside the host. On mismatch preserve an isolated snapshot, stop exports, compare the last known good checkpoint and restore under the incident procedure. Reconcile deletions and investigate before reopening access. Never replace the trusted checkpoint with the suspect one.

## Local SIEM file collector · 21 December 2026

Use the following option for an approved local, read-only file collector on a POSIX host. It stages monitoring files and never contacts a network service. The owner or delegated auditor uses personal sign-in and the recent authentication prompt. Protect the browser download, app checkpoint, collector directory and independent checkpoint store separately. Verify the installation identity out of band. This tool validates the file format and sequence. Only the application can authenticate its earlier checkpoint and verify the retained source chain.

1. Allocate a private directory on a filesystem with local advisory locking and atomic rename. Set SPOOL to a **new** directory in a private parent owned by the local collector account. Use a separate one per installation. Keep a protected copy of the mapping between the installation and the generated opaque collector ID. Run once.

```sh
export SPOOL="$HOME/.healthctl-monitoring-practice"
python3 scripts/siem_spool.py "$SPOOL" --init
```

2. On the intended installation, verify the chain against the independently stored checkpoint before every export. For a first enrollment, record the trusted starting checkpoint. In the signed-in UI choose **Download monitoring file** after event 0 for the first page. For later pages, use the last **event index** accepted by the collector. Preserve the original program output. Any failed verification, uncertain provenance or unexpected rollback stops the transfer.
3. Put the file on the protected local host. Set PAGE to the path of the new trusted file. Recheck the last line's checkpoint in the application. Use the command below after verification.

```sh
python3 scripts/siem_spool.py "$SPOOL" --verified-page "${PAGE:?}"
```

4. Configure the site's file collector, running under that local account, to read only `[0-9]*/events.ndjson` beneath SPOOL. Parse one JSON object per line, timestamp from at in UTC and duplicate key from eventId. Index service, installation, index, role and category. Keep receipts and staging directories out of collection. Confirm sample receipt and the last event after a test. A local stage success does not confirm a downstream delivery.
5. Repeat until more is false. Keep completed pages and receipts together for the monitoring retention period. The collector verifies its retained files before each append. An identical retry of the last page makes no second file. Conflicting pages, gaps, unknown fields, unexpected roles, malformed times, changed pages and an incomplete download stop ingestion. Preserve both copies, review the active site and compare the independent cursor and checkpoint. If necessary retry the **same file** after correcting disk space or permissions. Never delete a retained page to get past an error.
6. After disaster recovery, compare the trusted checkpoint and the last ingested event with the restored installation before resuming. A snapshot can predate already ingested events. The incident owner must distinguish the new history from the original using a separate reviewed spool if it diverged. Do not silently reuse event numbers. Offboarding includes revoking the collector account, removing monitored paths, and disposing of retained copies under the approved schedule.

Limits include manual download, one directory per source, no automatic trimming, no remote delivery and no independent product-specific SIEM test. The spool cannot independently establish which service produced a submitted page. Protect the trusted path to the operator. For software checks run `python3 -m unittest discover -s tests -p test_siem_spool.py` and the [private site exercise](site.md).
