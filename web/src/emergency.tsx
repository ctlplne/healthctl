import { useEffect, useRef, useState } from 'react'
import { date } from './types'
import { api } from './api'

const path = '/clinic/emergency'
const reasons = { urgent_cover: 'Urgent cover', unavailable_clinician: 'Assigned clinician unavailable' }

type Entry = {
  id: string
  visit: string
  recipient: string
  reason: keyof typeof reasons
  created: string
  expires: string
  status: string
}
type Summary = {
  demo: boolean
  updated: string
  name: string
  recordNumber: string
  concern: string
  notice: string
  scope: string
  revision: number
  warnings?: { active: boolean; message: string; fromDiary?: boolean; createdAt: string }[]
  facts: { subject: string; status: string; source: string; quote: string }[]
  gaps?: string[]
}

function message(error: unknown) {
  return error instanceof Error ? error.message : 'Could not confirm this action. Refresh emergency access to check its status.'
}

export function EmergencyGrant({ visit, name, candidates }: {
  visit: string
  name: string
  candidates: { id: number; name: string }[]
}) {
  const [recipient, choose] = useState(0)
  const [reason, explain] = useState('')
  const [confirm, approve] = useState(false)
  const [busy, wait] = useState(false)
  const [result, show] = useState('')
  if (!candidates.length) return null
  const grant = async () => {
    wait(true)
    try {
      const reply = await api<{expires: string}>(path, 'POST', { action: 'grant', visit, recipient, reason, confirm })
      show('One read approved until ' + date(reply.expires, true) + '. Keep this session open. Use Emergency access to revoke.')
      window.dispatchEvent(new Event('healthctl:emergency'))
      choose(0)
      explain('')
    } catch (err) { show(message(err)) }
    finally { wait(false); approve(false) }
  }
  return <details>
    <summary>Emergency read for {name}</summary>
    <p>One read of the confirmed summary within 15 minutes. No ongoing assignment. An auditor must review the event.</p>
    <fieldset disabled={busy}>
      <legend>Temporary access</legend>
      <label>Covering clinician
        <select value={recipient} onChange={ev => { choose(Number(ev.target.value)); approve(false) }}>
          <option value={0}>Choose another clinician</option>
          {candidates.map(c => <option key={c.id} value={c.id}>{c.name} · {c.id}</option>)}
        </select>
      </label>
      <label>Emergency reason
        <select value={reason} onChange={ev => { explain(ev.target.value); approve(false) }}>
          <option value="">Choose a reason</option>
          {Object.entries(reasons).map(([code, label]) => <option key={code} value={code}>{label}</option>)}
        </select>
      </label>
      <label className="check"><input type="checkbox" checked={confirm} onChange={ev => approve(ev.target.checked)} />I verified the person, recipient and authorization for this emergency read.</label>
      <button type="button" disabled={!confirm || !reason || !candidates.some(c => c.id === recipient)} onClick={() => void grant()}>Allow one emergency read</button>
    </fieldset>
    {result && <p role="status">{result}</p>}
  </details>
}

function LimitedBrief({ summary: b, close }: {summary: Summary; close: () => void}) {
  return <article className="emergency-summary">
    <h3>Emergency summary · {b.name} · {b.recordNumber}</h3>
    {b.demo && <strong>Fictional practice</strong>}
    <p>Read once · closes in two minutes or when you leave. History {b.revision} · {date(b.updated, true)}</p>
    {b.warnings?.map((w, i) => <p key={i} className="clinic-warning">{w.active ? 'Active' : w.fromDiary ? 'Earlier diary notice · ' + date(w.createdAt, true) : 'Prior'} · {w.message}</p>)}
    <p>{b.notice}</p>
    {b.scope && <p>{b.scope}</p>}
    <h4>Reported concern</h4><p>{b.concern}</p>
    <h4>Confirmed statements</h4>
    <ul>{b.facts.map((f,i) => <li key={i}>{f.subject} · {f.source} · {f.status} · {f.quote}</li>)}</ul>
    {b.gaps?.length ? <><h4>Still unclear</h4><ul>{b.gaps.map((g,i) => <li key={i}>{g}</li>)}</ul></> : null}
    <p>This limited summary excludes assessments, drafts and attachments. Verify the record with the assigned clinician.</p>
    <button type="button" onClick={close}>Close emergency summary</button>
  </article>
}

