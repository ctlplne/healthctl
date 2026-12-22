import { useEffect, useState } from 'react'
import {api,download} from './api'
import {date} from './types'

type Reading={
  revision:number; replaces?:number; kind:string; unit:string; value:string
  measured:string; recorded:string; author:string; context:string
}
const kinds:Record<string,string[]>={
  blood_pressure:['mmHg'],pulse:['beats/min'],temperature:['°C','°F'],oxygen_saturation:['%'],
  respiratory_rate:['breaths/min'],height:['cm','in'],weight:['kg','lb'],glucose:['mg/dL','mmol/L'],
}
const display=(k:string)=>k.replaceAll('_',' ')
const timeValue=()=>{
  const now=new Date()
  return new Date(now.getTime()-now.getTimezoneOffset()*60000).toISOString().slice(0,16)
}

export function Measure({visit,clinical,close}:{visit:{visitId:string;patient:{name:string};observationRevision?:number};clinical:boolean;close:()=>void}){
  const path='/clinic/visits/'+visit.visitId+'/measurements'
  const [history,show]=useState<Reading[]>([])
  const [revision,rev]=useState(visit.observationRevision || 0)
  const [kind,select]=useState('blood_pressure')
  const [unit,setUnit]=useState('mmHg')
  const [context,setContext]=useState('unspecified')
  const [time,when]=useState(timeValue)
  const [value,setValue]=useState('')
  const [replaces,replace]=useState(0)
  const [saved,receipt]=useState<number>()
  const [busy,wait]=useState(false)
  const [error,fail]=useState('')
  const [id,renew]=useState(()=>crypto.randomUUID())
  const refresh=async()=>{
    if(!clinical)return
    const data=await api<{entries:Reading[]}>(path)
    show(data.entries)
    rev(data.entries.at(-1)?.revision||0)
  }
  useEffect(()=>{
    void refresh().catch(()=>fail('Refresh the queue and reopen these measurements.'))
  },[path])
  const exportReadings=async()=>{
    wait(true); fail('')
    try{await download(path+'/fhir?revision='+revision,'healthctl-measurements.json')}
    catch(err){fail((err instanceof Error?err.message:'Download unavailable.')+' Reopen the readings and check the revision.')}
    finally{wait(false)}
  }
  const original=history.find(r=>r.revision===replaces)
  const changeKind=(k:string)=>{select(k);setUnit(kinds[k][0]);setValue('')}
  const submit=async()=>{
    wait(true);fail('');receipt(undefined)
    try{
      const res=await api<{revision:number}>(path,'POST',{revision,requestId:id,kind,unit,value,context,measured:new Date(time).toISOString(),replaces})
      rev(res.revision)
      receipt(res.revision)
      setValue('')
      replace(0)
      when(timeValue())
      renew(crypto.randomUUID())
      await refresh()
    }catch(err){fail((err instanceof Error?err.message:'Could not confirm save.')+' Reopen the queue if the version has changed.')}
    finally{wait(false)}
  }
  return <section className="profile-row measurement" aria-label="Measurement entry">
    <h3>Measurements · {visit.patient.name}</h3>
    <p>Separate from the reported history. No reviewed warning thresholds are installed. These readings have no automated urgency check.</p>
    {clinical && history.map(r=><section key={r.revision}>
      <strong>#{r.revision} · {display(r.kind)} · {r.value} {r.unit} {r.replaces ? ' · Corrects #'+r.replaces : ''}</strong>
      <p>{r.context} · Measured {date(r.measured,true)} · Entered {date(r.recorded,true)} by {r.author}</p>
      {history.some(o=>o.replaces===r.revision)?<p>Superseded</p>:
        <button className="text-button" disabled={busy} onClick={()=>{changeKind(r.kind);setUnit(r.unit);setContext(r.context);replace(r.revision)}}>Correct entry #{r.revision}</button>}
    </section>)}
    {clinical && history.length>0 && <div>
      <p>FHIR R4 includes current values, context, local author IDs and times. No name, history or warnings. Check the destination and the person before sharing.</p>
      <button className="secondary" type="button" disabled={busy || !!original} onClick={()=>void exportReadings()}>Download current measurements</button>
    </div>}
    {original && <p>Correcting #{original.revision}. The original remains visible. <button type="button" className="text-button" onClick={()=>replace(0)}>Cancel correction</button></p>}
    <form onSubmit={ev=>{ev.preventDefault();void submit()}}>
      <fieldset disabled={busy}>
        <legend>{replaces?'Corrected reading':'New reading'}</legend>
        <label>Measurement type<select value={kind} disabled={!!original} onChange={ev=>changeKind(ev.target.value)}>
          {Object.keys(kinds).map(k=><option key={k} value={k}>{display(k)}</option>)}
        </select></label>
        <label>Measured value {kind==='blood_pressure' && '(two numbers separated by /)'}
          <input required type="text" autoComplete="off" maxLength={20} inputMode={kind==='blood_pressure'?'text':'decimal'} value={value} onChange={ev=>setValue(ev.target.value)} />
        </label>
        <label>Reading unit<select value={unit} onChange={ev=>setUnit(ev.target.value)}>
          {kinds[kind].map(u=><option key={u}>{u}</option>)}
        </select></label>
        <label>Measurement context<select value={context} onChange={ev=>setContext(ev.target.value)}>
          {['unspecified','resting','after activity','seated','standing','lying','fasting','after food','random'].map(c=><option key={c}>{c}</option>)}
        </select></label>
        <label>Measured at (local time)<input required type="datetime-local" value={time} onChange={ev=>when(ev.target.value)}/></label>
        <button className="primary">Save reading</button>
      </fieldset>
      {saved && <p role="status">Reading #{saved} saved.</p>}
      {error && <p role="alert">{error}</p>}
      <button type="button" className="secondary" disabled={busy} onClick={close}>Close measurements</button>
    </form>
  </section>
}
