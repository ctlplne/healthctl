import type { Answer, Fact } from './types'
import type { SearchResult } from './evidence'

export type FeatureComparison = {
  passageId: string
  quote: string
  reported?: string[]
  denied?: string[]
  uncertain?: string[]
  disputed?: boolean
}

type Props = {
  evidence: SearchResult & { comparison?: FeatureComparison[] }
  facts: Fact[]
  answers: Answer[]
}

const groups = [
  ['reported', 'reported_present', 'Reported present'],
  ['denied', 'explicitly_denied', 'Explicitly denied'],
  ['uncertain', 'uncertain', 'Uncertain'],
] as const

function statement(id: string, status: string, facts: Fact[], answers: Answer[]) {
  const sources = facts.filter(f => f.id === id)
  const f = sources[0]
  if (sources.length !== 1 || !f.active || f.sourceOutdated || !f.confirmed ||
      f.subject !== 'self' || f.sourceType !== 'patient_answer' || f.status !== status || !f.quote) return
  const records = answers.filter(a => a.id === f.answerId)
  const a = records[0]
  if (records.length !== 1 || !a.active || a.sourceOutdated || a.by || !a.text.includes(f.quote)) return
  return { fact: f, answer: a }
}

// A comparison is part of the checked visit response only. Never fill in
// missing wording from the passage or infer a denial from a missing answer.
export function ResearchComparison({ evidence, facts, answers }: Props) {
  if (evidence.outcome !== 'passages' || evidence.conflicts?.length || !evidence.comparison?.length) return null
  return <section className="research-comparison" aria-label="Compare with this history">
    <h3>Compare with this history</h3>
    <p>Each row pairs a source excerpt with current, confirmed answers. A missing match leaves the question open.</p>
    {evidence.comparison.map((row, index) => {
      const source = evidence.passages.find(p =>
        p.collection+'/'+p.version+'/'+p.id === row.passageId && p.status === 'active' && p.text.includes(row.quote))
      if (!source || !row.quote) return <p role="alert" key={index}>Source changed. Search again.</p>
      const entries = groups.flatMap(([field, status, label]) =>
        (row[field] ?? []).map(id => ({ id, label, data: statement(id, status, facts, answers) })))
      return <div key={row.passageId + '/' + index} className="research-pair">
        <div>
          <strong>Source excerpt</strong>
          <p>“{row.quote}”</p>
          <small>{source.title} · {source.section}<br/>{row.passageId}</small>
        </div>
        <div>
          {entries.length === 0 && <p>No matching current statement in this history.</p>}
          {entries.map(({ id, label, data }) => data ?
            <div className="research-statement" key={id}>
              <strong>{label}</strong>
              <p>{data.fact.concept} · “{data.fact.quote}”</p>
              <details>
                <summary>Read answer {data.answer.id}</summary>
                {data.answer.question && <p>{data.answer.question}</p>}
                <p>{data.answer.text}</p>
                <small>Finding {id} · {data.fact.timeContext || 'Timing unspecified'}</small>
              </details>
            </div>
            : <p role="alert" key={id}>The original answer could not be verified. Reopen the visit.</p>)}
          {row.disputed && <p className="clinic-warning">Conflicting accounts. Check the original answers before drawing a conclusion.</p>}
          {!row.disputed && !!(row.denied?.length || row.uncertain?.length) &&
            <p className="metadata">These statements cannot establish that this feature is present.</p>}
        </div>
      </div>
    })}
  </section>
}
