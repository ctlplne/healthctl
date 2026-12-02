import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'
import { api, download, RequestError, setReauthHandler, updateToken } from './api'
import { BriefBody, type Brief } from './handoff'
import { EncounterPage } from './encounter'
import { ReauthDialog } from './reauth'
import { completenessLine, HistoryCompleteness } from './redflags'
import { ReportBody } from './report'
import { Brand, Callout, Notice } from './shared'
import type { Completeness } from './records'
import { date, type Encounter, type Fields, type Provider, type Report, type Session } from './types'

// Clinic mode screens. The server decides what each sign-in may do; these
// screens only show what that sign-in is allowed to reach.

export type Role = 'owner' | 'staff' | 'clinician' | 'patient'
type Patient = { id: string; name: string; recordNumber?: string; birthYear?: number; abha?: string }
type DayVisit = {
  visitId: string
  patient: Patient
  startedAt: string
  status: 'not_started' | 'in_progress' | 'confirmed'
  linkActive: boolean
  encounterId?: string
  concern?: string
  answeredBy?: string
  scopeReason?: string
  warnings?: { message: string; level?: string }[]
  completeness?: Completeness
}
type Link = { visitId: string; patientId: string; token: string; expiresAt: string }
type Account = { id: number; username: string; role: string; displayName: string }
type AuditEvent = { at: string; actor: string; event: string; encounterId: string; patientId: string }

const statusLabel = { not_started: 'Not started', in_progress: 'In progress', confirmed: 'Confirmed by the patient' }
const describe = (err: unknown) => (err instanceof Error ? err.message : 'The request could not be completed.')
const today = () => new Date().toISOString().slice(0, 10)
export const visitUrl = (token: string, origin = location.origin) => origin + '/visit#' + token

function useAction() {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState('')
  const run = useCallback(async (job: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try {
      await job()
    } catch (err) {
      setError(describe(err))
    } finally {
      setBusy(false)
    }
  }, [])
  return { busy, error, run, setError }
}

function useReauth() {
  const [reauth, setReauth] = useState<((ok: boolean) => void) | null>(null)
  useEffect(() => {
    setReauthHandler(() => new Promise<boolean>((resolve) => setReauth(() => resolve)))
    return () => setReauthHandler(null)
  }, [])
  return reauth ? (
    <ReauthDialog
      onDone={(ok) => {
        reauth(ok)
        setReauth(null)
      }}
    />
  ) : null
}

export function ClinicApp({ session }: { session: Session }) {
  const role = (session.role || 'owner') as Role
  const { busy, error, run } = useAction()
  const reauth = useReauth()
  const [open, setOpen] = useState<DayVisit | null>(null)
  const desk = role !== 'clinician',
    clinical = role !== 'staff'
  return (
    <>
      <a href="#main-content" className="skip">
        Skip to content
      </a>
      <header className="clinic-header">
        <Brand name={session.displayName} />
        <p className="status">
          {role === 'owner' ? 'Owner' : role === 'staff' ? 'Front desk' : 'Clinician'}
          {session.accountName ? ' · ' + session.accountName : ''}
        </p>
        <div className="actions">
          {role === 'owner' && (
            <a className="secondary" href="/">
              Back to my workspace
            </a>
          )}
          <button
            className="secondary"
            disabled={busy}
            onClick={() =>
              void run(async () => {
                await api('/logout', 'POST')
                location.assign('/')
              })
            }
          >
            Sign out
          </button>
        </div>
      </header>
      <main id="main-content" className="clinic">
        <h1>Clinic</h1>
        {error && <p role="alert">{error}</p>}
        {open ? (
          <VisitHistory visit={open} name={session.displayName} onBack={() => setOpen(null)} />
        ) : (
          <>
            {desk && <FrontDesk />}
            <Day clinical={clinical} desk={desk} onOpen={setOpen} />
            {role === 'owner' && <PatientRecords />}
            {role === 'owner' && <Accounts />}
            {role === 'owner' && <AccessLog />}
          </>
        )}
      </main>
      {reauth}
    </>
  )
}

