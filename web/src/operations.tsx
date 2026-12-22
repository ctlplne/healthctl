import { date } from './types'
import { useState } from 'react'
import { api, download } from './api'
import type { Work } from './forms'

import { RequestLimits, type Limits } from './requestLimits'

type Snapshot = Limits & {
  appVersion: string
  checkedAt: string
  requests: number
  retries: number
  pricing?: Pricing
  p50: number
  p95: number
  failed: number
  queued: number
  running: number
  oldestSeconds: number
  workers?: {busy: number; capacity: number}
  expiredJobs?: number
  unleasedJobs?: number
  unknownOutcomes?: number
  futureJobs?: number
  databaseInUse: number
  databaseLimit: number
  checks: Array<{
    area: string
    state: string
    scope: string
    action: string
    owner: string
    evidence: string
  }>
}

type Pricing = {
  state: 'estimated' | 'empty' | 'unavailable' | 'partial'
  operations: number
  priced: number
  incomplete: number
  subtotalUSD: number | null
}

export function pricingText(pricing?: Pricing) {
  if (pricing?.state === 'empty') return 'No model operations recorded in this period.'
  if (!pricing || pricing.state === 'unavailable' || pricing.subtotalUSD === null ||
      !Number.isFinite(pricing.subtotalUSD) || !pricing.priced)
    return 'Cost unavailable. No price was recorded for these operations.'
  const amount = pricing.subtotalUSD.toFixed(4)
  if (pricing.state === 'estimated' && pricing.operations === pricing.priced && !pricing.incomplete)
    return 'Estimated usage USD ' + amount + '.'
  return 'Subtotal USD ' + amount + ' from ' + pricing.priced + ' of ' + pricing.operations +
    ' operations. Total unavailable. Incomplete cost or usage for ' + pricing.incomplete + '.'
}

export function CheckList({ checks, checkedAt }: Pick<Snapshot,'checks'|'checkedAt'>) {
  const [text, search] = useState('')
  const [role, choose] = useState('')
  const visible = checks.filter(c => !c.area.startsWith('Requests for '))
  const roles = [...new Set(visible.map(c => c.owner))].sort()
  const query = text.trim().toLowerCase()
  const matches = visible.filter(c => (!role || c.owner === role) &&
    [c.area,c.scope,c.owner,c.state,c.action,c.evidence].some(value => value.toLowerCase().includes(query)))
  return <section className="installation-checks" aria-labelledby="installation-checks-title">
    <h3 id="installation-checks-title">Installation checks</h3>
    {checks.some(c => c.area === 'Deployment' && c.state === 'blocked') &&
      <p className="deployment-limit"><strong>Real-world deployment remains blocked.</strong> Fictional exercises can continue.</p>}
    <p>Checked {date(checkedAt, true)}. Use Recheck now after a change. Downloads include every check.</p>
    <div className="check-filters">
      <label>Find a check
        <input type="search" autoComplete="off" value={text} maxLength={120}
          onChange={e => search(e.target.value)} placeholder="Search by area, status or action" />
      </label>
      <label>Responsible role
        <select value={role} onChange={e => choose(e.target.value)}>
          <option value="">All roles</option>
          {roles.map(name => <option key={name} value={name}>{name}</option>)}
        </select>
      </label>
      <button className="secondary" type="button" disabled={!text && !role}
        onClick={() => {choose(''); search('')}}>Clear filters</button>
    </div>
    <p role="status">{matches.length ? matches.length + ' of ' + visible.length + ' checks' : 'No checks match. Try another role or clear the filters.'}</p>
    {matches.map(c => <div className="history-row" key={c.area}>
      <h4>{c.area} · {c.state}</h4>
      <p className="metadata">{c.scope} · {c.owner}</p>
      <p style={{ overflowWrap: 'anywhere' }}>{c.evidence}</p>
      <p>{c.action}</p>
    </div>)}
  </section>
}

type Demand = Pick<Snapshot, 'queued'|'running'|'oldestSeconds'|'workers'|'expiredJobs'|'unleasedJobs'|'unknownOutcomes'|'futureJobs'|'databaseInUse'|'databaseLimit'>

