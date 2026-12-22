import { detailLine, questionLabel } from './visitPrep'
import { regionalMeasurement, RegionContext } from './region'
import { useContext, useEffect, useState } from 'react'
import { ClipboardList, Download, KeyRound } from 'lucide-react'
import { api, download } from './api'
import { Callout } from './shared'
import type { Assessment, Encounter, Fact, Fields } from './types'
import { completenessLine } from './redflags'
import { date, human } from './types'
import { factSource } from './records'
import { factDetail, UrgencyReminder } from './report'
import { noticeTitle } from './warnings'
import type { Outcome } from './records'
import type { Run } from './forms'
export type Brief = {
  guidance?: {
    version: string
    status: string
    links: Array<{ id: string; title: string; publisher: string; url: string; verified: string }>
  }
  agenda?: string
  changes?: Encounter['answers']
  feedback?: Encounter['feedback']
  format: string
  id: string
  historyRevision: number
  assessmentVersion: number
  confirmed: boolean
  concern: string
  age: number
  updatedAt: string
  notice: string
  reviewStatus: string
  warnings: Encounter['warnings']
  facts: Fact[]
  reportFindings: {
    documentId: string
    rowId: string
    locator: string
    name: string
    value: string
    units: string
    referenceRange: string
    flag: string
    collectionDate: string
    issueDate: string
    quote: string
    note: string
    subject: string
    uncertain: boolean
  }[]
  outstanding: string[]
  contradictions: Encounter['contradictions']
  assessment?: Assessment
  answeredBy?: string
  outcomes: Outcome[]
  priorities: string[]
  scopeReason: string
}
// medicineFindings lists the findings the app recorded as medicines or
// allergies, from the question they answered or their concept. Free text in
// a quote never decides it.
export const medicineFindings = (facts: Fact[]) =>
  facts.filter(
    (f) =>
      f.category === 'medication' ||
      f.category === 'allergy' ||
      f.origin?.category === 'medication' ||
      f.origin?.category === 'allergy',
  )

// notYetAsked lists the app's own safety questions and completeness gaps.
export function notYetAsked(e: Encounter) {
  return [
    ...(e.redFlagsDue || []).map((r) => 'Safety question not answered · ' + r.question),
    ...(e.gaps || []).map((g) => g.note),
  ]
}

