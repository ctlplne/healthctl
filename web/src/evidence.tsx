import { useEffect, useRef, useState } from 'react'
import { matchesPassage, matchesSavedPassage, unavailable, useExpired, verifyResult, type CheckedSearch } from './currentEvidence'
import { BookOpen, Search } from 'lucide-react'
import { date, type Fact } from './types'
import { api } from './api'
import { Callout, PageTitle } from './shared'
import type { Run } from './forms'

type Access = {kind:string; audience:string; attribution:string; jurisdiction:string; until:string; reviewUntil?:string; index:boolean; display:boolean; model:boolean; redistribute:boolean; supersedes?:string}
export type Passage = {
  manifestHash?: string
  license?: Access
  id: string
  collection: string
  version: string
  title: string
  section: string
  text: string
  publisher: string
  url: string
  published: string
  population: string
  limitations: string
  rights: string
  rightsUrl: string
  verified: string | boolean
  reviewStatus: string
  status: string
  conflictsWith: string[]
}
export type SearchResult = {
  trace?:{method:string; populationFilter:boolean; included:number; rank:{reference:string; mode:string; matched:number; score:number}[]}
  relation?: string
  claimLinks?: { passageId: string; quote: string; factIds: string[] }[]
  corpusVersion: string
  outcome: string
  reason: string
  passages: Passage[]
  conflicts: string[]
}
type Collection = {
  contentHash:string
  access?:Access
  usable:boolean
  reviewBlocked?:boolean
  id: string
  version: string
  title: string
  origin: string
  status: string
  installedAt: string
  passages: number
}
type Catalog = { collections: Collection[]; corpusVersion: string
  coverage: {source:string;publisher:string;topics:string[];region:string;population:string;limitations:string;verified:string}[]
}

export function RetrievalTrace({result}:{result:SearchResult}) {
  const t=result.trace
  if(!t) return null
  return <details className="retrieval">
    <summary>How these passages were found</summary>
    <p>{t.method} · {t.included} eligible passages · {t.populationFilter ? 'Age filter applied' : 'General lookup'}</p>
    <p>Scores order text matches. They do not measure evidence quality or medical likelihood. No model requests.</p>
    {t.rank.map(r=><p key={r.reference}>{r.reference} · {r.mode}{r.score>0 && ' · '+r.matched+' terms · '+r.score+' points'}</p>)}
  </details>
}
const referencePath = (p: Passage) =>
  '/evidence/' +
  [p.collection, p.version, p.id].map(encodeURIComponent).join('/')
function link(url: string) {
  try {
    const u = new URL(url)
    return u.protocol === 'https:' || u.protocol === 'http:'
      ? u.href
      : undefined
  } catch {
    return undefined
  }
}
function PassageOrigin({p}:{p:Passage}) {
  const kind = p.license?.kind==='institutional' ? 'Institutional excerpt' :
    p.license?.kind==='licensed' ? 'Licensed excerpt' : 'Source excerpt'
  return <p className="metadata">{kind} · {p.collection}/{p.version}/{p.id} · Checked {p.verified || 'date unavailable'}</p>
}