export function CurrentDemand({ snapshot: s }: {snapshot: Demand}) {
  const workers = s.workers
  const known = workers && s.expiredJobs !== undefined && s.unleasedJobs !== undefined &&
    s.unknownOutcomes !== undefined && s.futureJobs !== undefined
  return <section className="demand" aria-labelledby="demand-heading">
    <h3 id="demand-heading">Current demand</h3>
    <p>Main workspace across servers · {s.running} running · {s.queued} queued
      {s.queued > 0 && !s.futureJobs && <> · oldest wait {s.oldestSeconds}s</>}</p>
    <p>This server uses {s.databaseInUse} of {s.databaseLimit || 'unlimited'} database connections.</p>
    {known ? <>
      <p>{workers.capacity
        ? workers.busy + ' of ' + workers.capacity + ' background workers on this server are handling main workspace jobs.'
        : 'No background workers are running on this server.'}</p>
      <p className="metadata">Other journals and direct requests are excluded from the worker count. Check each server separately.</p>
      {!!s.futureJobs && <p className="status">Check the database clock. {s.futureJobs} jobs have future timestamps. Wait and failure figures may be incomplete.</p>}
      {(!!s.unknownOutcomes || !!s.expiredJobs || !!s.unleasedJobs)
        ? <div className="callout" role="status">
            <strong>Review interrupted work</strong>
            <p>{s.expiredJobs} expired claims · {s.unleasedJobs} missing deadlines · {s.unknownOutcomes} lost claims with an unknown outcome in the last 24 hours.</p>
            <p>Check saved histories and provider usage before retrying. A request may already have been processed.</p>
          </div>
        : s.queued > 0 && workers.busy === workers.capacity &&
          <p className="status">Work is waiting. Check other servers, then recheck the oldest wait and provider latency.</p>}
    </> : <p>Worker and interruption details are unavailable on this build.</p>}
  </section>
}

const path = '/installation/operations'

export function Operations({ busy, run }: Work) {
  const [snapshot, show] = useState<Snapshot>()
  const [saved, notice] = useState('')
  async function refresh() {
    notice('')
    try {
      show(await api<Snapshot>(path))
      notice('Daily limit updated. Review the new reservation count.')
    } catch (err) {
      show(undefined)
      notice('The limit was saved. Check the installation again for current usage.')
      throw err
    }
  }
  return (
    <details className="panel">
      <summary>Readiness and operations</summary>
      <p>Check the main workspace without sending any records. This cannot approve clinical use or authorize a deployment.</p>
      <div className="actions">
        <button type="button" disabled={busy} onClick={() => void run(async () => {
          notice('')
          show(undefined)
          show(await api<Snapshot>(path))
        })}>{snapshot ? 'Recheck now' : 'Check installation'}</button>
        <button type="button" className="secondary" disabled={busy}
          onClick={() => void run(() => download(path + '?download=1', 'healthctl-operations.json'))}>
          Download fresh checks
        </button>
      </div>
      {saved && <p role="status">{saved}</p>}
      {snapshot && <>
        <p role="status">Last checked {date(snapshot.checkedAt, true)}. Recheck after each change.</p>
        <p>Running build <code style={{ overflowWrap: 'anywhere' }}>{snapshot.appVersion}</code></p>
        {snapshot.appVersion?.endsWith('+unversioned') && <p>This build has no recorded source revision. Use a verified package for a reproducible test.</p>}
        <h3>Last 24 hours</h3>
        <p>{snapshot.requests} model requests · {snapshot.retries} retries · {snapshot.failed} failed jobs</p>
        <p className="metadata">Jobs and requests are counted separately. Earlier builds could record a saved rejection as a completed job.</p>
        <p>Model operation latency {snapshot.requests ? '· median ' + snapshot.p50 + ' ms · 95th percentile ' + snapshot.p95 + ' ms' : 'unavailable'}</p>
        <p>{pricingText(snapshot.pricing)}</p>
        <p>These figures cover recorded model work in the main workspace. They exclude other profiles and attempts without a recorded operation. Check provider charges separately.</p>
        <CurrentDemand snapshot={snapshot} />
        <RequestLimits limits={snapshot} run={run} busy={busy} refresh={refresh} />
        <CheckList checks={snapshot.checks} checkedAt={snapshot.checkedAt} />
      </>}
    </details>
  )
}

export function RecoveryReview({ busy, run }: Work) {
  const [deletions, removed] = useState(false)
  const [accounts, reviewed] = useState(false)
  const [retention, checked] = useState(false)
  return (
    <section className="panel" aria-labelledby="review-title">
      <h2 id="review-title">Before reopening this backup</h2>
      <p>Only the local owner can sign in. Keep ingress and remote services disconnected. Old links, sessions, connected ChatGPT accounts and pending model requests have been revoked.</p>
      <p>Compare the snapshot with your separate record of changes since backup. Check each profile, diary and clinic record. Remove any data that should stay deleted. Use Clinic to check staff and any saved audit checkpoint. Leave the installation isolated if anything is uncertain.</p>
      <label><input type="checkbox" checked={deletions} onChange={e => removed(e.target.checked)}/> I checked later changes and reapplied all deletions.</label>
      <label><input type="checkbox" checked={accounts} onChange={e => reviewed(e.target.checked)}/> I verified access and removed obsolete accounts.</label>
      <label><input type="checkbox" checked={retention} onChange={e => checked(e.target.checked)}/> I checked retention, provider settings and recovery records.</label>
      <button type="button" disabled={busy || !deletions || !accounts || !retention} onClick={() => void run(async () => {
        await api('/installation/reconciled', 'POST', { deletions, accounts, retention })
        location.replace('/')
      })}>Finish recovery and sign out</button>
    </section>
  )
}
