import { warningKind } from './warnings'
import { CarerGuidance } from './carer'
import { PracticeBrief } from './practiceBrief'
import { EmergencyAccess, EmergencyGrant } from './emergency'
import { Rechecks } from './rechecks'
import { useVisitExit } from './visitExit'
import { VisitRequests } from './requests'
import { Measure } from './measurements'
import { AssignmentChoice, Observer } from './assignment'
import { Disclosure } from './disclosure'
import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'
import { api, download, RequestError, setReauthHandler, updateToken } from './api'
import { BriefBody, type Brief } from './handoff'
import { Evaluation } from './workspaces'
import { ScoreExamples } from './scoreExamples'
import { Consultation } from './consultation'
import { Operations } from './operations'
import { EvidenceManager, EvidenceLookup } from './evidence'
import { EncounterPage } from './encounter'
import { ReauthDialog } from './reauth'
import { LinkPanel, type Link } from './visitLink'
import { AnswerLinks } from './answerLinks'
import { completenessLine, HistoryCompleteness } from './redflags'
import { ReportBody } from './report'
import { Brand, Callout, Notice } from './shared'
import type { Completeness } from './records'
import { date, type Encounter, type Fields, type Provider, type Report, type Session } from './types'

// Clinic mode screens. The server decides what each sign-in may do; these
// screens only show what that sign-in is allowed to reach.

export type Role = 'owner' | 'staff' | 'clinician' | 'patient' | 'vitals' | 'operator' | 'auditor' | 'clinical_lead'

function accountLabel(role: string, registration?: boolean) {
  switch (role) {
    case 'owner': return 'Owner'
    case 'staff': return 'Front desk'
    case 'vitals': return 'Measurements only'
    case 'clinician': return registration ? 'Clinician with registration' : 'Clinician'
    case 'operator': return 'Account administrator'
    case 'auditor': return 'Auditor'
    case 'clinical_lead': return 'Clinical lead'
    default: return 'Clinic account'
  }
}
type Patient = { department?: string; id: string; name: string; recordNumber?: string; birthYear?: number; abha?: string }
type VisitSelection = {patient:{name:string};encounterId?:string;answeredBy?:string}
type DayVisit = {
  visitId: string
  patient: Patient
  startedAt: string
  status: 'not_started' | 'in_progress' | 'confirmed' | 'assigned'
  observerId?: number
  observationRevision?: number
  linkActive: boolean
  clinicianId?: number
  assignmentVersion?: string
  encounterId?: string
  concern?: string
  answeredBy?: string
  scopeReason?: string
  warnings?: Encounter['warnings']
  completeness?: Completeness
}
type VisitAction = { fields: Fields; name: string; day: string; registering: boolean }
type VisitReceipt = { alreadyCreated: true; visitId: string; patientId: string; day: string }
type Account = { available:boolean; department?:string; registration?:boolean; id: number; username: string; role: string; displayName: string }
type AuditEvent = { at: string; actor: string; event: string; encounterId: string; patientId: string }

export function QueueWarnings({ warnings = [] }: { warnings?: Encounter['warnings'] }) {
  if (!warnings.length) return <>None shown</>
  const counts = { urgent: 0, check: 0, language: 0, earlier: 0, pastLanguage: 0, diary: 0 }
  for (const w of warnings) {
    const kind = warningKind(w)
    if (w.active) counts[kind]++
    else if (w.fromDiary) counts.diary++
    else if (kind === 'language') counts.pastLanguage++
    else counts.earlier++
  }
  const label = (count: number, name: string) => count ? count + ' ' + name + (count === 1 ? '' : 's') : ''
  const urgent = label(counts.urgent, 'urgent warning')
  const others = [
    label(counts.check, 'prompt check'), label(counts.language, 'language notice'),
    label(counts.earlier, 'earlier warning'), label(counts.pastLanguage, 'earlier language notice'),
    label(counts.diary, 'earlier diary notice'),
  ].filter(Boolean)
  return <span className="clinic-counts">
    {urgent && <strong className="clinic-warning">{urgent}</strong>}
    {others.map((item, i) => <span key={item}>{(urgent || i > 0) && ' · '}{item}</span>)}
  </span>
}