// CompactList never drops items silently: a shortened list says how many more
// there are and where to find them.
export function CompactList({ values, limit, more = 'in the provenance appendix' }: { values: string[]; limit?: number; more?: string }) {
  const shown = limit && values.length > limit ? values.slice(0, limit) : values
  return values.length ? (
    <>
      <ul>
        {shown.map((v, i) => (
          <li key={i}>{v}</li>
        ))}
      </ul>
      {shown.length < values.length && (
        <small className="list-more">
          {values.length - shown.length} more {more}.
        </small>
      )}
    </>
  ) : (
    <p className="muted">None recorded.</p>
  )
}
export function BriefBody({
  b,
  e,
  name,
}: {
  b: Brief
  e: Encounter
  name: string
}) {
  const region = useContext(RegionContext)
  const facts = (b.facts || []).filter((f) => !f.sourceOutdated),
    reported = facts.filter(
      (f) =>
        f.sourceType !== 'report_entry' &&
        f.sourceType !== 'witness_observation',
    )
  const noticeHeading = b.notice.match(/^[^.]+\.(?:\s|$)/)?.[0] || b.notice
  const discuss = (b.priorities || []).filter(Boolean)
  const timeline = reported
    .filter((f) => f.timeContext || f.origin?.date)
    .map((f) =>
      [f.origin?.date || f.timeContext, f.concept, f.origin?.note || f.quote]
        .filter(Boolean)
        .join(' · '),
    )
  const lists = [
    [
      'Reported positives',
      reported
        .filter((f) => f.status === 'reported_present' && !f.origin)
        .map(
          (f) =>
            (f.subject === 'self' ? '' : human(f.subject) + ' · ') +
            f.concept +
            ' · “' +
            f.quote +
            '”',
        ),
    ],
    [
      'Explicit negatives',
      reported
        .filter((f) => f.status === 'explicitly_denied')
        .map(
          (f) =>
            (f.subject === 'self' ? '' : human(f.subject) + ' · ') +
            f.concept +
            ' · “' +
            f.quote +
            '”',
        ),
    ],
    [
      'Medication and allergy mentions',
      medicineFindings(reported)
        .map((f) =>
          f.origin
            ? [
                f.concept,
                f.origin.date,
                human(f.origin.reconciliationStatus || 'reviewed'),
                f.origin.note,
              ].join(' · ')
            : [f.concept, f.quote, !f.sourceOutdated && f.medicine?.description].filter(Boolean).join(' · '),
        ),
    ],
    ['Dated history', timeline],
  ] as [string, string[]][]
  return (
    <article className="report-document brief">
      <div className="report-masthead">
        <span>
          <ClipboardList size={18} />
          {name}
        </span>
        <span>Clinician handoff · History revision {b.historyRevision}</span>
      </div>
      <h1>Pre-visit brief</h1>
      <p className="metadata">
        {date(b.updatedAt, true)} · Age {b.age} ·{' '}
        {b.confirmed ? 'Confirmed by the user' : 'Unconfirmed history'}
        {e.demo ? ' · Synthetic demo' : ''}
      </p>
      <aside className="brief-notice">
        <p>
          <strong>{noticeHeading}</strong>
          {b.notice.slice(noticeHeading.length)}
        </p>
      </aside>
      <UrgencyReminder warnings={b.warnings || []} />
      {b.warnings?.filter(w => !w.active).map(w => (
        <aside className="brief-notice diary-history" key={w.id}>
          <strong>{noticeTitle(w)} · {date(w.createdAt, true)}</strong>
          <p>{w.message}</p>
        </aside>
      ))}
      {region?.careDestination && (
        <p>
          <strong>Local care information</strong> · {region.careDestination}
        </p>
      )}
      <h2>Concern and priorities</h2>
      <p>{b.concern}</p>
      {b.answeredBy && <p className="status">The person’s {b.answeredBy} supplied these answers on their behalf.</p>}
      {b.agenda && (
        <p>
          <strong>Main question for the visit</strong> · {b.agenda}
        </p>
      )}
      {!!b.changes?.length && (
        <section>
          <h3>What changed and who observed it</h3>
          <CompactList
            values={b.changes.map((a) =>
              [questionLabel(a), a.text, detailLine(a)].filter(Boolean).join(' · '),
            )}
          />
        </section>
      )}
      {(!!b.changes?.length || !!b.agenda || e.focused) &&
        !!b.outstanding?.length && (
          <p>
            <strong>First unresolved question</strong> · {b.outstanding[0]}
          </p>
        )}
      {!!b.feedback?.length && (
        <section>
          <h3>Clinician feedback reviewed by the user</h3>
          <CompactList
            values={b.feedback.map(
              (f) =>
                f.speaker +
                ' · ' +
                f.category +
                ' · ' +
                f.text +
                ' · revision ' +
                f.revision,
            )}
          />
        </section>
      )}
      {discuss.length > 0 && <CompactList values={discuss} />}{' '}
      {b.scopeReason && <p>{b.scopeReason}</p>}
      <div className="brief-grid">
        {lists.map(([title, values]) => (
          <section key={title}>
            <h3>{title}</h3>
            <CompactList values={values} limit={4} />
          </section>
        ))}
      </div>
      {!!b.reportFindings?.length && (
        <>
          <h3>Reviewed report findings</h3>
          <CompactList
            limit={4}
            more="reviewed entries in the provenance appendix"
            values={b.reportFindings
              .map((r) =>
                [
                  r.subject === 'self'
                    ? 'Personal report'
                    : r.subject === 'family'
                      ? 'Family history'
                      : 'Other subject',
                  r.name,
                  r.value,
                  r.units,
                  r.referenceRange && 'Reference ' + r.referenceRange,
                  regionalMeasurement(r, region),
                  r.flag,
                  r.locator,
                  r.collectionDate,
                  r.note,
                  r.uncertain ? 'Uncertain transcription' : '',
                ]
                  .filter(Boolean)
                  .join(' · '),
              )}
          />

        </>
      )}
      <h3>Open questions and conflicts</h3>
      {!!b.contradictions?.length && (
        <>
          <h4>Conflicts to clarify</h4>
          <CompactList values={b.contradictions.map((c) => 'Conflict · ' + c.concept)} />
        </>
      )}
      <h4>Open questions</h4>
      <CompactList values={b.outstanding || []} limit={5} />
      {!!(e.redFlagsDue?.length || e.gaps?.length) && (
        <>
          <h4>Not yet asked · listed by the app</h4>
          <CompactList values={notYetAsked(e)} limit={6} />
        </>
      )}
      {!!e.completeness?.expected && (
        <p className="status">
          History completeness, counted by the app (not a quality measure): {completenessLine(e.completeness)}.
        </p>
      )}
      <h3>Topics the person may raise</h3>
      <p className="status">Software-generated from user-reported history. Not verified. Not a diagnosis.</p>
      {!b.scopeReason && !e.scopeReason && b.assessment?.items?.length ? (
        <p>
          {b.assessment.items.map((i) => i.name).sort((x, y) => x.localeCompare(y)).join(' · ')}{' '}
          <small>Listed alphabetically. Topics version {b.assessmentVersion}.</small>
        </p>
      ) : (
        <p>No current topics are available.</p>
      )}
      {!!b.outcomes?.length && (
        <>
          <h3>Subsequent follow-up</h3>
          <CompactList
            values={b.outcomes
              .slice(-2)
              .map((o) => o.date + ' · ' + human(o.source) + ' · ' + o.text)}
          />
        </>
      )}
      {b.guidance && (
        <details className="guidance-links">
          <summary>Guidance for this concern · India</summary>
          <p>These publisher links match broad checklists. A link does not establish a diagnosis or support a finding. Check the population and current version.</p>
          <p>Opening a link uses the internet. The publisher can see your address and the page you choose. No visit text is added to the address.</p>
          <ul>{b.guidance.links.map(link => <li key={link.id}>
            <a href={link.url} referrerPolicy="no-referrer" rel="noreferrer noopener" target="_blank">{link.publisher} · {link.title}</a>
            <span className="metadata"> · Checked {link.verified}</span>
          </li>)}</ul>
          <p className="metadata">{b.guidance.version} · {b.guidance.status === 'development' ? 'Mapping awaiting clinical review' : 'Mapping reviewed'}</p>
        </details>
      )}
    </article>
  )
}
export function Revisions({ e }: { e: Encounter }) {
  const versions = e.assessments
  const [left, setLeft] = useState(versions.at(-2)?.version || 0),
    [right, setRight] = useState(versions.at(-1)?.version || 0)
  const old = versions.find((a) => a.version === left),
    next = versions.find((a) => a.version === right)
  if (versions.length < 2) return null
  const names = (a?: Assessment) => a?.items?.map((i) => i.name) || []
  const before = names(old),
    after = names(next)
  const oldFacts =
      e.summaries?.find((s) => s.historyRevision === old?.historyRevision)
        ?.factIds || [],
    newFacts =
      e.summaries?.find((s) => s.historyRevision === next?.historyRevision)
        ?.factIds || []
  const changes = (from: string[], to: string[]) =>
    to.filter((v) => !from.includes(v))
  const factText = (id: string) => {
    const f = e.facts.find((x) => x.id === id)
    return f ? f.concept + ' · ' + factSource(f) + ' · “' + f.quote + '”' : id
  }
  return (
    <details className="archive">
      <summary>Compare topic versions</summary>
      <div className="paired">
        {[
          ['Earlier version', left, setLeft],
          ['Later version', right, setRight],
        ].map(([label, v, set]) => (
          <label key={String(label)}>
            {String(label)}
            <select
              value={Number(v)}
              onChange={(ev) =>
                (set as typeof setLeft)(Number(ev.target.value))
              }
            >
              {versions.map((a) => (
                <option value={a.version} key={a.version}>
                  Topics version {a.version} · History {a.historyRevision}
                </option>
              ))}
            </select>
          </label>
        ))}
      </div>
      {left >= right ? (
        <p>Select an earlier and a later version.</p>
      ) : (
        <>
          <h4>Added topics</h4>
          <CompactList values={changes(before, after)} />
          <h4>Removed topics</h4>
          <CompactList values={changes(after, before)} />
          <h4>Added or corrected facts</h4>
          <CompactList values={changes(oldFacts, newFacts).map(factText)} />
          <h4>Superseded or removed facts</h4>
          <CompactList values={changes(newFacts, oldFacts).map(factText)} />
        </>
      )}
    </details>
  )
}
export function AfterVisit({
  e,
  busy,
  act,
}: {
  e: Encounter
  busy: boolean
  act: (cmd: Fields) => Promise<boolean>
}) {
  const [source, setSource] = useState('patient_reported'),
    [when, setWhen] = useState(''),
    [text, setText] = useState(''),
    [document, setDocument] = useState('')
  return (
    <section className="panel">
      <h2>After the visit</h2>
      <p>
        Add a dated outcome or symptom change to this encounter. It stays
        separate from the earlier topics.
      </p>
      <form
        onSubmit={(ev) => {
          ev.preventDefault()
          void act({
            action: 'add_outcome',
            text,
            date: when,
            source,
            ...(source === 'documented' ? { documentId: document } : {}),
          }).then((ok) => {
            if (ok) {
              setText('')
              setWhen('')
              setDocument('')
            }
          })
        }}
      >
        <div className="paired">
          <label>
            Outcome date
            <input
              required
              type="date"
              value={when}
              onChange={(ev) => setWhen(ev.target.value)}
            />
          </label>
          <label>
            Outcome source
            <select
              value={source}
              onChange={(ev) => setSource(ev.target.value)}
            >
              <option value="patient_reported">My account of the visit</option>
              <option value="documented">A document on this encounter</option>
              <option value="symptom_change">Symptom change</option>
            </select>
          </label>
        </div>
        {source === 'documented' && (
          <label>
            Source document
            <select
              required
              value={document}
              onChange={(ev) => setDocument(ev.target.value)}
            >
              <option value="">Select a matching report</option>
              {(e.documents || [])
                .filter((d) => d.belongsTo === 'self')
                .map((d) => (
                  <option value={d.id} key={d.id}>
                    {d.title}
                  </option>
                ))}
            </select>
          </label>
        )}
        <label>
          What happened?
          <textarea
 autoComplete="off"
            required
            maxLength={2000}
            value={text}
            onChange={(ev) => setText(ev.target.value)}
          />
        </label>
        <button className="primary" disabled={busy}>
          Save follow-up
        </button>
      </form>
      {(e.outcomes || []).map((o) => (
        <article key={o.id} className="history-row">
          <h4>
            {o.date} · {human(o.source)}
          </h4>
          <p>{o.text}</p>
          <small>
            {o.documentId &&
              'Source: ' +
                (e.documents?.find((d) => d.id === o.documentId)?.title ||
                  o.documentId) +
                ' · '}
            {o.assessmentVersion
              ? 'Linked to topics version ' + o.assessmentVersion
              : 'No topics at the time'}
          </small>
        </article>
      ))}
    </section>
  )
}
type Grant = {
  active: boolean
  expiresAt?: string
  revision?: number
  token?: string
}
type Bundle = {
  resourceType: string
  type: string
  entry?: {
    resource: {
      resourceType: string
      issue?: { details?: { text: string }; diagnostics?: string }[]
    }
  }[]
}
export function Interop({
  e,
  busy,
  run,
}: {
  e: Encounter
  busy: boolean
  run: Run
}) {
  const base = '/encounters/' + e.id
  const version = '?revision=' + e.revision
  const [grant, setGrant] = useState<Grant | null>(null),
    [preview, setPreview] = useState<Bundle | null>(null),
    [json, setJson] = useState<unknown>(null),
    [error, setError] = useState('')
  useEffect(() => {
    setGrant(null)
    setPreview(null)
    setJson(null)
    void api<Grant>(base + '/access')
      .then(setGrant)
      .catch((err) => setError(err.message))
  }, [base, e.revision])
  const issue = async () => {
    const g = await api<Grant>(base + '/access' + version, 'POST', {})
    setGrant({ ...g, active: true })
  }
  const revoked = async () => {
    await api(base + '/access', 'DELETE', {})
    setGrant({ active: false })
  }
  return (
    <section className="panel">
      <h2>Private exports and access</h2>
      <p>
        Preview the data on this installation before downloading or granting
        access.
      </p>
      <div className="actions">
        <button
          className="secondary"
          disabled={busy}
          onClick={() => run(async () => setJson(await api(base + '/report' + version)))}
        >
          Preview complete JSON
        </button>
        <button
          className="secondary"
          disabled={busy}
          onClick={() =>
            run(async () => setPreview(await api<Bundle>(base + '/fhir' + version)))
          }
        >
          Preview FHIR document
        </button>
      </div>
      {json !== null && (
        <details open className="archive">
          <summary>Complete encounter JSON</summary>
          <pre>{JSON.stringify(json, null, 2)}</pre>
        </details>
      )}
      {preview && (
        <div className="preview-box">
          <h3>FHIR R4 document</h3>
          <p>
            {preview.entry?.length || 0} entries · {preview.type}
          </p>
          <h4>Mapping limitations</h4>
          <CompactList
            values={(preview.entry || [])
              .filter((x) => x.resource.resourceType === 'OperationOutcome')
              .flatMap((x) =>
                (x.resource.issue || []).map(
                  (i) =>
                    i.details?.text ||
                    i.diagnostics ||
                    'Unspecified limitation',
                ),
              )}
          />
          <details>
            <summary>Preview bundle</summary>
            <pre>{JSON.stringify(preview, null, 2)}</pre>
          </details>
          <a
            className="secondary"
            href={'/api' + base + '/fhir' + version}
            download="healthctl-r4.json"
            onClick={(ev) => {
              ev.preventDefault()
              run(() => download(base + '/fhir' + version, 'healthctl-r4.json'))
            }}
          >
            <Download size={16} />
            Download FHIR R4
          </a>
        </div>
      )}
      <details className="archive">
        <summary>
          <KeyRound size={15} /> Read-only brief access
        </summary>
        <p>
          An approved consumer can read this encounter’s confirmed brief at{' '}
          <code>/api/integration/brief</code> using the bearer token. The grant
          expires in 24 hours and can be revoked here.
        </p>
        {error && <p role="alert">{error}</p>}
        {grant?.active ? (
          <>
            <p>
              <strong>Access granted</strong> · Revision {grant.revision} ·
              Expires{' '}
              {grant.expiresAt
                ? date(grant.expiresAt, true)
                : 'within 24 hours'}
            </p>
            {grant.token && (
              <label>
                One-time token
                <input
                  readOnly
                  value={grant.token}
                  onFocus={(ev) => ev.target.select()}
                />
              </label>
            )}
            <button
              className="secondary"
              disabled={busy}
              onClick={() => run(revoked)}
            >
              Revoke brief access
            </button>
          </>
        ) : (
          <>
            <p>
              {e.confirmedRevision === e.historyRevision
                ? 'This history revision is confirmed.'
                : 'Confirm the current history revision before granting access.'}
            </p>
            <button
              className="secondary"
              disabled={
                busy ||
                e.confirmedRevision !== e.historyRevision ||
                grant === null
              }
              onClick={() => run(issue)}
            >
              Grant access to this brief
            </button>
          </>
        )}
      </details>
    </section>
  )
}
export function Appendix({ e, name }: { e: Encounter; name: string }) {
  return (
    <article className="report-document">
      <div className="report-masthead">
        <span>{name}</span>
        <span>History revision {e.historyRevision}</span>
      </div>
      <h1>Provenance appendix</h1>
      <p>{e.notice}</p>
      {e.warnings.map((w) => (
        <aside key={w.id} className="report-alert-summary">
          <strong>
            {noticeTitle(w)}{w.fromDiary && !w.active && ' · ' + date(w.createdAt, true)}
          </strong>
          <p>{w.message}</p>
        </aside>
      ))}
      <h2>Open questions and conflicts</h2>
      {e.attributionCheck && <p>{e.attributionCheck.message}</p>}
      <CompactList values={[...(e.contradictions || []).map((c) => 'Conflict · ' + c.concept), ...(e.outstanding || []), ...notYetAsked(e)]} />
      <h2>Answer sources</h2>
      {e.answers.map((a) => (
        <section key={a.id}>
          <h3>{questionLabel(a)}</h3>
          <p>
            {a.sourceOutdated
              ? 'Earlier answer linked to a superseded report entry'
              : a.active
                ? 'Current reported answer'
                : 'Superseded answer'}{' '}
            · {a.id} · {date(a.createdAt, true)}
          </p>
          {a.by && <p>Answered by the person’s {a.by}</p>}
          <blockquote>{a.text}</blockquote>
          {e.attributionCheck?.answerIds.includes(a.id) && <strong>Check who this answer describes</strong>}
        </section>
      ))}
      <h2>Finding sources</h2>
      {e.facts.map((f) => (
        <section key={f.id}>
          <h3>{f.concept}</h3>
          <p>
            {factDetail(f)} · {f.active ? 'Active' : 'Superseded'} · {f.id}
          </p>
          <blockquote>{f.quote}</blockquote>
          {f.origin && (
            <p>
              Earlier encounter {f.origin.encounterId}, finding{' '}
              {f.origin.factId}, revision {f.origin.historyRevision} ·
              Reconciled {f.origin.date} · {f.origin.note}
            </p>
          )}
        </section>
      ))}
      <h2>Reviewed document entries</h2>
      {(e.reportReviews || []).map((review) => {
        const doc = e.documents?.find((d) => d.id === review.documentId)
        return (
          <section key={review.id}>
            <h3>
              {doc?.title} · {review.row.locator}
            </h3>
            <p>
              {review.active
                ? 'Current review'
                : review.withdrawn
                  ? 'Withdrawn'
                  : 'Superseded'}{' '}
              · {review.id}
            </p>
            <h4>Original passage</h4>
            <blockquote>{review.row.original}</blockquote>
            <h4>Reviewed wording</h4>
            <p>{review.row.excerpt || review.row.original}</p>
            <p>
              {[
                review.row.subject === 'family'
                  ? 'Family history'
                  : review.row.subject === 'self'
                    ? 'Personal history'
                    : 'Another person',
                review.row.uncertain && 'Uncertain transcription',
                review.row.name,
                review.row.value,
                review.row.units,
                review.row.referenceRange,
                review.row.flag,
                review.row.collectionDate,
                review.row.issueDate,
                review.row.note,
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
          </section>
        )
      })}
      {notYetAsked(e).length > 0 && (
        <>
          <h2>Not yet asked · full list</h2>
          <ul>
            {notYetAsked(e).map((v, i) => (
              <li key={i}>{v}</li>
            ))}
          </ul>
        </>
      )}
      <h2>Topic sources and versions</h2>
      {e.assessments.map((a) => (
        <section key={a.version}>
          <h3>Topics version {a.version}{(e.scopeReason || a.historyRevision !== e.historyRevision) && ' · Outdated'}</h3>
          <p>
            History {a.historyRevision} · {a.provider.provider} ·{' '}
            {a.provider.returnedModel || a.provider.requestedModel} ·{' '}
            {date(a.createdAt, true)}
          </p>
          {a.items.map((item, i) => (
            <div key={i}>
              <strong>{item.name}</strong>
              <p>
                Supporting references:{' '}
                {(item.supporting || []).join(', ') || 'None'}. Conflicting
                references: {(item.conflicting || []).join(', ') || 'None'}.
              </p>
              {(a.literature || [])
                .filter((s) => s.itemIndex === i)
                .map((s, j) => (
                  <div key={j}>
                    <p>{s.reason}</p>
                    {s.passages.map((p) => (
                      <p key={p.id}>
                        {p.publisher} · {p.title}, {p.section} · {p.collection}/
                        {p.version}/{p.id} · {p.status || 'Status unavailable'}{' '}
                        · {p.text}
                      </p>
                    ))}
                  </div>
                ))}
            </div>
          ))}
        </section>
      ))}
    </article>
  )
}
