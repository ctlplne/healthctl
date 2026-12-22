import {useState} from 'react'
import type {Encounter} from './types'
import {api} from './api'

type Check = {
  history:number
  version:string
  stale:boolean
  checked:number
  truncated:boolean
  unchecked:string[]
  findings:{kind:string; severity:string; left:string; right:string; reason:string; source:string; quote:string}[]
}

export function MedicineChecks({e}:{e:Encounter}) {
  const [checks, show]=useState<Check[]>()
  const [failed, fail]=useState(false)
  const [pending, wait]=useState(false)
  const source=(id:string)=>e.facts.find(f=>f.id===id)?.quote || 'Source unavailable'
  const refresh=async()=>{
    wait(true)
    show(undefined)
    fail(false)
    try {
      const response=await api<{revision:number;checks:Check[]|null}>('/encounters/'+e.id+'/medicine-checks')
      if(response.revision!==e.revision) throw Error()
      show(response.checks || [])
    } catch {fail(true)} finally {wait(false)}
  }
  return <details className="medicine-checks" onToggle={event=>{
    if(event.currentTarget.open) void refresh()
    else show(undefined)
  }}>
    <summary>Medicine checks for the clinician</summary>
    <p>Fictional test rules only. No clinical clearance. Compare with the original label and ask about actual use. Food, alcohol, herbal products, kidney and liver function, pregnancy and dose are outside these checks.</p>
    {failed && <p role="alert">Checks unavailable. Reopen the latest confirmed history.</p>}
    {pending && <p role="status">Loading saved checks…</p>}
    {e.scopeReason && <p>History only. Earlier checks are outdated.</p>}
    {!e.scopeReason && checks && !checks.some(c=>!c.stale && c.history===e.confirmedRevision) && <p>No checks saved for this revision.</p>}
    {checks?.slice().reverse().map(c=><section key={c.history}>
      <h3>{e.scopeReason || c.stale || c.history!==e.confirmedRevision ? 'Outdated · ' : ''}History {c.history} · {c.checked} matched</h3>
      <p>Computed by the app from {c.version}</p>
      {c.unchecked.map(id=><p key={id}>Not checked · unmatched entry {id} · {source(id)}</p>)}
      {c.truncated && <p role="alert">Incomplete list. Only the first 100 findings are displayed.</p>}
      {c.checked>0 && c.findings.length===0 && <p>No issue found for the matched entries in the fictional lists.</p>}
      {c.checked===0 && <p>No matched medicines to check.</p>}
      {c.findings.map((finding,i)=><section className="profile-row" key={i}>
        <strong>{finding.kind} · {finding.severity} · {finding.reason}</strong>
        <p>{finding.left} · {source(finding.left)}</p>
        <p>{finding.right} · {source(finding.right)}</p>
        <p>{finding.source} · “{finding.quote}”</p>
      </section>)}
    </section>)}
  </details>
}
