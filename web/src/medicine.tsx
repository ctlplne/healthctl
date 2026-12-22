import {useEffect, useState} from 'react'
import {api} from './api'

type Match = {choice:string; compositionCount:number; label:string}

export function MedicineChoices({name, selection, set}: {name:string; selection:string; set:(value:string)=>void}) {
  const [options, show] = useState<Match[]>()
  const [failed, fail] = useState(false)
  useEffect(()=>{
    if(!name.trim()) return
    const abort = new AbortController()
    const timer = setTimeout(()=>{
      api<{matches:Match[]}>('/medicines/search','POST',{name},{signal:abort.signal})
        .then(data=>{ if(!abort.signal.aborted) show(data.matches) })
        .catch(()=>{ if(!abort.signal.aborted) fail(true) })
    },260)
    return ()=>{ clearTimeout(timer); abort.abort() }
  },[name])
  const ambiguous = options?.some(m=>m.compositionCount>1)
  return <div className="medicine-options">
    <p className="status">Local dictionary · Fictional examples only. Try “Example Orchid Amber”. Check the strip or prescription together. A match cannot confirm use.</p>
    <div aria-live="polite">
      {failed && <p>Lookup unavailable. You can keep your own words.</p>}
      {options?.length === 0 && <p>No match in this dictionary.</p>}
      {ambiguous && <p>Which composition is on the strip or box?</p>}
    </div>
    {!!options?.length && <label>Product match
      <select value={selection} onChange={e=>set(e.target.value)}>
        <option value="">Keep my own words without a match</option>
        {options.map(m=><option key={m.choice} value={m.choice}>{m.label}</option>)}
        <option value="unknown">I don’t know the composition</option>
      </select>
    </label>}
    {options?.filter(m=>m.choice===selection).map(m=><p key={m.choice}>{m.label}</p>)}
  </div>
}
