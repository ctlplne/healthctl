import { activeTitle, warningKind } from './warnings'
import { questionLabel } from './visitPrep'
import { ImmediateWarning } from './shared'
import { date } from './types'
import { factDetail } from './report'
import { useEffect, useRef, useState } from 'react'
import { api } from './api'
import { VoiceInput } from './voice'
import { ScreenAlert, type ScreenResult } from './screen'
import type { Encounter, EncounterRow } from './types'


export type DiaryEntry = {
  id: string
  text: string
  onset: string
  end?: string
  approximate: boolean
  recordedAt: string
  warning?: ScreenResult
}
export type ReturnSelection = {
  clarifications: { index: number; words: string }[]
  reviewIds: string[]
  source: string
  revision: number
  facts: { id: string; status: string; note: string }[]
  entries: string[]
  diaryIds: string[]
  consent: boolean
}
export const emptySelection = (): ReturnSelection => ({
  source: '',
  revision: 0,
  facts: [],
  clarifications: [],
  reviewIds: [],
  entries: [],
  diaryIds: [],
  consent: false,
})
function localTime(d: Date) {
  return new Date(d.valueOf() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16)
}
const localNow = () => localTime(new Date())

type DiarySearch = { words: string; from: string; through: string }
const allEpisodes: DiarySearch = { words: '', from: '', through: '' }

export function matchingEpisodes(items: DiaryEntry[], search: DiarySearch) {
  const needle = search.words.normalize().toLowerCase().trim()
  return items.filter(item => {
    if (needle && !item.text.normalize().toLowerCase().includes(needle)) return false
    if (!search.from && !search.through) return true
    // Compare calendar days in the same zone used to display the start time.
    const day = localTime(new Date(item.onset)).slice(0, 10)
    return day >= search.from && (!search.through || day <= search.through)
  })
}

