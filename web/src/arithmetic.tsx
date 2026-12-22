import {useState} from 'react'
import type {Encounter} from './types'
import {date} from './types'
import {api} from './api'

type Input = {value:number;unit:string;source:string}
type Response = {
  revision:number
  measurements: Record<string,{kind:string;value:string;unit:string;measured:string;revision:number}>
  history:{outdated:boolean;at:string;actor:string;data:{inputs:Record<string,Input>;value:number;unit:string;version:string;history:number;citation:string}}[]
}

export function Arithmetic({e,clinic=false}:{e:Encounter;clinic?:boolean}){
  const [data,setData]=useState<Response>()
  const [busy,wait]=useState(false)
  const [message,report]=useState('')
  const [requestId,renew]=useState(()=>crypto.randomUUID())
  if(!e.demo || e.age<20 || e.scopeReason || e.pregnancyRelated) return null
  const call=async(form?:FormData)=>{
    report('')
    wait(true)
    const input=(key:string)=>clinic?{observation:Number(form?.get(key))}:{value:form?.get(key),unit:form?.get(key+'Unit')}
    try{
      const r=await api<Response>('/encounters/'+e.id+'/bmi',form?'POST':'GET',form?{requestId,revision:e.revision,height:input('height'),weight:input('weight')}:undefined)
      if(r.revision!==e.revision)throw Error('Reopen the latest history.')
      setData(r)
      renew(crypto.randomUUID())
    }catch(err){setData(undefined);report(err instanceof Error?err.message:'Check the saved history.')}
    finally{wait(false)}
  }
  return <details className="panel" onToggle={event=>{if(event.currentTarget.open)void call();else setData(undefined)}}>
    <summary>Fictional BMI exercise</summary>
    <p>Arithmetic demonstration only. Uses kilograms divided by height in metres squared. No clinical thresholds are enabled.</p>
    {message && <p role="alert">{message} <button className="text-button" onClick={()=>void call()}>Reload readings</button></p>}
    {busy && <p role="status">Checking this revision…</p>}
    {data && e.confirmedRevision===e.historyRevision && <form onSubmit={ev=>{ev.preventDefault();void call(new FormData(ev.currentTarget))}}>
      {['height','weight'].map(k=><div key={k}>
        {clinic?<label>Observed {k}
          <select name={k} required defaultValue="">
            <option value="">Choose a current reading</option>
            {Object.values(data.measurements).filter(m=>m.kind===k).map(m=><option key={m.revision} value={m.revision}>{m.value} {m.unit} · {date(m.measured,true)}</option>)}
          </select>
        </label>:<>
          <label>Fictional {k}<input name={k} inputMode="decimal" autoComplete="off" required /></label>
          <label>Unit for {k}<select name={k+'Unit'} required defaultValue="">
            <option value="">Choose unit</option>
            {(k==='height'?['cm','in','m']:['kg','lb']).map(u=><option key={u}>{u}</option>)}
          </select></label>
        </>}
      </div>)}
      {clinic && ['height','weight'].map(k=>Object.values(data.measurements).some(m=>m.kind===k)?null:<p key={k}>Missing {k}. Record a measurement in the visit queue.</p>)}
      <button className="secondary" disabled={busy}>Calculate and save BMI</button>
    </form>}
    {e.confirmedRevision!==e.historyRevision && <p>Confirm the latest history before calculating.</p>}
    <div aria-live="polite">{data?.history.map(v=><section key={v.at}>
      <strong>{v.outdated?'Outdated · ':''}{v.data.value.toFixed(1)} {v.data.unit}</strong>
      <p>{date(v.at,true)} · {v.actor} · history {v.data.history} · {v.data.version}</p>
      {Object.entries(v.data.inputs).map(([key,x])=><p key={key}>{key} · {x.value} {x.unit} · {x.source}</p>)}
      <small>{v.data.citation}</small>
    </section>)}</div>
  </details>
}