function LinkPanel({ link, name }: { link: Link; name: string }) {
  const url = visitUrl(link.token)
  const [copied, setCopied] = useState(false)
  return (
    <Callout title={'Visit link for ' + name}>
      <p>
        Give this link to the patient, or open it on a clinic device. It works until{' '}
        {date(link.expiresAt, true)} and for this visit only. It is shown once: issue a new link if it is
        lost.
      </p>
      <p>
        <code className="visit-link">{url}</code>
      </p>
      <div className="actions">
        <button
          type="button"
          className="secondary"
          onClick={() => void navigator.clipboard?.writeText(url).then(() => setCopied(true))}
        >
          {copied ? 'Copied' : 'Copy link'}
        </button>
        <a className="primary" href={url}>
          Start on this device
        </a>
      </div>
      <p className="status">
        Starting on this device signs you out here, so the patient cannot reach the front desk screens.
      </p>
    </Callout>
  )
}

function FrontDesk() {
  const { busy, error, run } = useAction()
  const [name, setName] = useState(''),
    [recordNumber, setRecordNumber] = useState(''),
    [birthYear, setBirthYear] = useState(''),
    [abha, setAbha] = useState(''),
    [query, setQuery] = useState(''),
    [patients, setPatients] = useState<Patient[]>([]),
    [link, setLink] = useState<{ link: Link; name: string } | null>(null)
  const search = useCallback(async (q: string) => {
    setPatients((await api<{ patients: Patient[] }>('/clinic/patients?q=' + encodeURIComponent(q))).patients)
  }, [])
  useEffect(() => {
    void search('').catch(() => {})
  }, [search])
  const start = (p: Patient) =>
    run(async () => {
      setLink({ link: await api<Link>('/clinic/visits', 'POST', { patientId: p.id, day: today() }), name: p.name })
      window.dispatchEvent(new Event('healthctl:day-changed'))
    })
  const register = (ev: FormEvent) => {
    ev.preventDefault()
    void run(async () => {
      const { patient } = await api<{ patient: Patient }>('/clinic/patients', 'POST', {
        name: name.trim(),
        recordNumber: recordNumber.trim(),
        birthYear: Number(birthYear) || 0,
        abha: abha.trim(),
      })
      setAbha('')
      setName('')
      setRecordNumber('')
      setBirthYear('')
      await search(query)
      setLink({ link: await api<Link>('/clinic/visits', 'POST', { patientId: patient.id, day: today() }), name: patient.name })
      window.dispatchEvent(new Event('healthctl:day-changed'))
    })
  }
  return (
    <section className="panel" aria-labelledby="desk-heading">
      <h2 id="desk-heading">Front desk</h2>
      {error && <p role="alert">{error}</p>}
      {link && <LinkPanel link={link.link} name={link.name} />}
      <form onSubmit={register}>
        <h3>Register a patient and start a visit</h3>
        <label>
          Patient’s name
          <input type="text" autoComplete="off" required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label>
          Hospital record number (optional)
          <input type="text" autoComplete="off" maxLength={60} value={recordNumber} onChange={(e) => setRecordNumber(e.target.value)} />
        </label>
        <label>
          Year of birth (optional)
          <input className="short-input" type="number" min={1900} max={new Date().getFullYear()} value={birthYear} onChange={(e) => setBirthYear(e.target.value)} />
        </label>
        <label>
          ABHA number or address (optional)
          <input type="text" autoComplete="off" maxLength={80} value={abha} onChange={(e) => setAbha(e.target.value)} />
          <small>Kept as typed. It is not checked with ABDM.</small>
        </label>
        <button className="primary" disabled={busy || !name.trim()}>
          Register and start visit
        </button>
      </form>
      <h3>Start a visit for a registered patient</h3>
      <label>
        Search by name or record number
        <input
          type="search"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            void search(e.target.value).catch(() => {})
          }}
        />
      </label>
      {patients.length ? (
        <ul className="clinic-list">
          {patients.slice(0, 20).map((p) => (
            <li key={p.id}>
              <span>
                {p.name}
                {p.recordNumber ? ' · ' + p.recordNumber : ''}
                {p.birthYear ? ' · born ' + p.birthYear : ''}
                {p.abha ? ' · ABHA ' + p.abha : ''}
              </span>
              <button type="button" className="secondary" disabled={busy} onClick={() => void start(p)}>
                Start visit for {p.name}
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">No patients match.</p>
      )}
    </section>
  )
}

function Day({ clinical, desk, onOpen }: { clinical: boolean; desk: boolean; onOpen: (v: DayVisit) => void }) {
  const { busy, error, run } = useAction()
  const [date, setDate] = useState(today()),
    [visits, setVisits] = useState<DayVisit[]>([]),
    [link, setLink] = useState<{ link: Link; name: string } | null>(null)
  const load = useCallback(
    () => run(async () => setVisits((await api<{ visits: DayVisit[] }>('/clinic/day?date=' + date)).visits)),
    [date, run],
  )
  useEffect(() => {
    void load()
    const again = () => void load()
    window.addEventListener('healthctl:day-changed', again)
    return () => window.removeEventListener('healthctl:day-changed', again)
  }, [load])
  return (
    <section className="panel" aria-labelledby="day-heading">
      <h2 id="day-heading">{clinical ? 'Histories for the day' : 'Visits for the day'}</h2>
      <div className="actions">
        <label>
          Day
          <input type="date" value={date} onChange={(e) => setDate(e.target.value || today())} />
        </label>
        <button type="button" className="secondary" disabled={busy} onClick={() => void load()}>
          Refresh
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      {link && <LinkPanel link={link.link} name={link.name} />}
      {visits.length ? (
        <table className="clinic-day">
          <thead>
            <tr>
              <th scope="col">Patient</th>
              <th scope="col">History</th>
              {clinical && <th scope="col">Warnings</th>}
              {clinical && <th scope="col">Completeness</th>}
              <th scope="col">Actions</th>
            </tr>
          </thead>
          <tbody>
            {visits.map((v) => (
              <tr key={v.visitId}>
                <th scope="row">
                  {v.patient.name}
                  {v.patient.recordNumber && <small> · {v.patient.recordNumber}</small>}
                </th>
                <td>
                  {statusLabel[v.status]}
                  {clinical && v.concern && <small className="clinic-concern">“{v.concern}”</small>}
                  {clinical && v.answeredBy && <small> Answered by the patient’s {v.answeredBy}.</small>}
                  {clinical && v.scopeReason && <small> Outside the interview’s scope.</small>}
                </td>
                {clinical && (
                  <td>
                    {v.warnings?.length ? (
                      <strong className="clinic-warning">
                        {v.warnings.length} urgent {v.warnings.length === 1 ? 'warning' : 'warnings'}
                      </strong>
                    ) : v.encounterId ? (
                      'None shown'
                    ) : (
                      ''
                    )}
                  </td>
                )}
                {clinical && <td>{v.completeness?.expected ? completenessLine(v.completeness) : ''}</td>}
                <td>
                  {clinical && v.encounterId && (
                    <button type="button" className="secondary" onClick={() => onOpen(v)}>
                      Open history for {v.patient.name}
                    </button>
                  )}
                  {desk && (
                    <button
                      type="button"
                      className="text-button"
                      disabled={busy}
                      onClick={() =>
                        void run(async () =>
                          setLink({ link: await api<Link>('/clinic/visits/' + v.visitId + '/link', 'POST'), name: v.patient.name }),
                        )
                      }
                    >
                      New link for {v.patient.name}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <p className="muted">No visits on this day.</p>
      )}
    </section>
  )
}

// VisitHistory is the clinician's read-only view of one history.
function VisitHistory({ visit, name, onBack }: { visit: DayVisit; name: string; onBack: () => void }) {
  const { busy, error, run } = useAction()
  const [report, setReport] = useState<Report | null>(null),
    [brief, setBrief] = useState<Brief | null>(null),
    [e, setEncounter] = useState<Encounter | null>(null)
  const id = visit.encounterId!
  useEffect(() => {
    void run(async () => {
      const [encounter, b, r] = await Promise.all([
        api<Encounter>('/encounters/' + id),
        api<Brief>('/encounters/' + id + '/brief'),
        api<Report>('/encounters/' + id + '/report'),
      ])
      setEncounter(encounter)
      setBrief(b)
      setReport(r)
    })
  }, [id, run])
  return (
    <section className="panel" aria-labelledby="history-heading">
      <button type="button" className="text-button" onClick={onBack}>
        Back to the day’s histories
      </button>
      <h2 id="history-heading">History for {visit.patient.name}</h2>
      <p className="status">
        Read only. Reported by the patient{visit.answeredBy ? '’s ' + visit.answeredBy : ''} to software and not verified.
        Opening this history is recorded.
      </p>
      {error && <p role="alert">{error}</p>}
      {!report && !error && <p role="status">Opening the history…</p>}
      {e && brief && (
        <article className="report-document clinician-brief">
          <BriefBody b={brief} e={e} name={name} />
        </article>
      )}
      {e && <HistoryCompleteness c={e.completeness} />}
      {report && (
        <details>
          <summary>Full report in the patient’s words</summary>
          <ReportBody e={report} name={name} />
        </details>
      )}
      <div className="actions">
        <button type="button" className="secondary" disabled={busy} onClick={() => void run(() => download('/encounters/' + id + '/export', 'healthctl.json'))}>
          Download JSON
        </button>
        <button type="button" className="secondary" disabled={busy} onClick={() => void run(() => download('/encounters/' + id + '/fhir', 'healthctl-r4.json'))}>
          Download FHIR
        </button>
        <button type="button" className="secondary" disabled={busy} onClick={() => void run(() => download('/encounters/' + id + '/abdm', 'healthctl-abdm-opconsult.json'))}>
          Download ABDM record
        </button>
      </div>
    </section>
  )
}

// PatientRecords lets the owner delete a patient's record. The server asks
// for a recent password and removes the visits and histories with it.
function PatientRecords() {
  const { busy, error, run } = useAction()
  const [query, setQuery] = useState(''),
    [patients, setPatients] = useState<Patient[] | null>(null),
    [confirming, setConfirming] = useState(''),
    [done, setDone] = useState('')
  const search = (q: string) =>
    run(async () => setPatients((await api<{ patients: Patient[] }>('/clinic/patients?q=' + encodeURIComponent(q))).patients))
  return (
    <section className="panel" aria-labelledby="records-heading">
      <h2 id="records-heading">Patient records</h2>
      <p>
        Delete a record when a patient asks, or when the clinic no longer needs it. This removes the patient’s name
        and identifiers, every visit and every history taken for them. It cannot be undone. The access log keeps who
        deleted a record and when, and nothing about the patient.
      </p>
      {error && <p role="alert">{error}</p>}
      {done && <p role="status">{done}</p>}
      <form
        onSubmit={(ev) => {
          ev.preventDefault()
          setDone('')
          void search(query)
        }}
      >
        <label>
          Find a record by name, record number or ABHA
          <input type="search" value={query} onChange={(e) => setQuery(e.target.value)} />
        </label>
        <button className="secondary" disabled={busy}>
          Find records
        </button>
      </form>
      {patients &&
        (patients.length ? (
          <ul className="clinic-list">
            {patients.slice(0, 20).map((p) => (
              <li key={p.id}>
                <span>
                  {p.name}
                  {p.recordNumber ? ' · ' + p.recordNumber : ''}
                  {p.birthYear ? ' · born ' + p.birthYear : ''}
                </span>
                {confirming === p.id ? (
                  <span className="actions">
                    <button
                      type="button"
                      className="danger-button"
                      disabled={busy}
                      onClick={() =>
                        void run(async () => {
                          const out = await api<{ histories: number }>('/clinic/patients/' + p.id, 'DELETE')
                          setConfirming('')
                          setPatients((list) => (list || []).filter((x) => x.id !== p.id))
                          setDone('Deleted the record for ' + p.name + ', with ' + out.histories + (out.histories === 1 ? ' history.' : ' histories.'))
                          window.dispatchEvent(new Event('healthctl:day-changed'))
                        })
                      }
                    >
                      Yes, delete everything for {p.name}
                    </button>
                    <button type="button" className="secondary" disabled={busy} onClick={() => setConfirming('')}>
                      Keep the record
                    </button>
                  </span>
                ) : (
                  <button type="button" className="text-button" disabled={busy} onClick={() => setConfirming(p.id)}>
                    Delete record for {p.name}
                  </button>
                )}
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">No records match.</p>
        ))}
    </section>
  )
}

function Accounts() {
  const { busy, error, run } = useAction()
  const [accounts, setAccounts] = useState<Account[]>([]),
    [username, setUsername] = useState(''),
    [displayName, setDisplayName] = useState(''),
    [password, setPassword] = useState(''),
    [role, setRole] = useState('staff')
  useEffect(() => {
    void run(async () => setAccounts((await api<{ accounts: Account[] }>('/clinic/accounts')).accounts))
  }, [run])
  const add = (ev: FormEvent) => {
    ev.preventDefault()
    void run(async () => {
      setAccounts((await api<{ accounts: Account[] }>('/clinic/accounts', 'POST', { username: username.trim(), displayName: displayName.trim(), password, role })).accounts)
      setUsername('')
      setDisplayName('')
      setPassword('')
    })
  }
  return (
    <section className="panel" aria-labelledby="accounts-heading">
      <h2 id="accounts-heading">Staff and clinician accounts</h2>
      <p>
        Front desk accounts register patients and start visits. Clinician accounts read histories and cannot change them.
        Neither can reach your own workspace, settings or keys.
      </p>
      {error && <p role="alert">{error}</p>}
      {accounts.length ? (
        <ul className="clinic-list">
          {accounts.map((a) => (
            <li key={a.id}>
              <span>
                {a.displayName} · {a.username} · {a.role === 'staff' ? 'Front desk' : 'Clinician'}
              </span>
              <button
                type="button"
                className="text-button"
                disabled={busy}
                onClick={() => void run(async () => setAccounts((await api<{ accounts: Account[] }>('/clinic/accounts/' + a.id, 'DELETE')).accounts))}
              >
                Remove {a.displayName}
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">No accounts yet.</p>
      )}
      <form onSubmit={add}>
        <h3>Add an account</h3>
        <label>
          Name shown
          <input type="text" autoComplete="off" required maxLength={80} value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
        </label>
        <label>
          Username
          <input type="text" autoComplete="off" required minLength={2} maxLength={80} value={username} onChange={(e) => setUsername(e.target.value)} />
        </label>
        <label>
          Password (at least 12 characters)
          <input type="password" autoComplete="new-password" required minLength={12} value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        <label>
          Kind of account
          <select value={role} onChange={(e) => setRole(e.target.value)}>
            <option value="staff">Front desk</option>
            <option value="clinician">Clinician</option>
          </select>
        </label>
        <button className="primary" disabled={busy}>
          Add account
        </button>
      </form>
    </section>
  )
}

function AccessLog() {
  const { error, run } = useAction()
  const [events, setEvents] = useState<AuditEvent[] | null>(null)
  return (
    <section className="panel" aria-labelledby="log-heading">
      <h2 id="log-heading">Access log</h2>
      <p>Who signed in, started a visit, or opened a history. The newest 500 entries.</p>
      {error && <p role="alert">{error}</p>}
      <button type="button" className="secondary" onClick={() => void run(async () => setEvents((await api<{ events: AuditEvent[] }>('/clinic/audit')).events))}>
        {events ? 'Refresh the log' : 'Show the log'}
      </button>
      {events && (
        <table className="clinic-day">
          <thead>
            <tr>
              <th scope="col">When</th>
              <th scope="col">Who</th>
              <th scope="col">What</th>
            </tr>
          </thead>
          <tbody>
            {events.map((ev, i) => (
              <tr key={i}>
                <td>{date(ev.at, true)}</td>
                <td>{ev.actor}</td>
                <td>
                  {ev.event}
                  {ev.encounterId && <small> · history {ev.encounterId.slice(0, 8)}</small>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

// ---- the patient's side ----

type VisitInfo = {
  visitId: string
  patientName: string
  suggestedAge: number
  encounterId: string
  provider: Provider
  destination: string
  linkExpiresAt: string
  consent: { version: string; lines: string[] }
}

// VisitApp is what a patient sees after opening a visit link: an intake form,
// then the interview and review for that one history.
export function VisitApp() {
  const { busy, error, run, setError } = useAction()
  const [session, setSession] = useState<Session | null>(null),
    [info, setInfo] = useState<VisitInfo | null>(null),
    [e, setEncounter] = useState<Encounter | null>(null),
    [pollError, setPollError] = useState(''),
    [left, setLeft] = useState(false)
  const started = useRef(false)
  useEffect(() => {
    if (started.current) return
    started.current = true
    void run(async () => {
      const token = location.hash.slice(1)
      let s: Session
      if (/^[0-9a-f]{64}$/.test(token)) {
        s = await api<Session>('/visit/open', 'POST', { token })
        // The link stays out of the address bar and the browser history.
        window.history.replaceState(null, '', '/visit')
      } else {
        s = await api<Session>('/session')
      }
      updateToken(s.csrf)
      setSession(s)
      if (!s.authenticated || s.role !== 'patient') return
      const v = await api<VisitInfo>('/visit')
      setInfo(v)
      if (v.encounterId) setEncounter(await api<Encounter>('/encounters/' + v.encounterId))
    })
  }, [run])
  // While the model is working, ask again until the next question is ready.
  useEffect(() => {
    if (!e?.pending) return
    const { id, revision } = e
    let stopped = false
    const timer = setInterval(() => {
      void api<Encounter>('/encounters/' + id)
        .then((next) => {
          setPollError('')
          if (!stopped && (next.revision > revision || !next.pending)) setEncounter(next)
        })
        .catch((err) => {
          if (err instanceof RequestError && err.status === 401) setSession((s) => (s ? { ...s, authenticated: false } : s))
          else setPollError('Your history is saved. Checking again automatically.')
        })
    }, 2000)
    return () => {
      stopped = true
      clearInterval(timer)
    }
  }, [e?.id, e?.revision, e?.pending])
  const submission = useRef<{ key: string; id: string } | null>(null)
  const send = async (path: string, body: Fields) => {
    const key = JSON.stringify([path, body])
    if (submission.current?.key !== key) submission.current = { key, id: crypto.randomUUID() }
    const next = await api<Encounter>(path, 'POST', { ...body, requestId: submission.current.id }, { asyncModel: true })
    submission.current = null
    setEncounter(next)
    return next
  }
  if (!session)
    return (
      <main className="loading">
        <Brand name="healthctl" />
        {error ? <p role="alert">{error}</p> : <p role="status">Opening your visit…</p>}
      </main>
    )
  if (!session.authenticated || session.role !== 'patient')
    return (
      <main className="loading">
        <Brand name={session.displayName} />
        <h1>This visit link is not open</h1>
        <p role="alert">
          {error || 'Open the link the front desk gave you. If it has expired or was already replaced, ask them for a new one.'}
        </p>
      </main>
    )
  if (left)
    return (
      <main className="loading">
        <Brand name={session.displayName} />
        <h1>Your history is saved</h1>
        <p role="status">You can close this page, or hand the device back to the front desk.</p>
        <button className="secondary" onClick={() => setLeft(false)}>
          Go back to my history
        </button>
      </main>
    )
  return (
    <>
      <a href="#main-content" className="skip">
        Skip to content
      </a>
      <header className="clinic-header">
        <Brand name={session.displayName} />
        {info && <p className="status">History for {info.patientName}</p>}
      </header>
      <main id="main-content" className="clinic">
        {error && <p role="alert">{error}</p>}
        {e ? (
          <EncounterPage
            key={e.id}
            patient
            e={e}
            pollError={pollError}
            name={session.displayName}
            emergency={session.emergency}
            assessmentNotice={session.assessmentNotice}
            provider={info?.provider || null}
            busy={busy}
            run={(job) => void run(job)}
            onAction={async (cmd) => {
              let next: Encounter | undefined
              await run(async () => {
                next = await send('/encounters/' + e.id + '/actions', { ...cmd, revision: e.revision })
              })
              return next
            }}
            onUpdate={(next) => setEncounter((current) => (current?.id === next.id && next.revision >= current.revision ? next : current))}
            careDestination=""
            onLeave={() => setLeft(true)}
            onDelete={async () => {}}
          />
        ) : info ? (
          <VisitIntake
            info={info}
            session={session}
            busy={busy}
            onStart={(body) => void run(async () => void (await send('/visit/start', body)))}
            onProblem={setError}
          />
        ) : (
          <p role="status">Opening your visit…</p>
        )}
      </main>
    </>
  )
}

function VisitIntake({ info, session, busy, onStart, onProblem }: { info: VisitInfo; session: Session; busy: boolean; onStart: (body: Fields) => void; onProblem: (message: string) => void }) {
  const [concern, setConcern] = useState(''),
    [age, setAge] = useState(info.suggestedAge ? String(info.suggestedAge) : ''),
    [answeredBy, setAnsweredBy] = useState(''),
    [pregnancy, setPregnancy] = useState(''),
    [urgent, setUrgent] = useState(''),
    [ack, setAck] = useState(false)
  const submit = (ev: FormEvent) => {
    ev.preventDefault()
    if (!pregnancy || !urgent) return onProblem('Answer both yes or no questions before you start.')
    onStart({
      concern: concern.trim(),
      age: Number(age),
      pregnancyRelated: pregnancy === 'yes',
      urgentNow: urgent === 'yes',
      noticeVersion: session.noticeVersion,
      consentVersion: info.consent.version,
      ...(answeredBy.trim() ? { answeredBy: answeredBy.trim() } : {}),
    })
  }
  const yesNo = (name: string, value: string, change: (v: string) => void) =>
    ['yes', 'no'].map((v) => (
      <label key={v} className="check">
        <input type="radio" name={name} value={v} checked={value === v} onChange={() => change(v)} required />
        {v === 'yes' ? 'Yes' : 'No'}
      </label>
    ))
  return (
    <form className="panel" onSubmit={submit}>
      <h1>Before your visit</h1>
      <p>
        This history is for <strong>{info.patientName}</strong>. If that is not you or the person you are answering for,
        stop and tell the front desk.
      </p>
      <Notice text={session.notice} />
      <section aria-labelledby="consent-heading">
        <h2 id="consent-heading">How this clinic uses your answers</h2>
        <ul>
          {info.consent.lines.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      </section>
      <label>
        What is the main reason for today’s visit?
        <textarea autoComplete="off" required maxLength={4000} rows={3} value={concern} onChange={(e) => setConcern(e.target.value)} placeholder="Describe it in your own words, in English." />
      </label>
      <label>
        Patient’s age in years
        <input className="short-input" type="number" required min={1} max={125} step={1} value={age} onChange={(e) => setAge(e.target.value)} />
      </label>
      <label>
        If you are answering for someone else, who are you to them? (optional)
        <input type="text" autoComplete="off" maxLength={80} placeholder="For example: daughter" value={answeredBy} onChange={(e) => setAnsweredBy(e.target.value)} />
        <small>Leave this empty if you are the patient.</small>
      </label>
      <fieldset>
        <legend>Is the concern related to pregnancy?</legend>
        {yesNo('visit-pregnancy', pregnancy, setPregnancy)}
      </fieldset>
      <fieldset>
        <legend>Are you reporting a possible emergency right now?</legend>
        {yesNo('visit-urgent', urgent, setUrgent)}
      </fieldset>
      {urgent === 'yes' && (
        <Callout alert title="Tell the front desk now.">
          {session.emergency || 'Do not wait for this form if you may be having an emergency.'}
        </Callout>
      )}
      <label className="check">
        <input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} required />
        I have read both notices above and agree to continue.
      </label>
      <button className="primary" disabled={busy || !ack}>
        Start my history
      </button>
    </form>
  )
}