export function PassageView({ p }: { p: Passage }) {
  return (
    <div className="citation">
      <h3>{p.title}</h3>
      <p className="metadata">
        {[p.publisher, p.published, p.section].filter(Boolean).join(' · ')}
      </p>
      <PassageOrigin p={p}/>
      <blockquote>{p.text}</blockquote>
      <dl className="citation-meta">
        {[
          ['Population', p.population],
          ['Applicability', p.limitations],
          ['Review status', p.reviewStatus],
          ['Record checked', String(p.verified || 'Unspecified')],
          ['Collection', p.collection + ' · ' + p.version],
          ['Availability', p.status],
          ['Reuse rights', p.rights],
          ...(p.license ? [['Source',p.license.kind+' · '+p.license.attribution],['Jurisdiction',p.license.jurisdiction],['Access ends (UTC)',p.license.until]] : []),
          ...(p.license?.reviewUntil ? [['Review due (UTC)',p.license.reviewUntil]] : []),
          ...(p.manifestHash ? [['Collection SHA-256',p.manifestHash]] : []),
        ].map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v || 'Unspecified'}</dd>
          </div>
        ))}
      </dl>
      {p.conflictsWith?.length > 0 && (
        <p>
          <strong>Related conflicting passages</strong> ·{' '}
          {p.conflictsWith.join(', ')}
        </p>
      )}
      {link(p.url) && (
        <a href={link(p.url)} target="_blank" rel="noreferrer">
          Publisher’s source
        </a>
      )}
      {link(p.rightsUrl) && (
        <>
          {' '}
          ·{' '}
          <a href={link(p.rightsUrl)} target="_blank" rel="noreferrer">
            Reuse terms
          </a>
        </>
      )}
    </div>
  )
}
export function EvidenceLookup({
  busy,
  run,
  initial = '',
  embedded = false,
}: {
  busy: boolean
  run: Run
  initial?: string
  embedded?: boolean
}) {
  const request = useRef(0)
  const [mode, setMode] = useState('question')
  const [query, setQuery] = useState(initial),
    [result, setResult] = useState<CheckedSearch | null>(null),
    [opened, setOpened] = useState<Passage | null>(null)
  const expired = useExpired(result)
  const clear = () => {
    request.current++
    setResult(null)
    setOpened(null)
  }
  useEffect(() => {
    setQuery(initial)
    clear()
    return () => { request.current++ }
  }, [initial])
  const search = async () => {
    clear()
    const id = request.current
    const r = await api<SearchResult>('/evidence/search', 'POST', { query, mode })
    if (id !== request.current) return
    const checked = await verifyResult(r)
    if (id === request.current) setResult(checked)
  }
  const inspect = async (p: Passage, snapshot: CheckedSearch) => {
    const id = ++request.current
    setOpened(null)
    try {
      const actual = await api<Passage>(referencePath(p))
      if (id !== request.current) return
      if (!matchesPassage(p, actual)) throw Error(unavailable)
      const checked = await verifyResult(snapshot)
      if (id !== request.current) return
      setResult(checked)
      setOpened(actual)
    } catch {
      if (id !== request.current) return
      clear()
      throw Error(unavailable)
    }
  }
  return (
    <>
      {!embedded && (
        <PageTitle
          title="Medical evidence"
          description="Search this installation’s reference collection."
        />
      )}
      <section className="panel">
        <div className="topic-mark">
          <BookOpen size={17} />
          Local reference collection
        </div>
        <h2>{embedded ? 'Medical source lookup' : 'Find a passage'}</h2>
        <p className="lede">
          Search by a medical question or condition. Results show the source
          passage, who it applies to, and its limitations.
          {mode === 'question' && ' Try “Can asthma cause wheezing?” or “What are the symptoms of dehydration?”'}
        </p>
        <form
          onSubmit={(ev) => {
            ev.preventDefault()
            run(search)
          }}
        >
          <fieldset>
            <legend>Search mode</legend>
            <div className="radios">
              <label>
                <input
                  type="radio"
                  name="search-mode"
                  checked={mode === 'question'}
                  onChange={() => {
                    setMode('question')
                    clear()
                  }}
                />
                Medical question
              </label>
              <label>
                <input
                  type="radio"
                  name="search-mode"
                  checked={mode === 'browse'}
                  onChange={() => {
                    setMode('browse')
                    clear()
                  }}
                />
                Browse passages
              </label>
            </div>
          </fieldset>
          <label>
            {mode === 'question' ? 'Medical question' : 'Search terms'}
            <input
              required
              readOnly={busy}
              minLength={2}
              maxLength={500}
              value={query}
              onChange={(ev) => { setQuery(ev.target.value); clear() }}
            />
          </label>
          <button className="primary" disabled={busy}>
            <Search size={16} />
            Search evidence
          </button>
        </form>
        {expired && <p role="status">Source check expired. Search again to check current access.</p>}
        {result && !expired && (
          <div aria-live="polite" className="evidence-results">
            <p className="metadata">
              Collection revision {result.corpusVersion} · Access checked {date(result.checked,true)}
            </p>
            <RetrievalTrace result={result} />
            {result.outcome === 'unavailable' || !result.passages?.length ? (
              <Callout title="No supporting passage found">
                {result.reason ||
                  'There is insufficient support in this collection for this question.'}
              </Callout>
            ) : (
              <>
                <h3>Matching passages</h3>
                <p>{result.reason}</p>
                {result.conflicts?.length > 0 && (
                  <Callout title="Sources may differ">
                    {result.conflicts.join(' · ')}
                  </Callout>
                )}
                {result.passages.map((p) => (
                  <div
                    className="history-row"
                    key={p.collection + '/' + p.version + '/' + p.id}
                  >
                    <h4>
                      {p.title} · {p.section}
                    </h4>
                    <PassageOrigin p={p}/>
                    <blockquote className="source-lines">{p.text}</blockquote>
                    <p>{p.limitations}</p>
                    <p className="metadata">
                      {p.publisher} · {p.published} · {p.population}
                    </p>
                    <button
                      className="text-button"
                      disabled={busy}
                      onClick={() => run(() => inspect(p, result))}
                    >
                      Inspect citation
                    </button>
                  </div>
                ))}
              </>
            )}
          </div>
        )}
        {opened && !expired && (
          <details open className="archive">
            <summary>Citation details</summary>
            <PassageView p={opened} />
          </details>
        )}
      </section>
    </>
  )
}
export function EvidenceManager({ busy, run, lead=false }: { busy: boolean; run: Run; lead?: boolean }) {
  const [catalog, setCatalog] = useState<Catalog | null>(null),
    [review, setReview] = useState<{hash:string;passages:Passage[]}>(),
    [pack, setPack] = useState(''),
    [rights, setRights] = useState(false),
    [reason, setReason] = useState(''),
    [error, setError] = useState('')
  const load = async () => setCatalog(await api<Catalog>(lead ? '/clinic/collections' : '/evidence'))
  useEffect(() => {
    void load().catch((err) => setError(err.message))
  }, [])
  return (
    <details className="panel" open={lead || undefined}>
      <summary>Evidence collections and rights</summary>
      {error && <p role="alert">{error}</p>}
      {catalog && (
        <>
          {lead ? <p>{catalog.collections.length ? 'Clinic versions only. Ask the owner about rollbacks or a change of audience.' : 'No clinic versions yet. The owner can stage a licensed collection under Model settings.'}</p> : <p className="metadata">Corpus revision {catalog.corpusVersion}</p>}
          <label>
            Reason for a collection status change
            <input
              maxLength={300}
              disabled={busy}
              value={reason}
              onChange={(ev) => setReason(ev.target.value)}
            />
          </label>
          {!lead && <details className="retrieval">
            <summary>Local coverage and gaps</summary>
            <p>Only accessible sources are listed. A missing topic has no coverage here.</p>
            {catalog.coverage?.map(c=><section key={c.source}>
              <h4>{c.publisher} · {c.region}</h4>
              <p>{c.source} · Checked {c.verified} · {c.population}</p>
              <p>{c.topics.join(' · ')}</p>
              <p>{c.limitations}</p>
            </section>)}
          </details>}
          {catalog.collections.map((c) => (
            <div className="history-row" key={c.id + c.version}>
              <h4>{c.title}</h4>
              <p>
                {c.id} · {c.version} · {c.status} · {c.passages} passages
              </p>
              <p className="metadata">{c.origin}</p>
              {c.access && <>
                <p>{c.access.kind} · {c.access.audience} · {c.access.jurisdiction} · {c.access.attribution}</p>
                <p>Access ends {c.access.until} UTC · Index {c.access.index?'yes':'no'} · Display {c.access.display?'yes':'no'}. Model and distribution permissions are recorded separately. Interactive use only.</p>
                {c.access.reviewUntil && <p>Review due {c.access.reviewUntil} UTC. Lookup stops on this date even if the license continues.</p>}
                {c.reviewBlocked && <Callout title="Collection unavailable">Check the review deadline, access period and indexing and display rights. Stage a new version with current review and rights before reuse.</Callout>}
                <p className="metadata">SHA-256 {c.contentHash}</p>
                {c.status==='quarantined' && !c.reviewBlocked && <button className="secondary" disabled={busy} onClick={()=>run(async()=>{
                  const p=await api<{passages:Passage[]}>('/evidence/collections/'+encodeURIComponent(c.id)+'/'+encodeURIComponent(c.version)+'/review')
                  setReview({hash:c.contentHash,passages:p.passages})
                })}>Inspect staged passages</button>}
                {!c.reviewBlocked && review?.hash===c.contentHash && <section>
                  {review.passages.map(p=><PassageView key={p.id} p={{...p,version:c.version,collection:c.id,status:c.status,license:c.access}} />)}
                  <p>Check permissions, population limits, source wording and content version. Record your review in the reason field above before activating.</p>
                </section>}
              </>}
              {lead && c.status!=='active' && c.status!=='quarantined'
                ? <p>{c.status==='withdrawn' ? 'A new version and rights review are required before reuse.' : 'Ask the owner to review a rollback.'}</p>
                : <button
                disabled={busy || !reason.trim() || (c.status!=='active' && c.reviewBlocked) || Boolean(c.access && (c.status==='withdrawn' || (c.status==='quarantined' && review?.hash!==c.contentHash)))}
                className="secondary"
                onClick={() =>
                  run(async () => {
                    const next = await api<Catalog>(
                      '/evidence/collections/' +
                        encodeURIComponent(c.id) +
                        '/' +
                        encodeURIComponent(c.version) +
                        '/status',
                      'POST',
                      {
                        status: c.status === 'active' ? 'withdrawn' : 'active',
                        reason, reviewedHash:c.contentHash,
                      },
                    )
                    setCatalog(next)
                    setReason('')
                    setReview(undefined)
                  })
                }
              >
                {c.status === 'active'
                  ? 'Withdraw collection version'
                  : 'Activate collection version'}
              </button>}
            </div>
          ))}
        </>
      )}
      {!lead && <form
        onSubmit={(ev) => {
          ev.preventDefault()
          run(async () => {
            let parsed
            try {
              parsed = JSON.parse(pack)
            } catch {
              throw new Error('The pack must be valid JSON.')
            }
            if(!parsed?.access) throw new Error('Include the access terms in the manifest before staging a collection.')
            await api('/evidence/packs', 'POST', {
              pack: parsed,
              rightsConfirmed: rights,
            })
            setPack('')
            setRights(false)
            await load()
          })
        }}
      >
        <label>
          Licensed collection pack (JSON)
          <span className="status">Include access terms, audience and expiry. Staging holds the new version for separate review.</span>
          <textarea
 autoComplete="off"
            required
            rows={4}
            value={pack}
            onChange={(ev) => setPack(ev.target.value)}
          />
        </label>
        <label className="check">
          <input
            type="checkbox"
            required
            checked={rights}
            onChange={(ev) => setRights(ev.target.checked)}
          />
          I have verified the rights for local use of each included passage.
        </label>
        <button disabled={busy} className="secondary">
          Stage collection for review
        </button>
      </form>}
    </details>
  )
}

