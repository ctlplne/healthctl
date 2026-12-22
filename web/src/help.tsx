import { useState } from 'react'

const topics = [
  ['First visit without an account for a model', 'Create the local owner. From the journal, try the fictional demo with the sample concern. Answer, review the sources, correct an answer and confirm. Open the brief and check its warnings. Practice with fictional information only.'],
  ['Bring your own model', 'Open Model settings. Choose the service, review its destination and costs, and run Test connection before saving. This sends a nonclinical request. A remote provider sees submitted data. A successful test does not establish clinical quality.'],
  ['ChatGPT plan and API keys', 'Personal loopback installations can offer ChatGPT sign-in. Review the account and plan limits before consenting. Platform API keys use separate billing. Keep secrets in the launcher or the operator’s secret file. Never paste a key into a history.'],
  ['Review a sample report', 'Save the fictional sample below. Start a report visit, attach the text file and inspect the original. Confirm only rows that match. Leave unknown units unresolved. Removing a downloaded file and removing it from a history are separate actions.'],
  ['Slow response or connection failure', 'Check the saved visit before retrying. Submitted answers remain available. Keep one tab open. For a failed request check the destination and quota, then retry deliberately. You can use saved history and authorized exports during an outage.'],
  ['Recover after a restart', 'Open the same installation and sign back in. If the journal is empty, check the workspace, profile and host before creating another visit. Keep your backup passphrase or recovery kit separate from the backup.'],
  ['Restore or reset access', 'Use the launcher to restore a backup into a separate workspace. Compare later deletions and account changes while isolated. Finish recovery from the journal. Reset owner password ends sessions and disconnects subscription accounts.'],
  ['Practice a clinic handoff', 'Choose Evaluate healthctl. Use a separate browser profile for each role. A phone needs a trusted HTTPS address on the clinic network. A loopback address works only on this device. Replace expired links from the desk.'],
  ['Check one answer together', 'After a clinic history is confirmed, the assigned clinician can select Answer to check and approve one request. The visit user opens Questions from your clinician and chooses Refresh request. A reply leaves the record unchanged. To correct the record, open the linked answer and confirm the revised history. Speak to staff directly for anything urgent.'],
  ['Add to a phone', 'Open the trusted HTTPS home page on your own device, then choose Install app or Add to Home Screen in the browser menu if available. Always start from home. Never save a private visit link as a shortcut. The host must be reachable.'],
  ['Daily model request limits', 'Open Readiness and operations, then Check installation. The owner can set a daily cap or pause a task with zero. Retries and repairs count. Reconcile post-backup usage before approving restored limits. Provider spending and subscription limits are separate.'],
  ['Operations and support', 'Open Readiness and operations in the main owner journal. Check backup age, failed jobs and queued work. Review diagnostics before sharing. Keep records, screenshots, credentials and visit links out of support requests.'],
]

export function LocalHelp() {
  const [query, change] = useState('')
  const matches = topics.filter(row => row.join(' ').toLowerCase().includes(query.trim().toLowerCase()))
  return <details className="local-help">
    <summary>Setup and troubleshooting</summary>
    <label>Search local help<input type="search" value={query} autoComplete="off" maxLength={80}
      placeholder="Try backup or connection" onChange={e => change(e.target.value)} /></label>
    <p role="status">{matches.length ? matches.length + ' topics on this installation' : 'No match. Try a shorter term.'}</p>
    {matches.map(([title, text]) => <details key={title}>
      <summary>{title}</summary>
      <p>{text}</p>
    </details>)}
    <a download href="/sample-general.txt">Download a fictional report for practice</a>
  </details>
}
