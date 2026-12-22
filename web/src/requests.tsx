import { useRef, useState } from 'react'
import { api } from './api'
import { date, human } from './types'
import type { Work } from './forms'

const queue = '/installation/requests'
const categories: Record<string, string> = {
  access: 'Request a copy of my record',
  correction: 'Request a correction',
  deletion: 'Ask about deletion',
  consent: 'Change or withdraw permission',
  incident: 'Report a privacy or safety incident',
}

type Reference = { receipt: string; state: string }
type Ticket = Reference & {
  category: string
  source: string
  revision: number
  createdAt: string
  updatedAt: string
}
type Desk = { requests: Ticket[]; mailbox: string; revision: number }

function RequestForm({ busy, run, reload }: Work & { reload?: () => Promise<void> }) {
  const [category, choose] = useState('')
  const [reference, saved] = useState<Reference>()
  const pending = useRef('')
  return (
    <>
      <p>Only the selected category goes into the local register. The operator must check identity and authority separately. This request cannot change a record or stop a disclosure.</p>
      <label>
        Request type
        <select value={category} disabled={busy} onChange={e => {
          choose(e.target.value)
          saved(undefined)
          pending.current = ''
        }}>
          <option value="">Select a request</option>
          {Object.entries(categories).map(([value, label]) => <option value={value} key={value}>{label}</option>)}
        </select>
      </label>
      {category === 'incident' && <p role="alert">Contact the responsible team directly for immediate help. This register is not monitored continuously and sends no notifications.</p>}
      {category === 'consent' && <p>Stop sharing new information and contact the operator directly to withdraw permission. Ask what was already sent.</p>}
      <button type="button" disabled={busy || !category || !!reference} onClick={() => run(async () => {
        pending.current ||= crypto.randomUUID().replaceAll('-', '').slice(0, 24)
        saved(await api<Reference>(reload ? queue + '/new' : '/visit/request', 'POST', { category, receipt: pending.current }))
        if (reload) await reload()
      })}>Record request locally</button>
      {reference && <p role="status">Reference <strong className="wrap">{reference.receipt}</strong> · {human(reference.state)}. Keep this number private. Contact the responsible team through an approved channel to follow up.</p>}
    </>
  )
}

export function VisitRequests({ mailbox, ...work }: Work & { mailbox: string }) {
  return (
    <details className="panel">
      <summary>Privacy, corrections and incident reporting</summary>
      <p>{mailbox ? 'The clinic lists this contact for privacy questions. ' + mailbox : 'Ask the front desk for the privacy contact.'} Verify the contact independently. Keep medical information, passwords and visit links out of email.</p>
      <RequestForm {...work} />
    </details>
  )
}

const nextSteps: Record<string, string> = {
  verified: 'I verified identity, authority and the requested scope',
  contained: 'I contained the incident and alerted the responsible leads',
  reviewed: 'I checked policy, escalation, affected copies and required notifications',
  completed: 'I carried out the authorized action and confirmed the outcome',
  declined: 'I documented why the request could not proceed and the review route',
  closed: 'I verified recovery, follow-up and all necessary notifications',
}

function steps(ticket: Ticket) {
  if (ticket.category === 'incident') {
    if (ticket.state === 'received') return ['contained']
    if (ticket.state === 'contained') return ['reviewed']
    if (ticket.state === 'reviewed') return ['closed']
  } else {
    if (ticket.state === 'received') return ['verified', 'declined']
    if (ticket.state === 'verified') return ['reviewed']
    if (ticket.state === 'reviewed') return ['completed', 'declined']
  }
  return []
}

export function ServiceDesk(work: Work) {
  const { busy, run } = work
  const [desk, show] = useState<Desk>()
  const [mail, edit] = useState('')
  const [confirm, review] = useState('')
  const update = (data: Desk) => { show(data); edit(data.mailbox); review('') }
  const reload = async () => update(await api<Desk>(queue))
  return (
    <details className="panel">
      <summary>Privacy requests and incidents</summary>
      <p>Only the primary owner can manage this register. Check it regularly. Save evidence separately and securely. Review each request with the responsible privacy or clinical lead.</p>
      <button type="button" disabled={busy} onClick={() => run(reload)}>{desk ? 'Refresh register' : 'Open register'}</button>
      {desk && <>
        <h3>Privacy contact for visit users</h3>
        <p>Use an approved office mailbox. Leave it empty to show front desk instructions. This never sends email.</p>
        <label>Public office email
          <input type="email" maxLength={160} value={mail} disabled={busy} onChange={e => edit(e.target.value)} />
        </label>
        <button type="button" disabled={busy || desk.mailbox === mail} onClick={() => run(async () =>
          update(await api<Desk>(queue, 'PUT', { revision: desk.revision, mailbox: mail }))
        )}>Save privacy contact</button>
        <h3>Log an offline request or incident</h3>
        <RequestForm {...work} reload={reload} />
        <h3>Open and recently closed requests</h3>
        <p role="status">{desk.requests.length} in the register. Closed entries expire after 30 days. Minimal audit events and earlier backups may remain.</p>
        <p>Verify permissions before acting. Complete the actual work separately. For deletion, check related copies and add an entry to your protected restore checklist. For incidents, contain the problem and follow the local response plan immediately.</p>
        {desk.requests.map(t => <article className="history-row" key={t.receipt}>
          <h4>{human(t.category)} · {human(t.state)}</h4>
          <p className="wrap">{t.receipt} · {human(t.source)}</p>
          <p>Opened {date(t.createdAt, true)} · updated {date(t.updatedAt, true)}</p>
          {steps(t).map(next => {
            const key = t.receipt + next
            return <div key={key}>
              <label>
                <input type="checkbox" disabled={busy} checked={confirm === key} onChange={e => review(e.target.checked ? key : '')} />
                {nextSteps[next]}
              </label>
              {confirm === key && <button type="button" disabled={busy} onClick={() => run(async () =>
                update(await api<Desk>(queue, 'POST', { receipt: t.receipt, next, revision: t.revision, confirm: true }))
              )}>Record as {human(next)}</button>}
            </div>
          })}
        </article>)}
      </>}
    </details>
  )
}
