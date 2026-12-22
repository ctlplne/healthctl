import { api } from './api'
import {useState} from 'react'
import type {Encounter} from './types'
import type {ReportRow} from './records'

export type Compared = {code?:string; source:string; row:ReportRow; id:string; demo:boolean}
const isoDay = (text:string)=>/^\d{4}-\d{2}-\d{2}$/.test(text) && !isNaN(Date.parse(text)) && new Date(text).toISOString().slice(0,10)===text ? text : ''

type Aliases = Record<string,string> | null
function groupName(row:ReportRow, aliases?:Aliases) {
  const name = row.name.trim()
  return aliases && Object.hasOwn(aliases,name) ? aliases[name] : name
}
export function groupedRows(items:Compared[], byFlag:boolean, aliases?:Aliases){
  const grouped=new Map<string,Compared[]>()
  for(const item of items){
    const r=item.row
    if(r.uncertain || r.subject!=='self')continue
    const key=JSON.stringify([item.demo,item.code || "",groupName(r,aliases),r.units.trim(),r.units.trim()?'':item.id])
    grouped.set(key,[...grouped.get(key)||[],item])
  }
  const flagged=(x:Compared)=>Number(Boolean(x.row.flag.trim()))
  const order=(x:Compared,y:Compared)=>(byFlag?(flagged(y)-flagged(x)):0)||isoDay(y.row.collectionDate).localeCompare(isoDay(x.row.collectionDate))||x.id.localeCompare(y.id)
  return [...grouped.values()].map(g=>g.sort(order)).sort((a,b)=>order(a[0],b[0]))
}

export function Comparisons({entries,onOpen,aliases,lab}:{entries:Encounter[];onOpen?:(id:string)=>void;aliases?:Aliases;lab?:Compared[]}){
  const [flag,setFlag]=useState(true)
  const items=lab || entries.flatMap(e=>(e.reportReviews||[]).filter(v=>v.active&&!v.withdrawn).map(v=>({source:e.id,id:e.id+'/'+v.id,row:v.row,demo:e.demo})))
  const groups=groupedRows(items,flag,aliases)
  if(!groups.length)return lab ? <p>No accepted test results in assigned visits.</p> : null
  return <details className="panel" open={lab ? true : undefined}>
    <summary>{lab ? 'Accepted lab values · fictional only' : 'Compare confirmed report entries'}</summary>
    <p>{aliases ? 'Only reviewed aliases or exact labels with the same units are grouped.' : 'Only identical printed labels and units are grouped.'} Missing units keep entries separate. No clinical equivalence or direction of change is inferred. An absent flag does not establish a normal result.</p>
    <label>Order reports
      <select value={flag?'flags':'date'} onChange={e=>setFlag(e.target.value==='flags')}>
        <option value="flags">Printed flags first</option>
        <option value="date">Newest collection date first</option>
      </select>
    </label>
    {groups.map(g=><section className="profile-row" key={g[0].id}>
      <h3>{g[0].demo?'Fictional · ':''}{groupName(g[0].row,aliases)}{g[0].code && ` (${g[0].code})`} · {g[0].row.units || 'Units missing'}</h3>
      {g.map(({row:r,source,id})=><div className="comparison-line" key={id}>
        <strong>{r.name} · {r.value} {r.units} {r.flag && ' · Printed flag '+r.flag}</strong>
        <p>Collected {r.collectionDate||'date unavailable'}{!lab && ' · Issued '+(r.issueDate||'date unavailable')}</p>
        <p>Printed range {r.referenceRange||'unavailable'} · {r.locator}</p>
        {onOpen&&<button type="button" className="text-button" onClick={()=>onOpen(source)}>Open source encounter</button>}
      </div>)}
    </section>)}
  </details>
}


export function AssignedComparison({base}:{base:string}) {
  const [data,setData] = useState<{rows:Compared[];aliases?:Aliases}>()
  const [busy,wait] = useState(false)
  const [error,fail] = useState('')
  const load = async () => {
    setData(undefined)
    fail('')
    wait(true)
    try { setData(await api(base+'/lab-comparison')) }
    catch(err) { fail(err instanceof Error ? err.message : 'Unable to compare results. Reopen this visit.') }
    finally { wait(false) }
  }
  return <section className="panel">
    <h3>Compare laboratory results</h3>
    <p>Open the latest accepted test message per order for this person across visits currently assigned to you. No history or message identifiers are included.</p>
    <button type="button" className="secondary" onClick={() => void load()} disabled={busy}>
      {busy ? 'Loading results…' : data ? 'Refresh assigned results' : 'Compare assigned results'}
    </button>
    {error && <p role="alert">{error}</p>}
    {data && <Comparisons entries={[]} aliases={data.aliases} lab={data.rows} />}
  </section>
}