function SavedExcerpt({ p }: { p: Passage }) {
  const [selected, setSelected] = useState<Passage>()
  const open = selected === p
  return (
    <div>
      <button type="button" className="text-button" aria-expanded={open}
        onClick={() => setSelected(open ? undefined : p)}>
        {open ? 'Hide saved excerpt' : 'View saved excerpt'}
      </button>
      {open && (
        <>
          <p>This earlier record has no stored collection fingerprint. Showing the original saved text. Search again to consult the current edition.</p>
          <PassageView p={p} />
        </>
      )}
    </div>
  )
}

export function AttachedLiterature({
  result,
  facts,
  earlier = false,
}: {
  earlier?: boolean
  result: SearchResult
  facts: Fact[]
}) {
  const [preview, setPreview] = useState<{ result: SearchResult; passage?: Passage; failed?: boolean }>()
  const request = useRef(0)
  const selected = preview?.result === result ? preview.passage : undefined
  const failed = preview?.result === result && preview.failed
  const historical = earlier || result.passages.some(p=>p.status!=='active') || Boolean(result.conflicts?.length)
  return (
    <div className="attached-evidence">
      <h4>Medical literature</h4>
      {historical && <Callout title="Historical citation only">
        This source may belong to an earlier history, fall outside the age range, be unavailable or have a declared disagreement. Check the original record and search again.
      </Callout>}
      {!historical && result.relation && (
        <p className="metadata">
          {(
            {
              supported_context: 'Support for specific context',
              related_reading: 'Related reading',
              unavailable: 'No supporting passage',
            } as Record<string, string>
          )[result.relation] || result.relation}
        </p>
      )}
      {result.claimLinks?.map((c, i) => (
        <div className="claim-link" key={i}>
          <blockquote>{c.quote}</blockquote>
          <small>Passage {c.passageId}</small>
          <ul>
            {c.factIds.map((id) => {
              const f = facts.find((x) => x.id === id)
              return (
                <li key={id}>{f ? f.concept + ' · “' + f.quote + '”' : id}</li>
              )
            })}
          </ul>
        </div>
      ))}
      {!historical && <p>{result.reason}</p>}
      {!historical && <RetrievalTrace result={result} />}
      {result.conflicts?.map(c=><p key={c}>Declared disagreement · {c}</p>)}
      {!result.passages.length && (
        <p>Insufficient support in this local collection.</p>
      )}
      {result.passages.map((p) => (
        <div key={p.collection+"/"+p.version+"/"+p.id} className="citation-link">
          <strong>{p.title}</strong> · {p.publisher} · {p.published} ·{' '}
          {p.status || 'Availability unknown'}{' '}
          {!p.manifestHash && !p.license && (p.status === 'active' || p.status === 'retired') ? (
            <SavedExcerpt p={p} />
          ) : (
          <button
            className="text-button"
            onClick={async () => {
              const ticket = ++request.current
              setPreview(undefined)
              try {
                const passage = await api<Passage>(referencePath(p))
                if (ticket !== request.current) return
                if (!matchesSavedPassage(p, passage)) throw Error(unavailable)
                setPreview({result, passage})
              } catch {
                if (ticket === request.current) setPreview({result, failed:true})
              }
            }}
          >
            Open cited passage
          </button>
          )}
        </div>
      ))}
      {failed && <p role="alert">The citation is unavailable or has changed. Check the active collection.</p>}
      {selected && <PassageView p={selected} />}
    </div>
  )
}
