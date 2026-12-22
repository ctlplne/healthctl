import {useState} from 'react'
import {api} from './api'
import {date} from './types'

type Reading = {
  control:string; order:string; code:string; label:string; value:string
  unit:string; flag:string; range:string; status:string; collected:string; sent:string
}
type Record = {at:string; result:Reading; revision:number; replaces?:number; author:number}
type Reply = {status:'preview'|'AA'|'AE'|'AR'; result?:Reading; note?:string; receipt?:string; ack?:string}

const example=String.raw`MSH|^~\&|LAB|SYNTH|HEALTHCTL|LOCAL|20260203140500+0000||ORU^R01^ORU_R01|MSG-01|T|2.5.1
PID|1||SYN-001^^^LOCAL^MR||Ivy^Fictional||19840516
OBR|1||ORDER-01|PANEL^Test panel^L|||20260203121500+0000
OBX|1|NM|EX01^Example marker^L||12.5|mg/dL|10-12|H|||F`

function Value({r}:{r:Reading}){
  return <div>
    <strong>{r.label} ({r.code}) · {r.value} {r.unit}</strong>
    <p>Source flag {r.flag||'absent'} · Printed range {r.range||'absent'} · {r.status==='F'?'Final':'Correction'}</p>
    <p>Collected {date(r.collected,true)} · Sent {date(r.sent,true)} · Order {r.order} · Message {r.control}</p>
  </div>
}

export function TestLab({base,changed}:{base:string;changed:()=>Promise<unknown>}){
  const [rows,show]=useState<Record[]>()
  const [message,edit]=useState('')
  const [reply,report]=useState<Reply>()
  const [confirmed,confirm]=useState(false)
  const [busy,wait]=useState(false)
  const [error,fail]=useState('')
  const path=base+'/test-lab'
  const reset=(text:string)=>{edit(text);report(undefined);confirm(false);fail('')}
  const load=async()=>{
    show(undefined)
    const data=await api<{history:Record[]}>(path)
    show(data.history)
  }
  const run=async(action:'preview'|'save'|'load')=>{
    wait(true);fail('')
    try {
      if(action==='load'){reset('');await load();return}
      const data=await api<Reply>(path,'POST',{message,revision:rows?.length,confirm:action==='save',receipt:reply?.receipt})
      report(data)
      confirm(false)
      if(data.status==='AA'){
        edit('')
        await Promise.all([load(),changed()])
      }
    }catch{
      show(undefined)
      report(undefined)
      fail('Reopen this section to check saved messages before retrying. Confirm your session is active.')
    }finally{wait(false)}
  }
  return <details className="panel" onToggle={e=>{
    if(e.currentTarget.open)void run('load')
    else {reset('');show(undefined)}
  }}>
    <summary>Test laboratory connector</summary>
    <p>Read-only HL7 v2.5.1 · Fictional ORU results only. No network, chart write-back or interpretation. Kept apart from history, models and exports. New messages invalidate prior drafts.</p>
    {busy && <p role="status">Checking visit and result…</p>}
    {error && <p role="alert">{error}</p>}
    {rows && <>
      <p>Test with Fictional Ivy, hospital record SYN-001, born in 1984. Register these details on a new fictional visit first.</p>
      <fieldset disabled={busy}>
        <legend>Local message review</legend>
        <button type="button" className="secondary" onClick={()=>reset(example)}>Load fictional ORU</button>
        <label>HL7 message<textarea value={message} rows={5} maxLength={8192} autoComplete="off" spellCheck={false} onChange={e=>reset(e.target.value)}/></label>
        <button type="button" className="secondary" disabled={!message} onClick={()=>void run('preview')}>Check identity and preview</button>
        {reply?.result && <>
          <Value r={reply.result}/>
          <label><input type="checkbox" checked={confirmed} onChange={e=>confirm(e.target.checked)}/> I checked the person, source, order, flags and result.</label>
          <button type="button" disabled={!confirmed} className="primary" onClick={()=>void run('save')}>Accept test result</button>
        </>}
        {reply && reply.status!=='preview' && <div role={reply.status==='AA'?'status':'alert'}>
          <p>{reply.status==='AA'?'Acknowledged':'Quarantined in this form only'} · {reply.note}</p>
          {reply.ack && <p>Local acknowledgment only<br/><code style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{reply.ack}</code></p>}
        </div>}
        {message && <button type="button" className="text-button" onClick={()=>reset('')}>Discard message</button>}
      </fieldset>
      {[...rows].reverse().map(row=><section key={row.revision}>
        <h4>#{row.revision} · {rows.some(r=>r.replaces===row.revision)?'Superseded':'Current'} {row.replaces?'· Corrects #'+row.replaces:''}</h4>
        <Value r={row.result}/>
        <p>Accepted by clinician {row.author} · {date(row.at,true)}</p>
      </section>)}
    </>}
  </details>
}