const statusLabel = { assigned:'Measurement assignment', not_started: 'Not started', in_progress: 'In progress', confirmed: 'Confirmed by the visit user' }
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
  const [open, setOpen] = useState<VisitSelection | null>(null)
  const desk = role === 'owner' || role === 'staff' || !!session.registration,
    clinical = role === 'clinician'
  return (
    <>
      <a href="#main-content" className="skip">
        Skip to content
      </a>
      <header className="clinic-header">
        <Brand name={session.displayName} />
        {session.evaluation && <strong className="simulation">Fictional clinic · Simulation only</strong>}
        <p className="status">
          {accountLabel(role, session.registration)}
          {session.accountName ? ' · ' + session.accountName : ''}
        </p>
        <div className="actions">
          {role === 'owner' && !session.evaluation && (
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
            {session.evaluation && role === 'owner' && <Evaluation busy={busy} run={run} />}
            {desk && <FrontDesk />}
            {clinical && session.evaluation && <ScoreExamples busy={busy} run={run} />}
            {clinical && <details className="panel"><summary>Standalone evidence search · no history attached</summary>
              <EvidenceLookup embedded busy={busy} run={job => void run(job)} />
            </details>}
            {!session.evaluation && (clinical || role === 'auditor' || role === 'owner') && <EmergencyAccess role={role} />}
            {clinical && <Rechecks open={(encounterId, name) => setOpen({encounterId, patient:{name}})} />}
            {(desk || clinical || role==='vitals') && <Day emergency={!session.evaluation} clinical={clinical} desk={desk} onOpen={setOpen} />}
            {role === 'operator' && <>
              <h2>Account administration</h2>
              <p>Review service health without opening clinic records. The installation owner manages privileged accounts and recovery.</p>
              <Operations busy={busy} run={job => void run(job)} />
              {session.orgLogin
                ? <p>Use your organization directory for account changes.</p>
                : <Accounts delegated managed={false} />}
            </>}
            {role === 'clinical_lead' && <>
              <h2>Clinic evidence review</h2>
              <p>Inspect each staged version before making it available for clinic searches. This decision cannot authorize clinical use, change warning rules or grant chart access.</p>
              <EvidenceManager lead busy={busy} run={job => void run(job)} />
            </>}
            {role === 'owner' && <PatientRecords />}
            {role === 'owner' && <Accounts managed={!!session.orgLogin && !session.evaluation} organization={!session.evaluation} />}
            {(role === 'owner' || role === 'auditor') && <AccessLog organization={!session.evaluation} />}
          </>
        )}
      </main>
      {reauth}
    </>
  )
}

type Clinician = { department: string; id: number; name: string }

function useRoster(enabled=true) {
  const [roster,setRoster] = useState<Clinician[]>([])
  useEffect(() => {
    if(!enabled) return
    let generation=0
    const refresh = () => {
      const version=++generation
      void api<{clinicians: Clinician[]}>('/clinic/roster')
        .then(r => {if(version===generation) setRoster(r.clinicians)})
        .catch(() => {if(version===generation) setRoster([])})
    }
    refresh()
    window.addEventListener('healthctl:roster', refresh)
    return () => {generation++;window.removeEventListener('healthctl:roster', refresh)}
  }, [enabled])
  return enabled?roster:[]
}