export function Diary({ emergency, onClose, onVisit }: { emergency: string; onClose: () => void; onVisit?: (id: string) => void }) {
  const [items, setItems] = useState<DiaryEntry[]>([]),
    [text, setText] = useState(''),
    [start, setStart] = useState(localNow),
    [end, setEnd] = useState(''),
    [approx, setApprox] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [key, setKey] = useState(() => crypto.randomUUID()),
    [confirm, setConfirm] = useState(''),
    [search, setSearch] = useState(allEpisodes),
    [loading, setLoading] = useState(true),
    [loadFailed, setLoadFailed] = useState(false),
    [latest, setLatest] = useState(''),
    [urgentNow, setUrgentNow] = useState(false)
  const invalidRange = !!search.through && search.through < search.from
  const matches = matchingEpisodes(items, search)
  const filter = (fields: Partial<DiarySearch>) => {
    setConfirm('')
    setSearch({ ...search, ...fields })
  }
  const removed = useRef(new Set<string>())
  const warning = items.find(item => item.id === latest)?.warning
  useEffect(() => {
    let active = true
    api<DiaryEntry[]>('/diary')
      .then(rows => {
        if (!active) return
        // A save or deletion may have completed during this older request.
        const stillVisible = rows.filter(row => !removed.current.has(row.id))
        setItems(current => {
          const known = new Set(current.map(row => row.id))
          return [...current, ...stillVisible.filter(row => !known.has(row.id))]
        })
      })
      .catch(() => { if (active) setLoadFailed(true) })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [])
  return (
    <section className="panel form-panel">
      <h2>It happened again</h2>
      <p>
        Save an episode on this installation. You can choose which entries to
        bring to a visit. If you believe this is an emergency, seek local
        emergency care now.
      </p>
      <form
        onSubmit={async (ev) => {
          ev.preventDefault()
          if (busy) return
          setBusy(true)
          setError('')
          try {
            const item = await api<DiaryEntry>('/diary', 'POST', {
              id: key,
              text,
              onset: new Date(start).toISOString(),
              end: end ? new Date(end).toISOString() : '',
              approximate: approx,
              urgentNow,
            })
            setItems((old) => [item, ...old.filter((x) => x.id !== item.id)])
            setLatest(item.id)
            filter(allEpisodes)
            setText('')
            setStart(localNow())
            setEnd('')
            setApprox(false)
            setUrgentNow(false)
            setKey(crypto.randomUUID())
          } catch (e) {
            setError(e instanceof Error ? e.message : 'Could not save episode.')
          } finally {
            setBusy(false)
          }
        }}
      >
        <fieldset disabled={busy} className="diary-inputs" aria-label="Record an episode">
          <label>
            What happened?
            <textarea
              autoComplete="off"
              required
              maxLength={3000}
              value={text}
              onChange={(ev) => setText(ev.target.value)}
            />
          </label>
          <VoiceInput onUse={setText} limit={3000} />
          <label>
            When did it start?
            <input
              required
              type="datetime-local"
              value={start}
              onChange={(ev) => setStart(ev.target.value)}
            />
          </label>
          <label>
            When did it end, if known?
            <input
              type="datetime-local"
              min={start}
              value={end}
              onChange={(ev) => setEnd(ev.target.value)}
            />
          </label>
          <label>
            <input
              type="checkbox"
              checked={approx}
              onChange={(ev) => setApprox(ev.target.checked)}
            />{' '}
            These times are approximate
          </label>
          <label>
            <input
              type="checkbox"
              checked={urgentNow}
              onChange={(ev) => setUrgentNow(ev.target.checked)}
            />{' '}
            This is happening now and I think I may be having a medical emergency
          </label>
          {urgentNow && <ImmediateWarning emergency={emergency} />}
          <div className="actions">
            <button className="primary" disabled={busy}>
              Save episode locally
            </button>
            <button className="secondary" type="button" onClick={onClose}>
              Back to journal
            </button>
          </div>
        </fieldset>
        {busy && <p role="status">Saving your episode…</p>}
      </form>
      {error && <p role="alert">{error}</p>}
      {warning && <ScreenAlert warning={warning} />}
      <h3>Saved episodes</h3>
      {loading && <p role="status">Loading earlier episodes…</p>}
      {loadFailed && <p role="alert">Could not load earlier episodes. Return to the journal and reopen the diary to try again.</p>}
      {items.length > 0 && (
        <fieldset className="diary-search">
          <legend>Find an episode</legend>
          <label>
            Search episode text
            <input type="search" autoComplete="off" spellCheck={false} value={search.words}
              onChange={ev => filter({ words: ev.target.value })} />
          </label>
          <label>
            Started on or after
            <input type="date" value={search.from} onChange={ev => filter({ from: ev.target.value })} />
          </label>
          <label>
            Started on or before
            <input type="date" value={search.through} onChange={ev => filter({ through: ev.target.value })} />
          </label>
          <small>Uses the start date in this device’s time zone. Searches only episodes loaded here.</small>
          {invalidRange
            ? <p role="alert">The last date must be on or after the first date.</p>
            : <p role="status">{matches.length > 0
                ? `Showing ${matches.length} of ${items.length} saved episodes.`
                : 'No episodes match these filters.'}</p>}
          <button type="button" className="secondary" onClick={() => filter(allEpisodes)}>Clear diary filters</button>
        </fieldset>
      )}
      {!loading && !loadFailed && !items.length && <p>No episodes saved yet.</p>}
      {matches.map((x) => (
        <article className="history-row" key={x.id}>
          {x.warning && <p className={'diary-warning ' + x.warning.level}>{({ language: activeTitle.language, check: 'Check promptly', urgent: 'Urgent warning' })[warningKind(x.warning)]} · {x.warning.message}</p>}
          <p>{x.text}</p>
          <small>
            Started {date(x.onset, true)}
            {x.end && <> · Ended {date(x.end, true)}</>}
            {x.approximate ? ' (approximate)' : ''} · Recorded{' '}
            {date(x.recordedAt, true)}
          </small>
          {onVisit && <button className="secondary" onClick={() => onVisit(x.id)}>Start a visit with this episode</button>}
          <button
            className="text-button"
            onClick={async () => {
              if (confirm !== x.id) {
                setConfirm(x.id)
                return
              }
              try {
                await api('/diary/' + x.id, 'DELETE')
                removed.current.add(x.id)
                setItems((old) => old.filter((y) => y.id !== x.id))
                setConfirm('')
              } catch {
                setError('Could not delete the episode.')
              }
            }}
          >
            {confirm === x.id
              ? 'Confirm deletion from diary'
              : 'Delete diary entry'}
          </button>
        </article>
      ))}
    </section>
  )
}

export function ReturnPicker({
  rows,
  value,
  change,
}: {
  rows: EncounterRow[]
  value: ReturnSelection
  change: (
    v: ReturnSelection | ((old: ReturnSelection) => ReturnSelection),
  ) => void
}) {
  const [prior, setPrior] = useState<Encounter>(),
    [diary, setDiary] = useState<DiaryEntry[]>([]),
    [diaryState, setDiaryState] = useState<'loading' | 'ready' | 'failed'>('loading'),
    [attempt, setAttempt] = useState(0),
    [error, setError] = useState('')
  useEffect(() => {
    let active = true
    api<DiaryEntry[]>('/diary')
      .then((v) => {
        if (!active) return
        setDiary(v)
        setDiaryState('ready')
      })
      .catch(() => {
        if (active) setDiaryState('failed')
      })
    return () => {
      active = false
    }
  }, [attempt])
  useEffect(() => {
    let active = true
    setPrior(undefined)
    if (value.source)
      api<Encounter>('/encounters/' + encodeURIComponent(value.source))
        .then((v) => {
          if (active) {
            if (v.id !== value.source) throw new Error('Visit mismatch')
            setPrior(v)
            change((old) => old.source === v.id ? { ...old, revision: v.revision, consent: false } : old)
          }
        })
        .catch(() => {
          if (active) setError('Could not load that visit.')
        })
    return () => {
      active = false
    }
  }, [value.source])
  // Consent belongs to the exact entries and wording the person reviewed.
  const select = (next: ReturnSelection) => change({ ...next, consent: false })
  const toggle = (key: 'entries' | 'diaryIds' | 'reviewIds', id: string) =>
    select({
      ...value,
      [key]: value[key].includes(id)
        ? value[key].filter((i) => i !== id)
        : [...value[key], id],
    })
  const unseen = value.diaryIds.filter(id => !diary.some(d => d.id === id))
  const repeated = prior?.answers.some(a => value.entries.includes(a.id) &&
    a.detail?.diaryId && value.diaryIds.includes(a.detail.diaryId))
  return (
    <fieldset>
      <legend>History to bring to this visit</legend>
      <label>
        Earlier visit
        <select
          value={value.source}
          onChange={(ev) =>
            select({
              ...emptySelection(),
              source: ev.target.value,
              diaryIds: value.diaryIds,
            })
          }
        >
          <option value="">
            Choose an earlier visit, or use diary entries only
          </option>
          {rows
            .filter((x) => !x.demo)
            .map((r) => (
              <option key={r.id} value={r.id}>
                {r.concern} · {date(r.createdAt)}
              </option>
            ))}
        </select>
      </label>
      {prior && prior.id === value.source &&
        (prior.confirmedRevision !== prior.historyRevision ? (
          <p role="alert">
            Confirm this visit’s current history before using it for a return
            visit.
          </p>
        ) : (
          <>
            <p>Recorded at the earlier visit · {prior.concern}</p>
            {prior.warnings
              .filter((w) => w.active)
              .map((w) => (
                <p key={w.id} role="alert">
                  Warning recorded in the earlier visit · {w.message} Answer the
                  current emergency question for how you feel now.
                </p>
              ))}
            {prior.reportReviews?.some((r) => r.active && !r.withdrawn) && (
              <p>
                Select passages to share with the destination shown. A local
                snapshot of each selected original stays available in this
                visit.
              </p>
            )}
            {prior.reportReviews
              ?.filter(
                (r) =>
                  r.active &&
                  !r.withdrawn &&
                  r.row.subject === 'self' &&
                  prior.documents?.some(
                    (d) => d.id === r.documentId && d.belongsTo === 'self',
                  ),
              )
              .map((r) => (
                <label key={r.id}>
                  <input
                    type="checkbox"
                    checked={value.reviewIds.includes(r.id)}
                    onChange={() => toggle('reviewIds', r.id)}
                  />
                  {prior.documents?.find((d) => d.id === r.documentId)?.title} ·{' '}
                  {r.row.locator} · {r.row.excerpt} · {r.row.name} {r.row.value}{' '}
                  {r.row.units} {r.row.referenceRange} {r.row.flag}{' '}
                  {r.row.collectionDate} {r.row.issueDate} {r.row.note}
                </label>
              ))}
            {prior.feedback?.map((f, index) => {
              if (f.revision !== prior.historyRevision) return null
              const entry = value.clarifications.find((x) => x.index === index)
              return (
                <div key={index}>
                  <label>
                    <input
                      type="checkbox"
                      checked={!!entry}
                      onChange={() =>
                        select({
                          ...value,
                          clarifications: entry
                            ? value.clarifications.filter(
                                (x) => x.index !== index,
                              )
                            : [...value.clarifications, { index, words: '' }],
                        })
                      }
                    />
                    Clarify earlier feedback from {f.speaker} · {f.text}
                  </label>
                  {entry && (
                    <label>
                      How would you describe it in your own words?
                      <input
                        required
                        value={entry.words}
                        maxLength={800}
                        onChange={(ev) =>
                          select({
                            ...value,
                            clarifications: value.clarifications.map((x) =>
                              x.index === index
                                ? { index, words: ev.target.value }
                                : x,
                            ),
                          })
                        }
                      />
                    </label>
                  )}
                </div>
              )
            })}
            {prior.facts
              .filter(
                (f) =>
                  f.active &&
                  f.confirmed &&
                  !f.sourceOutdated &&
                  f.sourceType !== 'report_entry' &&
                  f.sourceType !== 'witness_observation' &&
                  !prior.answers.find((a) => a.id === f.answerId)?.reviewIds
                    ?.length,
              )
              .map((f) => {
                const chosen = value.facts.find((i) => i.id === f.id)
                return (
                  <div className="history-row" key={f.id}>
                    <label>
                      {f.concept} · “{f.quote}”
                      <small>{factDetail(f)}</small>
                      <select
                        value={chosen?.status || ''}
                        onChange={(ev) => {
                          const status = ev.target.value
                          select({
                            ...value,
                            facts: [
                              ...value.facts.filter((i) => i.id !== f.id),
                              ...(status
                                ? [
                                    {
                                      id: f.id,
                                      status,
                                      note: status === 'changed' ? chosen?.note || '' : '',
                                    },
                                  ]
                                : []),
                            ],
                          })
                        }}
                      >
                        <option value="">Leave in earlier visit</option>
                        {f.origin?.reconciliationStatus !== 'no_longer_applies' && (
                          <option value="still_applies">Still applies</option>
                        )}
                        <option value="no_longer_applies">No longer applies</option>
                        <option value="changed">Changed</option>
                        <option value="uncertain">Uncertain</option>
                      </select>
                    </label>
                    {chosen?.status === 'changed' && (
                      <label>
                        What changed?
                        <input
                          required
                          maxLength={500}
                          value={chosen.note}
                          onChange={(ev) =>
                            select({
                              ...value,
                              facts: value.facts.map((x) =>
                                x.id === f.id
                                  ? { ...x, note: ev.target.value }
                                  : x,
                              ),
                            })
                          }
                        />
                      </label>
                    )}
                  </div>
                )
              })}
            {prior.answers
              .filter(
                (a) =>
                  a.active &&
                  !a.sourceOutdated &&
                  !a.reviewIds?.length &&
                  ['episode_log', 'witness'].includes(a.kind),
              )
              .map((a) => (
                <label key={a.id}>
                  <input
                    type="checkbox"
                    checked={value.entries.includes(a.id)}
                    onChange={() => toggle('entries', a.id)}
                  />
                  {questionLabel(a)} · {a.text}
                  {prior.warnings.filter(w => w.fromDiary && w.answerId === a.id).map(w =>
                    <small key={w.id}> Earlier diary notice · {date(w.createdAt, true)} · {w.message}</small>)}
                </label>
              ))}
          </>
        ))}
      {diaryState === 'loading' && <p role="status">Loading diary entries…</p>}
      {diaryState === 'failed' && (
        <div role="alert">
          Could not load the diary.{' '}
          <button type="button" className="secondary" onClick={() => {
            setDiaryState('loading')
            setAttempt(n => n + 1)
          }}>Try loading the diary again</button>
        </div>
      )}
      {unseen.length > 0 && diaryState !== 'loading' && (
        <div role="alert">
          A selected episode is unavailable for review.{' '}
          <button type="button" className="secondary"
            onClick={() => select({ ...value, diaryIds: value.diaryIds.filter(id => !unseen.includes(id)) })}>
            Remove unavailable selections
          </button>
        </div>
      )}
      {diary.map((d) => (
        <label key={d.id}>
          <input
            type="checkbox"
            checked={value.diaryIds.includes(d.id)}
            onChange={() => toggle('diaryIds', d.id)}
          />
          {date(d.onset, true)} · {d.text}
          {d.warning && <small> Earlier diary notice · {date(d.recordedAt, true)} · {d.warning.message}</small>}
        </label>
      ))}
      {repeated && <p role="alert">The same episode was selected in the diary and the earlier visit. Choose one copy.</p>}
      {(value.source || value.diaryIds.length > 0) && (
        <label>
          <input
            type="checkbox"
            required
            disabled={unseen.length > 0 || repeated || (!!value.source && (!prior || prior.id !== value.source || prior.confirmedRevision !== prior.historyRevision))}
            checked={value.consent}
            onChange={(ev) => change({ ...value, consent: ev.target.checked })}
          />{' '}
          Include my selections for the model destination shown above. This permission is required to bring these entries into the visit. Earlier diary notices stay in the visit and exports. Answer the emergency question for how you feel now.
        </label>
      )}
      {error && <p role="alert">{error}</p>}
    </fieldset>
  )
}
