import { useExpired, verifyResult, type CheckedSearch } from './currentEvidence'
import { ResearchComparison, type FeatureComparison } from './researchComparison'
import { Rechecks } from './rechecks'
import { AnswerCheck } from './answerCheck'
import { AssignedComparison } from './comparison'
import {TestLab} from './testLab'
import { Arithmetic } from './arithmetic'
import { MedicineChecks } from './medicineChecks'
import { useEffect, useId, useRef, useState } from 'react'
import { api, RequestError } from './api'
import { PassageView, RetrievalTrace, type SearchResult } from './evidence'
import { date, type Encounter } from './types'

import { DocumentComparison, type ClinicalDraft as Draft } from './documentReview'

const templates = {
  referral: 'Referral letter',
  history: 'Consultation history',
  handout: 'Visit handout',
  summary: 'Minimized case summary',
}
type Research = { evidence: SearchResult & { comparison?: FeatureComparison[] }; missing: string[]; revision: number }

export function Consultation({ e }: { e: Encounter }) {
  const base = '/encounters/' + e.id
  const [labVersion, refreshLab] = useState(0)
  const [query,setQuery] = useState('')
  const scope = useId()
  const [answer,setAnswer] = useState<Research & {evidence:CheckedSearch}>()
  const expired = useExpired(answer?.evidence)
  const pending = useRef<{ key: string; id: string } | null>(null)
  const lookup = useRef(0)
  const listRequest = useRef(0)
  const [outdated, setOutdated] = useState(false)
  const [setAside, saveAside] = useState('')
  const [documents,setDocuments] = useState<Draft[]>([])
  const [kind,setKind] = useState('referral')
  const [note,setNote] = useState('')
  const [previous,setPrevious] = useState('')
  const [busy,setBusy] = useState(false)
  const [message,setMessage] = useState('')
  const [error,setError] = useState('')
  const confirmed = !outdated && e.confirmedRevision > 0 && e.confirmedRevision === e.historyRevision
  const refresh = async () => {
    const request = ++listRequest.current
    const result = await api<{documents: Draft[]; revision: number}>(base+'/drafts')
    if (request !== listRequest.current) return []
    if (result.revision !== e.revision) {
      setOutdated(true)
      setAnswer(undefined)
      setDocuments([])
      throw Error('The history changed. Reopen the visit to see the current version.')
    }
    setDocuments(result.documents)
    return result.documents
  }
  const run = async (job: () => Promise<void>) => {
    setBusy(true)
    setError('')
    setMessage('')
    try {await job()} catch (err) {
      if (err instanceof RequestError && err.status === 409) {
        setAnswer(undefined)
        setDocuments([])
        setOutdated(true)
      }
      setError(err instanceof Error ? err.message : 'Reopen the visit to try again.')
    } finally {setBusy(false)}
  }
  useEffect(() => {
    void run(async () => {await refresh()})
  }, [base])
  const save = (approve = false, source?: Draft) => run(async () => {
    const fields = {
      revision:e.revision, kind:source?.kind || kind, note:source?.note ?? note,
      previous:source?.id || previous, approve,
    }
    const key = JSON.stringify([base, fields])
    if (pending.current?.key !== key) pending.current = { key, id:crypto.randomUUID() }
    await api(base+'/drafts','POST',{...fields, requestId:pending.current.id})
    await refresh()
    pending.current = null
    if (!approve) {
      setPrevious('')
      setNote('')
    }
    setMessage(approve ? 'Document approved. The history and AI review status are unchanged.' : 'Saved a separate draft.')
  })
  const search = () => {
    const request = ++lookup.current
    setAnswer(undefined)
    void run(async () => {
      const result = await api<Research>(base+'/research','POST',{query,revision:e.revision})
      if (request !== lookup.current) return
      if (result.revision !== e.revision) throw new RequestError(409,'The history changed. Reopen the visit.')
      const evidence = await verifyResult(result.evidence,{base,revision:e.revision})
      if (request === lookup.current) setAnswer({...result,evidence})
    })
  }
  const output = (doc:Draft, print:boolean) => run(async () => {
    const current = await refresh()
    if (!current.some(d => d.id===doc.id && d.approved && !d.outdated)) throw Error('The history changed. Open the latest revision.')
    const approved=await api<Draft>(base+'/document-output','POST',{id:doc.id,action:print?'print':'copy'})
    if(!approved.approved || approved.outdated || JSON.stringify(approved.lines)!==JSON.stringify(doc.lines)) throw Error('The saved document changed. Reopen it before sharing.')
    if (print) {
      const article = document.getElementById('document-'+doc.id)
      if (!article?.isConnected) throw Error('Reopen the document before printing.')
      article.classList.add('printing')
      try {window.print()} finally {article.classList.remove('printing')}
    } else {
      await navigator.clipboard.writeText([
        templates[doc.kind as keyof typeof templates], 'Approved document · '+doc.author+' · history '+doc.history+' · '+doc.created,
        ...doc.lines.map(l=>l.text+' ['+l.origin+' '+l.ref+']'),
      ].join('\n'))
      setMessage('Copied the document with source references.')
    }
  })
  return <section className="consultation">
    <h2>Clinical workspace</h2>
    <p>Attached history revision {e.historyRevision} · {outdated ? 'Outdated · reopen this visit' : confirmed ? 'Confirmed by the user' : 'Awaiting confirmation'}</p>
    {error && <p role="alert">{error}</p>}
    <p role="status">{busy ? 'Checking the saved revision…' : message}</p>
    <TestLab key={base} base={base} changed={async()=>{
      lookup.current++
      setAnswer(undefined)
      refreshLab(v=>v+1)
      setDocuments([])
      if (note) saveAside(note)
      setPrevious('')
      setNote('')
      await run(async () => { await refresh() })
    }} />
    <Rechecks key={base+":"+e.revision+":"+labVersion} encounter={e} />
    <AssignedComparison base={base} key={base+labVersion} />
    <Arithmetic key={"bmi-"+e.id+e.revision} e={e} clinic />
    <MedicineChecks key={e.id+e.revision} e={e} />
    {e.scopeReason && <p role="note">History only. {e.scopeReason} Chart searches and new documents are unavailable. You can still search the library separately.</p>}
    {!e.scopeReason && confirmed && <>
      <AnswerCheck e={e} clinician />
      <form onSubmit={ev => {
        ev.preventDefault()
        search()
      }}>
        <div className="callout search-scope" role="note" aria-label="History attached to this search">
          <strong>Searching with history revision {e.historyRevision}</strong>
          <p id={scope}>The local library filters by age {e.age} and compares confirmed, current self-reports with source passages. No model receives the chart for this search.</p>
          <p>For a general question, return to the clinic and choose <b>Standalone evidence search</b>.</p>
        </div>
        <label>Question about this history
          <input aria-describedby={scope} autoComplete="off" maxLength={512} required value={query} placeholder="For example, symptoms of hay fever" onChange={ev => {lookup.current++;setQuery(ev.target.value);setAnswer(undefined)}} />
        </label>
        <button disabled={busy} className="secondary">Find relevant passages</button>
      </form>
      {expired && <p role="status">Source check expired. Search again to check this visit and the active collection.</p>}
      {answer && !expired && <div className="research-answer" aria-live="polite">
        <p><strong>Local evidence review</strong> · confirmed history revision {e.historyRevision}. Only current self-reported findings can match a passage. No chart text leaves this installation for this search.</p>
        <p>{answer.evidence.reason}</p>
        <RetrievalTrace result={answer.evidence} />
        <small>Local topic lookup · collection {answer.evidence.corpusVersion} · Access checked {date(answer.evidence.checked,true)}</small>
        <ResearchComparison evidence={answer.evidence} answers={e.answers} facts={e.facts} />
        {answer.evidence.passages.map(p => <PassageView key={p.collection+'/'+p.version+'/'+p.id} p={p} />)}
        {answer.evidence.conflicts?.map(c => <p key={c}>Conflicting guidance · {c}</p>)}
        {!answer.evidence.comparison && answer.evidence.claimLinks?.map(link => <p key={link.passageId+link.quote}>“{link.quote}” · {link.passageId} · Reported finding · {link.factIds.map(id => id+" · "+(e.facts.find(f => f.id===id)?.quote || "Source unavailable")).join(', ')}</p>)}
        {answer.missing?.length > 0 && <details><summary>Missing details</summary><ul>{answer.missing.map((g,i) => <li key={i}>{g}</li>)}</ul></details>}
      </div>}
      {setAside && <details className="callout">
        <summary>Unsaved wording set aside after a lab change</summary>
        <p>Review these words against the current sources before reusing them in a new draft.</p>
        <p>{setAside}</p>
        <button type="button" className="secondary" onClick={() => saveAside('')}>Dismiss set-aside wording</button>
      </details>}
      <form onSubmit={ev => {ev.preventDefault();void save()}}>
        <label>Document template<select disabled={busy || !!previous} value={kind} onChange={ev => {setKind(ev.target.value);setNote('')}}>
          {Object.entries(templates).map(([key,name]) => <option key={key} value={key}>{name}</option>)}
        </select></label>
        {kind==='summary' ? <p>Omits free text. Removing identifiers cannot guarantee anonymity.</p>
          : <label>{kind==='referral' ? 'Recipient and reason for referral' : 'Clinician wording'}
            <textarea disabled={busy} autoComplete="off" maxLength={4000} value={note} onChange={ev => setNote(ev.target.value)} />
          </label>}
        <p>Development template. No model is used. Nothing is sent externally.</p>
        <button className="primary" disabled={busy}>{previous ? 'Save revision' : 'Create draft'}</button>
        {previous && <button className="secondary" type="button" onClick={() => {setPrevious('');setNote('')}}>Cancel edit</button>}
      </form>
    </>}
    {documents.map(d => {
      const older = !!e.scopeReason || d.outdated || documents.some(other => other.previous === d.id)
      return <article id={'document-'+d.id} className="authored" key={d.id}>
        <h3>{templates[d.kind as keyof typeof templates]} · {older ? 'Outdated' : d.approved ? 'Approved document' : 'Draft'}</h3>
        <p>{d.author} · {date(d.created,true)} · history {d.history} · measurements {d.measurementRevision} · lab {d.labRevision} · {d.template}</p>
        {!e.scopeReason && d.outdated && <p>Check the latest history, measurements, lab results and template. Create a new draft for review before sharing.</p>}
        {d.previous && <DocumentComparison previous={documents.find(v=>v.id===d.previous)} current={d} />}
        {d.lines.map((l,i) => <p key={i} className={l.origin==='warning' ? 'clinic-warning' : ''}>{l.text} <small>[{l.origin} · {l.ref}]</small></p>)}
        {!older && confirmed && <div className="actions">
          {d.approved ? <>
            <button className="secondary" disabled={busy} onClick={()=>void output(d,true)}>Print document</button>
            <button className="secondary" disabled={busy} onClick={()=>void output(d,false)}>Copy with sources</button>
          </> : <>
            {d.kind!=='summary' && <button className="secondary" disabled={busy || !!previous || !!note} onClick={()=>{setPrevious(d.id);setNote(d.note);setKind(d.kind)}}>Edit wording</button>}
            <button className="secondary" disabled={busy || !!previous} onClick={()=>void save(true,d)}>Approve this document only</button>
          </>}
        </div>}
      </article>
    })}
  </section>
}