export function EmergencyAccess({role}: {role: string}) {
  const panel = useRef<HTMLDetailsElement>(null)
  const [list, update] = useState<Entry[]>([])
  const [summary, display] = useState<Summary>()
  const [busy, wait] = useState(false)
  const [error, fail] = useState('')
  const [choice, select] = useState('')
  const visible = useRef(0)
  async function load() {
    if (!panel.current?.open) return
    try { update((await api<{ grants: Entry[] }>(path)).grants) }
    catch (err) { fail(message(err)); update([]) }
  }
  function clear() {
    visible.current++
    display(undefined)
    select('')
  }
  useEffect(() => {
    const refresh = () => void load()
    window.addEventListener('healthctl:emergency',refresh)
    document.addEventListener('visibilitychange',clear)
    window.addEventListener('pagehide',clear)
    return () => {
      window.removeEventListener('healthctl:emergency',refresh)
      document.removeEventListener('visibilitychange',clear)
      window.removeEventListener('pagehide',clear)
    }
  }, [])
  useEffect(() => {
    if (!summary) return
    const timer = setTimeout(clear,120000)
    return () => clearTimeout(timer)
  }, [summary])
  async function act(id: string, action: string, decision?: string) {
    wait(true)
    fail('')
    clear()
    const version = visible.current
    try {
      const response = await api<Summary>(path, 'POST', {id, action, decision, confirm:true})
      if (action === 'read' && panel.current?.open && !document.hidden && version === visible.current) display(response)
    } catch (err) { fail(message(err)) }
    finally { await load(); wait(false) }
  }
  return <details className="panel emergency-access" ref={panel} onToggle={e => {
    if (e.currentTarget.open) void load()
    else {clear();update([])}
  }}>
    <summary>Emergency access</summary>
    <p>{role === 'clinician' ? 'One-time reads only. Confirm the visit reference with the authorizing owner before opening.' : 'Review pending events. Escalation records a decision here. Contact the incident lead separately.'}</p>
    <button type="button" className="secondary" disabled={busy} onClick={()=>{fail('');void load()}}>Refresh emergency access</button>
    {error && <p role="alert">{error}</p>}
    {summary && <LimitedBrief summary={summary} close={clear}/>}
    {!list.length && !busy && <p>No pending events.</p>}
    {list.map(g => <section key={g.id} className="history-row">
      <h3>{reasons[g.reason]} · {g.status}</h3>
      <p className="wrap">{g.recipient} · Visit {g.visit} · {date(g.created, true)} · expires {date(g.expires, true)}</p>
      <fieldset disabled={busy}>
        {role === 'owner' && g.status === 'available' && <button type="button" onClick={()=>void act(g.id,'revoke')}>Revoke emergency read</button>}
        {role === 'clinician' && <>
          <label className="check"><input type="checkbox" checked={choice===g.id} onChange={e=>select(e.target.checked?g.id:'')}/>I verified the visit reference and need this emergency summary.</label>
          <button type="button" disabled={choice!==g.id} onClick={()=>void act(g.id,'read')}>Open once</button>
        </>}
        {role === 'auditor' && g.status !== 'available' && <>
          <label className="check"><input type="checkbox" checked={choice===g.id} onChange={e=>select(e.target.checked?g.id:'')}/>I reviewed this event against the access log.</label>
          <button type="button" disabled={choice!==g.id} onClick={()=>void act(g.id,'review','accepted')}>Record approval</button>
          <button type="button" disabled={choice!==g.id} onClick={()=>void act(g.id,'review','escalated')}>Record escalation</button>
        </>}
      </fieldset>
    </section>)}
  </details>
}
