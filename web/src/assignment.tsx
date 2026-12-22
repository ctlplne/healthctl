import { useRef, useState } from 'react'
import { api, RequestError } from './api'

type Member = {id:number; name:string}
type Visit = {visitId:string; observerId?:number; assignmentVersion?:string; patient:{name:string; department?:string}}

export function AssignmentChoice({visit, members, current, observer=false, refresh}: {
  visit:Visit; members:Member[]; current:number; observer?:boolean; refresh:()=>void
}) {
  const [choice, select]=useState<number>()
  const [busy, setBusy]=useState(false)
  const [error, fail]=useState('')
  const menu=useRef<HTMLSelectElement>(null)
  const field=observer?'observerId':'clinicianId'
  const title=observer?'measurement assignment':'clinician assignment'
  const available=(id:number)=>members.find(m=>m.id===id)
  const describe=(id:number)=>id===0 ? 'Unassigned' : (available(id)?.name ?? 'Unavailable')+' · account '+id
  const pending=choice!==undefined && choice!==current
  const save=async()=>{
    if (!pending || busy || error || !visit.assignmentVersion || (choice!==0 && !available(choice))) return
    setBusy(true)
    try {
      const reply=await api<Record<string,unknown>>('/clinic/visits/'+visit.visitId+(observer?'/observer':'/assignment'),'PUT',
        {[field]:choice, assignmentVersion:visit.assignmentVersion})
      if(reply[field]!==choice || !reply.assignmentVersion || reply.assignmentVersion===visit.assignmentVersion) throw Error()
      refresh()
    } catch (err) {
      fail(err instanceof RequestError && err.status===409
        ? 'This assignment has changed. Refresh the day and review both roles.'
        : 'Could not confirm this change. Refresh the day and check both roles before retrying.')
    } finally {setBusy(false)}
  }
  return <div className="assignment-choice">
    <label>{observer?'Observer for '+visit.patient.name:'Assignment'}
      <select ref={menu} value={choice ?? current} disabled={busy || !!error || !visit.assignmentVersion}
        onChange={ev=>select(Number(ev.target.value))}>
        <option value={0}>Unassigned</option>
        {current>0 && !available(current) && <option value={current} disabled>{describe(current)}</option>}
        {pending && choice>0 && !available(choice) && <option value={choice} disabled>{describe(choice)}</option>}
        {members.map(m=><option value={m.id} key={m.id}>
          {members.some(p=>p.id!==m.id && p.name===m.name)?describe(m.id):m.name}
        </option>)}
      </select>
    </label>
    {pending && !error && <fieldset>
      <legend>Review {title}</legend>
      <strong>{visit.patient.name}</strong>
      <dl>
        <div><dt>Current</dt><dd>{describe(current)}</dd></div>
        <div><dt>Proposed</dt><dd>{describe(choice)}</dd></div>
      </dl>
      {observer ? <p>This changes who can enter measurements. It gives no access to the history.</p> :
        <p>{choice===0?'No clinician will be assigned.':'The selected clinician can read the visit history.'} Check open rechecks and agree the handoff first. Private tasks can lose their only reader.</p>}
      {choice!==0 && !available(choice) && <p role="alert">This account is no longer available. Choose again.</p>}
      <div className="actions">
        <button type="button" className="primary" disabled={busy || (choice!==0 && !available(choice))} onClick={()=>void save()}>Save {title}</button>
        <button type="button" className="secondary" disabled={busy} onClick={()=>{select(undefined);menu.current?.focus()}}>Cancel change</button>
      </div>
      {busy && <p role="status">Saving assignment…</p>}
    </fieldset>}
    {(error || !visit.assignmentVersion) && <>
      <p role="alert">{error || 'Refresh the day before changing assignments.'}</p>
      <button type="button" className="secondary" onClick={refresh}>Refresh day list</button>
    </>}
  </div>
}

export function Observer({visit, refresh}: {visit:Visit; refresh:()=>void}) {
  const [people,list]=useState<Member[]>()
  const [error,fail]=useState(false)
  const generation=useRef(0)
  return <details onToggle={e=>{
    const version=++generation.current
    list(undefined)
    fail(false)
    if(!e.currentTarget.open) return
    type Account={id:number;displayName:string;role:string;department?:string;available:boolean}
    void api<{accounts:Account[]}>('/clinic/accounts').then(r=>{
      if(generation.current!==version) return
      list(r.accounts.filter(p=>p.role==='vitals' && p.available && (p.department ?? '')===(visit.patient.department ?? ''))
        .map(p=>({id:p.id,name:p.displayName})))
    }).catch(()=>{if(generation.current===version) fail(true)})
  }}>
    <summary>Measurement assignment</summary>
    {error ? <p role="alert">Could not load measurement staff. Close and reopen to retry.</p> :
      people ? <AssignmentChoice visit={visit} members={people} current={visit.observerId ?? 0} observer refresh={refresh} /> :
      <p role="status">Checking measurement staff…</p>}
  </details>
}
