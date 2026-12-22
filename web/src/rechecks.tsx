import { useEffect, useRef, useState } from 'react'
import { api, RequestError } from './api'
import type { Encounter } from './types'

type Task = {
  id: string
  encounter: string
  visit: string
  patient: string
  task: string
  status: 'scheduled' | 'cancelled' | 'completed' | 'replaced'
  due: string
  on?: string
  simulation: boolean
  history: number
  actor: string
  outdated: boolean
  recipient?: number
  handoff?: boolean
  ended?: boolean
  acceptedFrom?: string
}
type Snapshot = {
  today: string
  revision: number
  labs: number
  measurements: number
  recipients?: Array<{id:number; name:string}>
  saved?: boolean
  tasks: Task[]
}
type Props =
  | { encounter: Encounter; open?: never }
  | { encounter?: never; open: (id: string, patient: string) => void }

function dueText(task: Task, today: string) {
  if (task.status === 'replaced') return 'Earlier task replaced on ' + task.on
  if (task.status !== 'scheduled')
    return (task.status === 'cancelled' ? 'Cancelled' : 'Completed') + ' on ' + task.on
  if (task.outdated) return 'Source changed · review before rescheduling'
  return task.due <= today ? 'Due for recheck' : 'Upcoming'
}

export function Rechecks({ encounter, open }: Props) {
  const [snapshot, show] = useState<Snapshot>()
  const [busy, working] = useState(false)
  const [error, explain] = useState('')
  const [notice, report] = useState('')
  const operation = useRef<AbortController | null>(null)
  const pending = useRef<{ id:string; change:string; creating:boolean } | null>(null)
  const [uncertain, verify] = useState(false)
  useEffect(() => () => operation.current?.abort(), [])
  const [task, nameTask] = useState('')
  const [due, setDue] = useState('')
  const [selected, select] = useState<Task>()
  const [replacing, replace] = useState(false)
  const [on, setOn] = useState('')
  const [recipient, choose] = useState(0)
  const [share, allow] = useState(false)
  const [accept, take] = useState(false)
  const [approve, confirm] = useState(false)
  const path = encounter ? '/encounters/' + encounter.id + '/rechecks' : '/clinic/rechecks'
  const current = snapshot && snapshot.revision === encounter?.revision
  const confirmed = encounter && encounter.confirmedRevision > 0 && encounter.historyRevision === encounter.confirmedRevision
  const named = snapshot?.recipients?.find(r => r.id===recipient)
  const previousRecipient = selected?.ended ? 0 : selected?.recipient || 0
  const ready = approve && (!replacing || recipient !== previousRecipient) && (selected && !replacing ? (!selected.handoff || accept) : (!recipient || Boolean(named && share)))
  const resetPermission = () => {choose(0); allow(false); take(false); confirm(false)}
  const change = async (status?: string) => {
    if (operation.current || (status && (!snapshot || uncertain))) return
    const controller = new AbortController()
    const signal = controller.signal
    operation.current = controller
    working(true)
    explain('')
    report('')
    const checking = !status && pending.current
    const fields = status && snapshot ? {
      status, approve,
      revision: snapshot.revision, measurements: snapshot.measurements, labs: snapshot.labs,
      ...(selected && replacing
        ? { previous: selected.id, expectedRecipient: previousRecipient, share, recipient }
        : selected ? { previous: selected.id, on, acceptHandoff: accept }
        : { task, due, share, recipient }),
    } : undefined
    try {
      let next: Snapshot
      if (fields) {
        const change = JSON.stringify(fields)
        // A reply can be lost even after a successful commit. Keep the same
        // key for an explicitly reviewed retry with identical inputs.
        if (pending.current?.change !== change) pending.current = { id: crypto.randomUUID(), change, creating:status==='scheduled' }
        next = await api<Snapshot>(path, 'POST', { ...fields, requestId:pending.current.id }, { signal })
      } else if (checking) {
        next = await api<Snapshot>(path+'/receipt', 'POST', { requestId:checking.id }, { signal })
      } else {
        next = await api<Snapshot>(path, 'GET', undefined, { signal })
      }
      if (signal.aborted) return
      if (!Array.isArray(next?.tasks) || (checking && typeof next.saved !== 'boolean'))
        throw new Error('The task list was incomplete.')
      if (checking && !next.saved) {
        explain('No receipt found yet. Check the current tasks and refresh again before you decide whether to retry.')
      } else if (checking || fields) {
        pending.current = null
        if (checking) report('Review the current tasks below.')
        if (status === 'scheduled' || (checking && checking.creating)) { nameTask(''); setDue('') }
      }
      verify(false)
      show(next)
    } catch (err) {
      if (signal.aborted) return
      show(undefined)
      if (fields && err instanceof RequestError && err.status >= 400 && err.status < 500 && err.status !== 408)
        pending.current = null
      verify(Boolean(pending.current))
      explain((err instanceof Error ? err.message : 'Recheck list unavailable.') +
        (pending.current ? ' Check the receipt before making another change.' : ' Refresh the list before trying again.'))
    } finally {
      if (!signal.aborted) {
        operation.current = null
        select(undefined); replace(false)
        resetPermission()
        working(false)
      }
    }
  }
  return <details className="panel recheck-list" onToggle={ev => {
    if (ev.currentTarget.open) void change()
    else {
      operation.current?.abort()
      operation.current = null
      working(false); show(undefined); explain(''); report('')
      resetPermission(); select(undefined); replace(false)
      verify(Boolean(pending.current))
    }
  }}>
    <summary>{encounter ? 'Local rechecks for this visit' : 'My assigned rechecks'}</summary>
    <p>Tasks are private to the assigned author unless the author names a colleague and the owner reassigns the visit to that person. No notifications are sent. Dates use UTC. No interval is suggested.</p>
    <button className="secondary" type="button" disabled={busy} onClick={() => void change()}>{uncertain ? 'Check saved change' : 'Refresh rechecks'}</button>
    {notice && <div className="recheck-receipt" role="status"><strong>Your earlier change was saved.</strong> {notice}</div>}
    {error && <p role="alert">{error}</p>}
    {busy && <p role="status">Checking saved tasks…</p>}
    {snapshot && <>
      <p>As of {snapshot.today} · {snapshot.tasks.length} {!encounter && 'open '}{snapshot.tasks.length === 1 ? 'task' : 'tasks'}</p>
      {encounter && !current && <p role="alert">The history changed. Reopen the visit before continuing.</p>}
      {snapshot.tasks.map(item => <section className="history-row" key={item.id}>
        <h3>{item.simulation && 'Fictional · '}{dueText(item, snapshot.today)}</h3>
        <p>{!encounter && <strong>{item.patient} · </strong>}{item.task}</p>
        <p>Planned for {item.due} · {item.actor} · history {item.history}</p>
        {item.handoff && <p><strong>Assigned handoff</strong> · Review the original instruction and current visit before acting.</p>}
        {item.ended && <p role="alert">The handoff permission ended. This task is private again.</p>}
        {item.recipient && !item.handoff && !item.ended && <p>After reassignment only · {snapshot.recipients?.find(r=>r.id===item.recipient)?.name || 'Clinician'} (#{item.recipient})</p>}
        {item.acceptedFrom && <p>Reviewed handoff from {item.acceptedFrom}</p>}
        {open && <button className="secondary" type="button" disabled={busy} onClick={() => open(item.encounter, item.patient)}>Open assigned visit</button>}
        {current && item.status === 'scheduled' && <button type="button" className="secondary" disabled={busy}
          onClick={() => { report(''); select(item); replace(false); setOn(snapshot.today); resetPermission() }}>Review task</button>}
        {current && confirmed && item.status === 'scheduled' && !item.outdated && !item.handoff &&
          ((!item.ended && item.recipient) || Boolean(snapshot.recipients?.length)) &&
          <button type="button" className="secondary" disabled={busy}
            onClick={() => {report(''); select(item); replace(true); resetPermission()}}>Change handoff</button>}
      </section>)}
      {current && (selected || confirmed) && <fieldset disabled={busy} onChange={() => report('')}>
        <legend>{replacing ? 'Change handoff' : selected ? 'Update task' : 'Plan a recheck'}</legend>
        {selected && !replacing ? <>
          <p>{selected.task} · {selected.due}</p>
          {selected.outdated && <p>Only cancellation is available. Review the revised sources before creating a new task.</p>}
          {selected.handoff && <label className="check"><input type="checkbox" checked={accept} onChange={ev => {take(ev.target.checked); confirm(false)}} />I checked the original task and accept responsibility for this outcome.</label>}
          <label>Outcome date<input type="date" max={snapshot.today} value={on} onChange={ev => { setOn(ev.target.value); confirm(false) }} /></label>
        </> : <>
          {selected ? <>
            <p><strong>{selected.task}</strong> · {selected.due}</p>
            <p>{previousRecipient ? 'Current handoff to clinician #' + previousRecipient : 'Currently private'}. The task and due date stay the same. Saving closes the old instruction and saves its replacement together.</p>
          </> : <>
          <label>What to recheck<input autoComplete="off" maxLength={300} value={task} onChange={ev => { nameTask(ev.target.value); allow(false); confirm(false) }} /></label>
          <label>Clinician-selected date<input type="date" value={due} onChange={ev => { setDue(ev.target.value); allow(false); confirm(false) }} /></label>
          </>}
          {(replacing || Boolean(snapshot.recipients?.length)) && <>
            <label>Handoff after reassignment (optional)
              <select value={recipient} onChange={ev => {resetPermission(); choose(Number(ev.target.value))}}>
                <option value={0}>{replacing && previousRecipient ? 'End handoff and keep private' : 'Keep private'}</option>
                {snapshot.recipients?.map(r=><option key={r.id} value={r.id}>{r.name} (#{r.id})</option>)}
              </select>
            </label>
            {named && <>
              <p>This shares the task wording, due date, author and source revision with {named.name} only while assigned to this visit. Your other documents remain private.</p>
              <label className="check"><input type="checkbox" checked={share} onChange={ev=>{allow(ev.target.checked);confirm(false)}} />I authorize this handoff to {named.name} (#{named.id}).</label>
            </>}
          </>}
        </>}
        <label className="check"><input type="checkbox" checked={approve} onChange={ev => confirm(ev.target.checked)} />I reviewed this visit and approve this local task change.</label>
        <div className="actions">
          {selected ? <>
            {replacing ? <button type="button" className="primary" disabled={!ready} onClick={() => void change('replace')}>Save handoff change</button> : <>
            {!selected.outdated && confirmed && <button type="button" className="primary" disabled={!ready || !on} onClick={() => void change('completed')}>Mark completed</button>}
            <button type="button" className="secondary" disabled={!ready || !on} onClick={() => void change('cancelled')}>Cancel recheck</button>
            </>}
            <button type="button" className="secondary" onClick={() => { select(undefined); replace(false); resetPermission() }}>Keep unchanged</button>
          </> : <button type="button" className="primary" disabled={!ready || !task.trim() || !due} onClick={() => void change('scheduled')}>Save local recheck</button>}
        </div>
      </fieldset>}
    </>}
  </details>
}
