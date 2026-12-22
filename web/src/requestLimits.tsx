import { useState } from 'react'
import { api } from './api'
import { date } from './types'
import type { Work } from './forms'

const tasks = {
  interview: 'Interview',
  assessment: 'Optional assessment',
  probe: 'Connection test',
  transcription: 'External transcription',
}
type Window = {
  task: keyof typeof tasks
  limit: number | null
  reserved: number
  revision: number
  review: boolean
  resets: string
  changedAt?: string
}
type Activity = {
  purpose?: 'connection' | 'encounter' | 'dictation'
  task: keyof typeof tasks | 'unknown'
  operations: number
  requests: number
  failures: number
  retries: number
  repairs: number
  incomplete: number
  pricedSubtotalUSD: number | null
  medianMs: number
  p95Ms: number
  latest: string
}
export type Limits = { windows: Window[]; taskActivity: Activity[]; canSetLimits: boolean }

function LimitForm({ item, run, busy, refresh }: Work & { item: Window; refresh: () => Promise<void> }) {
  const [value, setValue] = useState(String(item.limit ?? ''))
  const [unset, setUnset] = useState(false)
  const [confirmed, setConfirmed] = useState(false)
  const valid = unset || (/^(0|[1-9][0-9]{0,9})$/.test(value) && Number(value) <= 1_000_000_000)
  const changed = item.review || (unset ? item.limit !== null : item.limit !== Number(value))
  const task = tasks[item.task]
  const remaining = Math.max(0, Number(value) - item.reserved)
  const action = unset ? 'remove the local daily limit' : Number(value) === 0 ? 'pause new requests' :
    'set the daily limit to ' + value + ' requests'
  return (
    <details>
      <summary>Change {task.toLowerCase()} limit</summary>
      <fieldset disabled={busy}>
        <legend>{task} · installation owner</legend>
        <label>Daily request limit for {task.toLowerCase()}
          <input type="text" autoComplete="off" inputMode="numeric" disabled={unset}
            value={value} maxLength={10} onChange={ev => { setConfirmed(false); setValue(ev.target.value) }} />
        </label>
        {item.limit !== null && <label><input type="checkbox" checked={unset}
          onChange={ev => { setConfirmed(false); setUnset(ev.target.checked) }} /> Remove this daily limit</label>}
        <p>{!valid ? 'Enter a whole number from 0 to 1,000,000,000.' :
          unset ? 'This installation will no longer cap this task by day. Provider charges can still apply.' :
          remaining ? remaining + ' requests would remain today at the displayed usage.' :
          'New requests will pause. Already reserved work may finish.'}</p>
        {item.review && <p>Reconcile requests since backup. Choose zero if the number remaining is uncertain.</p>}
        {valid && changed && <label><input type="checkbox" checked={confirmed}
          onChange={ev => setConfirmed(ev.target.checked)} /> I authorize this installation to {action} for {task.toLowerCase()} across all workspaces.</label>}
        <button className="secondary" type="button" disabled={!valid || !changed || !confirmed || busy}
          onClick={() => {
            setConfirmed(false)
            run(async () => {
              await api('/installation/request-limit', 'PUT', {
                task: item.task, revision: item.revision, confirm: true, unset, limit: unset ? null : Number(value),
              })
              await refresh()
            })
          }}>Save {task.toLowerCase()} limit</button>
      </fieldset>
    </details>
  )
}

export function RequestLimits({ limits, run, busy, refresh }: Work & { limits: Limits; refresh: () => Promise<void> }) {
  if (!limits.windows?.length) return null
  return (
    <section className="request-limits" aria-labelledby="request-limits-title">
      <h3 id="request-limits-title">Daily model request limits</h3>
      <p>Across all workspaces and destinations on this installation. A request counts when reserved, even if it fails. Each retry, repair or second assessment needs a separate reservation. A connection test can also use the interview allowance.</p>
      <p>Zero pauses the task. Counts reset at midnight UTC, next reset {date(limits.windows[0].resets, true)}. Changing a limit keeps today’s count. Local demos use no requests. These limits cannot measure subscription percentages or guarantee a spending cap.</p>
      {!limits.canSetLimits && <p>Read only. Only the installation owner can change limits after recovery review.</p>}
      {limits.windows.map(item => <div key={item.task} className="history-row">
        <h4>{tasks[item.task]}</h4>
        <p>{item.reserved} reserved · {item.limit === null ? 'No daily limit' : 'Daily limit ' + item.limit}
          {item.review ? ' · Paused for review' : item.limit !== null && item.reserved >= item.limit ? ' · Paused' : ''}</p>
        {item.changedAt && <p>Last changed {date(item.changedAt, true)}</p>}
        {limits.canSetLimits && <LimitForm key={item.revision} item={item} run={run} busy={busy} refresh={refresh} />}
      </div>)}
      {limits.taskActivity?.length > 0 && <details>
        <summary>Recorded model work by task</summary>
        <p>Main workspace operations in the last 24 hours. The fictional interview check uses the interview allowance. Setup and external dictation are shown separately from visits. Earlier versions did not record these extra operations. A returned proposal does not qualify a task.</p>
        {limits.taskActivity.map(a => <div key={(a.purpose || 'encounter')+a.task} className="history-row">
          <h4>{a.purpose === 'connection' && a.task === 'interview' ? 'Fictional interview check' : a.task === 'unknown' ? 'Earlier operations without a task label' : tasks[a.task]}</h4>
          <p>{a.operations} operations · {a.requests} requests · {a.failures} failed operations · {a.retries} retries including {a.repairs} repairs</p>
          <p>Median {a.medianMs} ms · 95th percentile {a.p95Ms} ms · Last activity {date(a.latest, true)}</p>
          <p>{a.pricedSubtotalUSD === null ? 'Cost unavailable' : 'Priced subtotal USD ' + a.pricedSubtotalUSD.toFixed(4)} · {a.incomplete} operations with incomplete cost or usage</p>
        </div>)}
      </details>}
    </section>
  )
}