function FrontDesk() {
  const [departments, setDepartments] = useState<string[]>([])
  const [choice, choose] = useState('')
  const department = departments.length === 1 ? departments[0] : choice
  const [mayClassify, allow] = useState(false)
  const [review, select] = useState('')
  const roster = useRoster().filter(c => c.department === department)
  const [clinicianId,setClinicianId] = useState(0)
  const { busy, error, run } = useAction()
  const [name, setName] = useState(''),
    [recordNumber, setRecordNumber] = useState(''),
    [birthYear, setBirthYear] = useState(''),
    [abha, setAbha] = useState(''),
    [query, setQuery] = useState(''),
    [patients, setPatients] = useState<Patient[]>([]),
    [link, setLink] = useState<{ link: Link; name: string } | null>(null)
  const listRequest = useRef(0)
  const filter = useRef('')
  const submitting = useRef(false)
  const [searching, setSearching] = useState(false)
  const [listError, setListError] = useState(false)
  const [retry, setRetry] = useState<VisitAction>()
  const [saved, setSaved] = useState('')
  const search = useCallback(async (q: string) => {
    filter.current = q
    const id = ++listRequest.current
    setPatients([])
    setSearching(true)
    setListError(false)
    try {
      const next = await api<{ patients: Patient[]; departments: string[] | null; mayClassify: boolean }>('/clinic/registrations/search','POST',{query:q})
      if (id !== listRequest.current) return
      setPatients(next.patients)
      setDepartments(next.departments ?? [])
      allow(next.mayClassify)
    } catch {
      if (id === listRequest.current) setListError(true)
    } finally {
      if (id === listRequest.current) setSearching(false)
    }
  }, [])
  useEffect(() => {
    void search('')
    const close = () => { setLink(null); setSaved('') }
    const removed = () => { close(); select(''); void search(filter.current) }
    window.addEventListener('healthctl:link-revoked',close)
    window.addEventListener('healthctl:registration-removed',removed)
    return () => {
      listRequest.current++
      window.removeEventListener('healthctl:link-revoked',close)
      window.removeEventListener('healthctl:registration-removed',removed)
    }
  }, [search])
  const submitVisit = (action: VisitAction) => {
    if (submitting.current) return
    submitting.current = true
    setLink(null)
    setSaved('')
    void run(async () => {
      let result: Link | VisitReceipt
      try {
        result = await api<Link | VisitReceipt>('/clinic/visits', 'POST', action.fields)
        if (!result?.visitId || !('alreadyCreated' in result || result.url)) throw Error('No visit receipt arrived.')
      } catch (err) {
        if (!(err instanceof RequestError && err.status === 400)) setRetry(action)
        throw err
      } finally {
        submitting.current = false
      }
      setRetry(undefined)
      window.dispatchEvent(new Event('healthctl:link-revoked'))
      if ('alreadyCreated' in result) {
        setSaved('Visit already saved for '+action.name+' on '+result.day+' (UTC). Check the day list. Use New link only if a replacement is needed. It ends the previous link and visit sign-in.')
      } else setLink({ link: result, name: action.name })
      if (action.registering) {
        setAbha('')
        setName('')
        setRecordNumber('')
        setBirthYear('')
        void search(filter.current)
      }
      window.dispatchEvent(new CustomEvent('healthctl:day-changed',{detail:action.day}))
    })
  }
  const start = (p: Patient) => {
    const day = today()
    submitVisit({day, registering:false, name:p.name, fields:{patientId:p.id, day, clinicianId, requestId:crypto.randomUUID()}})
  }
  const register = (ev: FormEvent) => {
    ev.preventDefault()
    if (retry) return
    const day = today()
    const registration = { name:name.trim(), department, recordNumber:recordNumber.trim(), birthYear:Number(birthYear)||0, abha:abha.trim() }
    submitVisit({day, registering:true, name:registration.name, fields:{registration, day, clinicianId, requestId:crypto.randomUUID()}})
  }
  return (
    <section className="panel" aria-labelledby="desk-heading">
      <h2 id="desk-heading">Front desk</h2>
      {error && <p role="alert">{error}</p>}
      {link && <LinkPanel key={link.link.linkVersion} link={link.link} name={link.name} />}
      {saved && <p role="status" className="callout">{saved}</p>}
      {retry && <section className="callout visit-retry" aria-label="Check the visit">
        <p>The visit for {retry.name} on {retry.day} (UTC) may already be saved. Retry the same submission to check it. If you close this page, check the day list before starting again.</p>
        <button type="button" className="secondary" disabled={busy} onClick={() => submitVisit(retry)}>Check or complete this visit</button>
        <button type="button" className="text-button" disabled={busy} onClick={() => {setRetry(undefined);select('')}}>I checked the day list · stop retrying</button>
      </section>}
      <fieldset disabled={busy || Boolean(retry)}>
      <legend>Next visit · dates use UTC</legend>
      {departments.length > 0 && <label>Registration department
        <select value={department} onChange={e=>{choose(e.target.value);setClinicianId(0);select('');setLink(null)}}>
          {departments.length > 1 && <option value="">Select department</option>}
          {departments.map(d=><option key={d} value={d}>{d}</option>)}
        </select>
      </label>}
      <label>Assigned clinician for the next visit
        <select value={clinicianId} onChange={ev=>setClinicianId(Number(ev.target.value))}>
          <option value={0}>{roster.length===1 ? 'Solo practice · '+roster[0].name : 'Leave for the owner to assign'}</option>
          {roster.map(c=><option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>
      <form onSubmit={register}>
        <h3>Register a person and start a visit</h3>
        <label>
          Person’s name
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
      </fieldset>
      <h3>Start a visit for a registered person</h3>
      <label>
        Search by name or record number
        <input
          type="search"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            void search(e.target.value)
          }}
        />
      </label>
      {listError ? <div role="alert">Registration list unavailable. <button type="button" className="secondary" onClick={() => void search(query)}>Reload registrations</button></div>
        : searching ? <p role="status">Checking registrations…</p> : patients.length ? (
        <ul className="clinic-list">
          {patients.slice(0, 20).map((p) => (
            <li key={p.id}>
              <span>
                {p.name}
                {p.recordNumber ? ' · ' + p.recordNumber : ''}
                {p.birthYear ? ' · born ' + p.birthYear : ''}
                {p.abha ? ' · ABHA ' + p.abha : ''}
              </span>
              {p.department && <span>Department · {p.department}</span>}
              {mayClassify && !p.department ? review === p.id ? <div>
                <p role="alert">Assign all visits for {p.name} to {department}? This ends existing links and assignments. You must assign staff again. You cannot undo this here.</p>
                <button type="button" disabled={busy || !!retry || !department} onClick={()=>void run(async()=>{
                  await api('/clinic/patients/'+p.id+'/department','PUT',{department,confirm:true})
                  select(''); setLink(null)
                  window.dispatchEvent(new Event('healthctl:day-changed'))
                  await search(filter.current)
                })}>Confirm department</button>
                <button type="button" className="secondary" onClick={()=>select('')}>Keep unclassified</button>
              </div> : <button type="button" disabled={busy || !!retry || !department} onClick={()=>select(p.id)}>Review department for {p.name}</button> :
              <button type="button" className="secondary" disabled={busy || !!retry || (p.department ?? '') !== department} onClick={() => void start(p)}>
                Start visit for {p.name}
              </button>}
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">No matching records.</p>
      )}
    </section>
  )
}

// A delayed save can finish after a day change. Ask the current listener
// to reload its own date, never a captured date from an older form.
function refreshAssignments() {
  window.dispatchEvent(new Event('healthctl:day-changed'))
}

function Assignment({visit, refresh, emergency, clinicians}: {emergency: boolean; visit: DayVisit; refresh:()=>void; clinicians:Clinician[]}) {
  const roster = clinicians.filter(c => c.department === (visit.patient.department ?? ''))
  return <>
    <AssignmentChoice visit={visit} members={roster} current={visit.clinicianId ?? 0} refresh={refresh} />
    {emergency && visit.status==='confirmed' && !!visit.clinicianId && <EmergencyGrant visit={visit.visitId} name={visit.patient.name} candidates={roster.filter(c=>c.id!==visit.clinicianId)} />}
  </>
}

function Day({ clinical, desk, onOpen, emergency }: { emergency: boolean; clinical: boolean; desk: boolean; onOpen: (v: DayVisit) => void }) {
  const { busy, error, run } = useAction()
  const [measuring,setMeasuring]=useState<DayVisit>()
  const [date, setDate] = useState(today()),
    [visits, setVisits] = useState<DayVisit[]>([]),
    [link, setLink] = useState<{ link: Link; name: string } | null>(null)
  const clinicians = useRoster(visits.some(v=>v.clinicianId!==undefined))
  const current = useRef(0)
  const [loading,setLoading] = useState(true)
  const [loadError,setLoadError] = useState('')
  const load = useCallback(async () => {
    const id = ++current.current
    setLoading(true)
    setVisits([])
    setLoadError('')
    try {
      const result = await api<{ day:string; visits: DayVisit[] }>('/clinic/day?date='+date)
      if (id !== current.current) return
      if (result.day !== date) throw Error('The list belongs to a different day. Refresh to try again.')
      setVisits(result.visits)
    } catch (err) {
      if (id === current.current) setLoadError(describe(err))
    } finally {
      if (id === current.current) setLoading(false)
    }
  }, [date])
  const switchDay = useCallback((day:string) => {
    if (date === day) return
    current.current++
    setLink(null)
    setVisits([])
    setLoading(true)
    setLoadError('')
    setDate(day)
  }, [date])
  useEffect(() => {
    void load()
    return () => { current.current++ }
  }, [load])
  useEffect(() => {
    const again = (ev:Event) => {
      const next = (ev as CustomEvent<string>).detail
      if (next && next!==date && !measuring && !busy) switchDay(next)
      else void load()
    }
    const clear = () => setLink(null)
    window.addEventListener('healthctl:link-revoked', clear)
    window.addEventListener('healthctl:day-changed', again)
    return () => {
      window.removeEventListener('healthctl:day-changed', again)
      window.removeEventListener('healthctl:link-revoked', clear)
    }
  }, [date,load,switchDay,measuring,busy])
  return (
    <section className="panel" aria-labelledby="day-heading">
      <h2 id="day-heading">{clinical ? 'Histories for the day' : 'Visits for the day'}</h2>
      <div className="actions">
        <label>
          Day (UTC)
          <input type="date" disabled={busy || !!measuring} value={date} onChange={(e) => switchDay(e.target.value || today())} />
        </label>
        <button type="button" className="secondary" disabled={busy || loading} onClick={() => void load()}>
          Refresh
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      {link && <LinkPanel key={link.link.linkVersion} link={link.link} name={link.name} />}
      {measuring && <Measure key={measuring.visitId} visit={measuring} clinical={clinical} close={()=>{setMeasuring(undefined);void load()}} />}
      {loading ? <p role="status">Checking visits for {date}…</p>
        : loadError ? <p role="alert">{loadError} Check the day and refresh the visit list.</p>
        : visits.length ? (
        <table className="clinic-day">
          <thead>
            <tr>
              <th scope="col">Name</th>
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
                  {clinical && v.answeredBy && <small> Answered by the person’s {v.answeredBy}.</small>}
                  {clinical && v.scopeReason && <small> Outside the interview’s scope.</small>}
                </td>
                {clinical && (
                  <td>
                    {(v.encounterId || v.warnings?.length) ? <QueueWarnings warnings={v.warnings} /> : null}
                  </td>
                )}
                {clinical && <td>{v.completeness?.expected ? completenessLine(v.completeness) : ''}</td>}
                <td>
                  {v.observationRevision !== undefined && <button className="text-button" type="button" onClick={()=>setMeasuring(v)}>Measurements for {v.patient.name}</button>}
                  {v.observerId !== undefined && <Observer visit={v} refresh={refreshAssignments} />}
                  {v.clinicianId !== undefined && <Assignment clinicians={clinicians} emergency={emergency} visit={v} refresh={refreshAssignments} />}
                  {desk && v.linkActive && <button className="text-button" disabled={busy} type="button" onClick={()=>void run(async()=>{
                    await api('/clinic/visits/'+v.visitId+'/link','DELETE')
                    setLink(null)
                    window.dispatchEvent(new Event('healthctl:link-revoked'))
                    await load()
                  })}>Revoke link for {v.patient.name}</button>}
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
                          { const next = await api<Link>('/clinic/visits/' + v.visitId + '/link', 'POST')
                            window.dispatchEvent(new Event('healthctl:link-revoked'))
                            setLink({ link: next, name: v.patient.name })
                            await load() },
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
function VisitHistory({ visit, name, onBack }: { visit: VisitSelection; name: string; onBack: () => void }) {
  const { busy, error, run } = useAction()
  const [report, setReport] = useState<Report | null>(null),
    [brief, setBrief] = useState<Brief | null>(null),
    [e, setEncounter] = useState<Encounter | null>(null)
  const id = visit.encounterId!
  useEffect(() => {
    void run(async () => {
      const encounter = await api<Encounter>('/encounters/' + id)
      const version = '?revision=' + encounter.revision
      const [b, r] = await Promise.all([
        api<Brief>('/encounters/' + id + '/brief' + version),
        api<Report>('/encounters/' + id + '/report' + version),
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
        Read only. Reported by the person{(visit.answeredBy || e?.answeredBy) ? '’s ' + (visit.answeredBy || e?.answeredBy) : ''} to software and not verified.
        Opening this history is recorded.
      </p>
      {error && <p role="alert">{error}</p>}
      {!report && !error && <p role="status">Opening the history…</p>}
      {e && brief && (
        <article className="report-document clinician-brief">
          <BriefBody b={brief} e={e} name={name} />
        </article>
      )}
      {e && <AnswerLinks key={e.id + ':' + e.revision} history={e} readOnly />}
      {e && <HistoryCompleteness c={e.completeness} />}
      {e && <PracticeBrief e={e} mode="clinician" />}
      {e && <Consultation key={e.id + ":" + e.revision} e={e} />}
      {report && (
        <details>
          <summary>Full report in the user’s words</summary>
          <ReportBody e={report} name={name} />
        </details>
      )}
      <div className="actions">
        <button type="button" className="secondary" disabled={busy || !e} onClick={() => e && void run(() => download('/encounters/' + id + '/export?revision=' + e.revision, 'healthctl.json'))}>
          Download JSON
        </button>
        {e && <button type="button" className="secondary" disabled={busy} onClick={() => void run(() => download('/encounters/' + id + '/export?schema=2&revision=' + e.revision, 'healthctl-history-2.json'))}>
          Save history with sources (v2)
        </button>}
        <button type="button" className="secondary" disabled={busy || !e} onClick={() => e && void run(() => download('/encounters/' + id + '/fhir?revision=' + e.revision, 'healthctl-r4.json'))}>
          Download FHIR
        </button>
      </div>
      {e && (
        <section className="disclosure abdm-preview" aria-labelledby="abdm-heading">
          <h3 id="abdm-heading">ABDM downloads</h3>
          <p>
            {e.demo && <strong>Fictional exercise. </strong>}
            History revision {e.historyRevision} · {e.historyRevision > 0 && e.confirmedRevision === e.historyRevision ? 'Confirmed by the user' : 'Unconfirmed'}
          </p>
          <p>
            Both include IDs, any unverified ABHA, history and warnings. Files, report rows, readings, lab feeds and drafts stay here. Use FHIR for reviewed rows.
          </p>
          <p>Check the recipient. Preliminary files have no individual profile check or gateway approval.</p>
          <button type="button" className="secondary" disabled={busy} onClick={() => void run(() => download('/encounters/' + id + '/abdm?revision=' + e.revision, 'healthctl-abdm-opconsult.json'))}>
            Download ABDM record
          </button>
          {e.historyRevision > 0 && e.confirmedRevision === e.historyRevision ? (
            <details>
              <summary>ABDM history with PDF</summary>
              <p>The PDF omits the transcript, corrections and model topics. For missing text use full JSON download.</p>
              <button type="button" className="secondary" disabled={busy} onClick={() => void run(() => download('/encounters/' + id + '/abdm-health?revision=' + e.revision, 'healthctl-abdm-history.json'))}>
                Download history with PDF
              </button>
            </details>
          ) : <p>The PDF option requires confirmation of this history revision.</p>}
        </section>
      )}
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
  const search = (q: string) => run(async () => {
    setPatients(null)
    setConfirming('')
    setPatients((await api<{ patients: Patient[] }>('/clinic/registrations/search','POST',{query:q})).patients)
  })
  return (
    <section className="panel" aria-labelledby="records-heading">
      <h2 id="records-heading">Clinic records</h2>
      <p>
        Delete a record when a person asks, or when the clinic no longer needs it. This removes the person’s name
        and identifiers, every visit and every history taken for them. It cannot be undone. The access log keeps who
        deleted a record and when, and no details about the person.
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
          <input type="search" value={query} readOnly={busy} onChange={(e) => {
            setQuery(e.target.value)
            setConfirming('')
            setPatients(null)
            setDone('')
          }} />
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
                          window.dispatchEvent(new Event('healthctl:link-revoked'))
                          window.dispatchEvent(new Event('healthctl:registration-removed'))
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

type Impact = { asOf: string; visits: number; authored: number; withoutRecipient: number; incoming: number }

function DepartureReview({ account }: { account: Account }) {
  const { busy, error, run } = useAction()
  const trigger = useRef<HTMLButtonElement>(null)
  const [counts, show] = useState<Impact>()
  const [open, expand] = useState(false)
  const review = () => {
    if (busy) return
    show(undefined)
    expand(true)
    void run(async () => show(await api<Impact>('/clinic/accounts/' + account.id + '/departure')))
  }
  return <div className="departure-review">
    <button type="button" ref={trigger} className="secondary" aria-disabled={busy} aria-expanded={open}
      onClick={review}>{open ? 'Refresh departure review' : 'Review departure'} for {account.displayName}</button>
    {open && <section aria-label={'Departure review for ' + account.displayName}>
      <h3>Before {account.displayName} leaves</h3>
      {busy && <p role="status">Checking assignments…</p>}
      {error && <p role="alert">{error} You can still remove this account immediately.</p>}
      {counts && <>
        <p role="status">Snapshot at {date(counts.asOf, true)} · Account #{account.id}</p>
        <dl>
          <div><dt>Assigned visits</dt><dd>{counts.visits}</dd></div>
          <div><dt>Open rechecks written by this clinician</dt><dd>{counts.authored}</dd></div>
          <div><dt>Of those, no eligible recipient</dt><dd>{counts.withoutRecipient}</dd></div>
          <div><dt>Incoming handoffs that will end</dt><dd>{counts.incoming}</dd></div>
        </dl>
        {counts.withoutRecipient > 0 && <p className="callout">Private tasks can become inaccessible. Arrange a separate clinical review if the author cannot complete a handoff.</p>}
        <p>Ask the clinician to reconcile open tasks. Confirm the receiving clinician and reassign visits separately. A nomination does not confirm acceptance.</p>
        <p>Removal ends access immediately. It never transfers private notes. Refresh the counts after any change. Do not delay urgent removal for this review.</p>
      </>}
      <button type="button" className="text-button" onClick={() => {expand(false); show(undefined); trigger.current?.focus()}}>Close departure review</button>
    </section>}
  </div>
}

function Accounts({managed, organization=false, delegated=false}:{managed:boolean; organization?:boolean; delegated?:boolean}) {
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
      setAccounts((await api<{ accounts: Account[] }>('/clinic/accounts', 'POST', { username: username.trim(), displayName: displayName.trim(), password, role:role==="solo"?"clinician":role, registration:role==="solo" })).accounts)
      window.dispatchEvent(new Event('healthctl:roster'))
      setUsername('')
      setDisplayName('')
      setPassword('')
    })
  }
  return (
    <section className="panel" aria-labelledby="accounts-heading">
      <h2 id="accounts-heading">{delegated?'Front desk and measurement accounts':'Staff and clinician accounts'}</h2>
      {delegated
        ? <p>Only local front desk and measurement accounts are shown. Removal signs that account out immediately.</p>
        : <p>Front desk accounts register people and start visits. Clinicians read assigned histories. Neither can reach your own workspace, settings or keys.</p>}
      {organization && !managed && <p>Account administrators manage local front desk and measurement accounts and see service health. Auditors can review and export the audit trail. Clinical leads manage clinic evidence versions. These roles have no chart access.</p>}
      {error && <p role="alert">{error}</p>}
      {accounts.length ? (
        <ul className="clinic-list">
          {accounts.map((a) => (
            <li key={a.id}>
              <span>
                {a.displayName} · {a.username} · {accountLabel(a.role,a.registration)}{a.department?' · '+a.department:''}{a.available===false?' · Sign-in disabled':''}
              </span>
              <button
                type="button"
                className="text-button"
                disabled={busy}
                onClick={() => void run(async () => {
                  setAccounts((await api<{ accounts: Account[] }>('/clinic/accounts/' + a.id, 'DELETE')).accounts)
                  window.dispatchEvent(new Event('healthctl:roster'))
                })}
              >
                Remove {a.displayName}
              </button>
              {!delegated && a.role === 'clinician' && <DepartureReview account={a} />}
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">No accounts yet.</p>
      )}
      {managed?<p>Organization sign-in is required for clinic accounts. Create and disable accounts through the configured directory. Removing one here immediately revokes its local sessions.</p>:<form onSubmit={add}>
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
            {!delegated && <>
              <option value="clinician">Clinician</option>
              <option value="solo">Clinician with registration and visit links</option>
            </>}
            {organization && !delegated && <>
              <option value="operator">Account administrator</option>
              <option value="auditor">Auditor</option>
              <option value="clinical_lead">Clinical lead</option>
            </>}
            <option value="vitals">Measurements only</option>
          </select>
        </label>
        <button className="primary" disabled={busy}>
          Add account
        </button>
      </form>}
    </section>
  )
}

function AuditVerification(){
  const {busy,error,run}=useAction()
  const [prior,setPrior]=useState('')
  const [after,setAfter]=useState('0')
  const [result,setResult]=useState<{count:number;checkpoint:string}>()
  const verify=async()=>{
    setResult(undefined)
    setResult(await api('/clinic/audit/verify','POST',{checkpoint:prior.trim()}))
  }
  return <details>
    <summary>Check audit integrity and export</summary>
    <p>Verify this installation’s event chain. A checkpoint saved on a separate protected system helps detect a rollback. Use an empty field for the first check.</p>
    <label>Earlier checkpoint (optional)<input autoComplete="off" spellCheck={false} value={prior} onChange={e=>{setPrior(e.target.value);setResult(undefined)}}/></label>
    <button type="button" className="secondary" disabled={busy} onClick={()=>void run(verify)}>Verify audit history</button>
    {result && <div role="status" style={{overflowWrap:'anywhere'}}>Verified through event {result.count}. Store this checkpoint separately.<br/><code>{result.checkpoint}</code></div>}
    <p>The monitoring file contains event numbers, times, roles and categories. It excludes names, visit IDs, free text and provider settings. Protect it as confidential. Up to 1,000 events per file. If the last line says more is true, continue from the last event number.</p>
    <label>Export after event<input type="number" min={0} value={after} onChange={e=>setAfter(e.target.value)}/></label>
    <button type="button" className="secondary" disabled={busy||!/^\d+$/.test(after)} onClick={()=>void run(()=>download('/clinic/audit/export?after='+after,'healthctl-audit.ndjson'))}>Download monitoring file</button>
    {error && <p role="alert">{error}</p>}
  </details>
}

function AccessLog({organization}:{organization:boolean}) {
  const { error, run } = useAction()
  const [events, setEvents] = useState<AuditEvent[] | null>(null)
  return (
    <section className="panel" aria-labelledby="log-heading">
      <h2 id="log-heading">Access log</h2>
      {organization && <AuditVerification/>}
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
  privacyContact?: string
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
    [pollError, setPollError] = useState('')
  const exit = useVisitExit(session?.role === 'patient' ? session : null)
  const started = useRef(false)
  useEffect(() => {
    if (started.current) return
    started.current = true
    void run(async () => {
      const token = location.hash.slice(1)
      let s: Session
      if (/^[0-9a-f]{64}$/.test(token)) {
        window.history.replaceState(null, '', '/visit')
        s = await api<Session>('/visit/open', 'POST', { token })
      } else {
        s = await api<Session>('/session')
      }
      updateToken(s.csrf, s.actorScope)
      setSession(s)
      if (!s.authenticated || s.role !== 'patient') return
      const v = await api<VisitInfo>('/visit')
      setInfo(v)
      if (v.encounterId) setEncounter(await api<Encounter>('/encounters/' + v.encounterId))
    })
  }, [run])
  // While the model is working, ask again until the next question is ready.
  useEffect(() => {
    if (!e?.pending || !exit.active) return
    const { id, revision } = e
    let stopped = false
    const timer = setInterval(() => {
      void api<Encounter>('/encounters/' + id)
        .then((next) => {
          setPollError('')
          if (!stopped && (next.revision > revision || !next.pending)) setEncounter(next)
        })
        .catch((err) => {
          if (!stopped && !(err instanceof RequestError && err.status === 401)) setPollError('Your history is saved. Checking again automatically.')
        })
    }, 2000)
    return () => {
      stopped = true
      clearInterval(timer)
    }
  }, [e?.id, e?.revision, e?.pending, exit.active])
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
        {session.evaluation && <strong className="simulation">Fictional clinic · Simulation only</strong>}
        <h1>This visit link is not open</h1>
        <p role="alert">
          {error || 'Open the link the front desk gave you. If it has expired or was already replaced, ask them for a new one.'}
        </p>
      </main>
    )
  if (!exit.active) return exit.cover
  return (
    <>
      {exit.cover}
      {exit.confirm}
      <div hidden={!!exit.cover}>
      <a href="#main-content" className="skip">
        Skip to content
      </a>
      <header className="clinic-header">
        <Brand name={session.displayName} />
        {session.evaluation && <strong className="simulation">Fictional clinic · Simulation only</strong>}
        {info && <p className="status">History for {info.patientName}</p>}
        <button className="secondary" onClick={exit.leave} disabled={busy}>Sign out of visit</button>
      </header>
      <main id="main-content" className="clinic">
        {error && <p role="alert">{error}</p>}
        {!session.evaluation && info && <VisitRequests mailbox={info.privacyContact || ''} busy={busy} run={run} />}
        {!session.evaluation && e && <PracticeBrief e={e} mode="visit" />}
        {e ? (
          <EncounterPage
            key={e.id}
            patient
            e={e}
            pollError={pollError}
            name={session.displayName}
            emergency={session.emergency}
            assessmentNotice={session.assessmentNotice}
            provider={e.provider}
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
            onLeave={exit.leave}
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
      </div>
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
        <textarea autoComplete="off" required maxLength={4000} rows={3} value={concern} aria-describedby={answeredBy.trim() ? 'carer-guidance' : undefined} onChange={(e) => setConcern(e.target.value)} placeholder="Describe it in your own words, in English." />
      </label>
      <label>
        Person’s age in years
        <input className="short-input" type="number" required min={1} max={125} step={1} value={age} onChange={(e) => setAge(e.target.value)} />
      </label>
      <label>
        If you are answering for someone else, who are you to them? (optional)
        <input type="text" autoComplete="off" maxLength={80} placeholder="For example: daughter" value={answeredBy} onChange={(e) => setAnsweredBy(e.target.value)} />
        <small>Leave this empty if you are answering for yourself.</small>
      </label>
      {answeredBy.trim() && <CarerGuidance words={concern} />}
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
      {info.provider.kind !== 'demo' && <Disclosure text={[concern,answeredBy].filter(Boolean).join('\n')} />}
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
