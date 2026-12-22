import { useEffect, useId, useRef, useState } from 'react'
import { api, RequestError } from './api'
import { date, type Answer, type Encounter, type Fields } from './types'
import { questionLabel } from './visitPrep'

type Review = {
  status: 'unavailable' | 'none' | 'requested' | 'withdrawn' | 'unchanged' | 'discuss'
  revision?: number
  version?: string
  answerId?: string
  updatedAt?: string
}

function available(a: Answer) {
  return a.active && !a.sourceOutdated && ['concern','reply','background'].includes(a.kind)
}

function selectedAnswer(state: Review, e: Encounter) {
  return e.answers.find(a => a.id === state.answerId && available(a))
}

function checkResult(result: Review, e: Encounter, change?: Fields) {
  if (!result || (result.status !== 'unavailable' && (
    result.revision !== e.revision || !result.version ||
    (result.status !== 'none' && (
      !['requested','withdrawn','unchanged','discuss'].includes(result.status) ||
      !selectedAnswer(result,e) || !result.updatedAt || !Number.isFinite(Date.parse(result.updatedAt))
    ))
  )) || (change && (result.status !== (change.action === 'request' ? 'requested' : change.action)
    || change.answerId !== result.answerId || result.version === change.version))) {
    throw Error('The visit changed or the reply could not be verified. Reopen the saved history.')
  }
  return result
}

function Quote({answer}: {answer: Answer}) {
  return <div className="answer-quote">
    <strong>{questionLabel(answer)}</strong>
    <blockquote>{answer.text}</blockquote>
    {answer.by && <small>Answered by the person’s {answer.by}</small>}
  </div>
}

export function AnswerCheck({e,clinician=false}: {e: Encounter; clinician?: boolean}) {
  if (e.scopeReason || e.pending || !e.confirmedRevision || e.confirmedRevision !== e.historyRevision) return null
  return <CurrentCheck key={e.id+':'+e.revision+':'+clinician} e={e} clinician={clinician}/>
}

function CurrentCheck({e,clinician}: {e: Encounter; clinician: boolean}) {
  const title = useId()
  const [state,setState] = useState<Review>()
  const [error,setError] = useState('')
  const [selected,setSelected] = useState('')
  const [approved,setApproved] = useState(false)
  const [busy,setBusy] = useState(true)
  const active = useRef<AbortController | null>(null)
  const path = '/encounters/'+e.id+'/answer-check'
  const options = e.answers.filter(available)
  const preview = options.find(a => a.id === selected)
  const current = state && selectedAnswer(state,e)
  const waiting = state?.status === 'requested'

  const read = async (change?: Fields) => {
    if (active.current) return
    const controller = new AbortController()
    active.current = controller
    setBusy(true)
    setError('')
    try {
      const result = await api<Review>(path,change ? 'POST' : 'GET',change,{signal:controller.signal})
      if (!controller.signal.aborted) setState(checkResult(result,e,change))
    } catch (err) {
      if (controller.signal.aborted) return
      setState(undefined)
      setError(err instanceof RequestError && err.status === 409
        ? 'This review changed. Refresh it or reopen the saved history.'
        : change ? 'The reply could not be verified. Refresh to see what was saved before trying again.'
          : 'Could not check the request. Refresh or reopen the visit.')
    } finally {
      if (!controller.signal.aborted) {
        active.current = null
        setSelected('')
        setApproved(false)
        setBusy(false)
      }
    }
  }
  useEffect(() => {
    void read()
    return () => {active.current?.abort(); active.current = null}
  },[])
  const send = (action: 'request' | 'withdrawn' | 'discuss' | 'unchanged') => {
    if (!state?.version || busy || (action === 'request' && (!preview || !approved))) return
    void read({action,approved:true,id:crypto.randomUUID(),version:state.version,revision:e.revision,
      answerId:action === 'request' ? preview?.id : current?.id})
  }

  return <section className="panel answer-check" aria-labelledby={title}>
    <div className="row-heading">
      <h3 id={title}>{clinician ? 'Check an answer together' : 'Questions from your clinician'}</h3>
      <button type="button" className="secondary" disabled={busy} onClick={() => void read()}>Refresh request</button>
    </div>
    {error && <p role="alert">{error}</p>}
    <div role="status">
      {busy ? 'Checking the saved request…' : state && <>
        {state.status === 'unavailable' && 'Review requires a current visit link, a confirmed history and an assigned clinician.'}
        {state.status === 'none' && 'No request yet.'}
        {waiting && (clinician ? 'Waiting for a reply in the visit.' : 'Does this answer still read correctly?')}
        {state.status === 'withdrawn' && 'The clinician withdrew this request.'}
        {state.status === 'unchanged' && (clinician ? 'The visit user says this reads correctly.' : 'You said this reads correctly.')}
        {state.status === 'discuss' && (clinician ? 'The visit user would like to discuss this in person.' : 'You asked to discuss this in person.')}
        {state.updatedAt && <small> · {date(state.updatedAt,true)}</small>}
      </>}
    </div>
    {state && state.status !== 'unavailable' && <>
      {current && state.status !== 'withdrawn' && <Quote answer={current}/>}
      {clinician && !waiting && options.length > 0 && <>
        <label>Answer to check
          <select value={selected} disabled={busy} onChange={ev=>{setSelected(ev.target.value);setApproved(false)}}>
            <option value="">Choose one answer</option>
            {options.map((a,i)=><option key={a.id} value={a.id}>{i+1}. {questionLabel(a)}</option>)}
          </select>
        </label>
        {preview && <>
          <p>They will see “Does this answer still read correctly?” with the answer below.</p>
          <Quote answer={preview}/>
          <label className="check"><input type="checkbox" checked={approved} disabled={busy}
            onChange={ev=>setApproved(ev.target.checked)}/>I checked this answer and approve the request.</label>
          <button type="button" className="primary" disabled={!approved || busy} onClick={()=>send('request')}>Ask in this visit</button>
        </>}
      </>}
      {waiting && current && (clinician
        ? <button type="button" className="secondary" disabled={busy} onClick={()=>send('withdrawn')}>Withdraw request</button>
        : <>
          <p>Your reply goes to your assigned clinician. To make a change, <a href={'#answer-'+current.id}>go to this answer</a>, select Correct answer and confirm your updated history.</p>
          <div className="actions">
            <button type="button" className="primary" disabled={busy} onClick={()=>send('unchanged')}>This reads correctly</button>
            <button type="button" className="secondary" disabled={busy} onClick={()=>send('discuss')}>Discuss in person</button>
          </div>
        </>)}
      <p className="muted">Only visible in this visit. Refresh to check for changes. Replies leave the history unchanged. For urgent concerns, speak to staff now.</p>
    </>}
  </section>
}
