import { useState } from 'react'
import { date, human, type Answer, type Encounter, type Fact } from './types'
import { questionLabel } from './visitPrep'

type History = Pick<Encounter, 'answers' | 'facts'>
type Pair = { answer: Answer; findings: Fact[] }

// Only join current interview records. A matching phrase elsewhere, a report
// row, or a superseded interpretation cannot supply a link for this answer.
export function interviewLinks({ answers, facts }: History) {
  const pairs = new Map<string, Pair>()
  const seen = new Set<string>()
  for (const a of answers) {
    if (seen.has(a.id)) {
      pairs.delete(a.id)
      continue
    }
    seen.add(a.id)
    if (!a.active || a.sourceOutdated || !a.id ||
        !['concern', 'background', 'reply'].includes(a.kind) ||
        (a.disposition && a.disposition !== 'provided')) continue
    pairs.set(a.id, { answer: a, findings: [] })
  }
  for (const f of facts) {
    const pair = pairs.get(f.answerId)
    if (!pair || !f.active || f.sourceOutdated || f.origin || f.documentId ||
        !f.quote.trim() || !pair.answer.text.includes(f.quote)) continue
    const source = pair.answer.by ? 'witness_observation' : 'patient_answer'
    if (f.sourceType === source) pair.findings.push(f)
  }
  return pairs
}

export const linkLimit = 'A link shows which words a finding quotes. Other details can still be missing.'
export const noLink = 'No current finding links to this answer.'

export function AnswerLinks({ history, readOnly = false }: { history: History; readOnly?: boolean }) {
  const [open, setOpen] = useState(false)
  const [onlyMissing, setOnlyMissing] = useState(false)
  const pairs = [...interviewLinks(history).values()]
  if (!pairs.length) return null
  const missing = pairs.filter(p => !p.findings.length)
  const canFilter = missing.length > 0 && missing.length < pairs.length
  return <details className="panel answer-links" onToggle={ev => setOpen(ev.currentTarget.open)}>
    <summary>
      Compare answers with findings
      <span>{missing.length} of {pairs.length} without a linked finding</span>
    </summary>
    {open && <>
      <p>{linkLimit} Read the full answers before relying on the summary.</p>
      <small>Includes the concern, opening background and detailed interview replies. Short choices marked none, unsure, skipped or inapplicable are excluded from this count.</small>
      {canFilter && <label className="check">
        <input type="checkbox" checked={onlyMissing} onChange={ev => setOnlyMissing(ev.target.checked)} />
        Show only answers without a linked finding
      </label>}
      {(canFilter && onlyMissing ? missing : pairs).map(({ answer: a, findings }) =>
        <div className="research-pair" key={a.id}>
          <div>
            <strong>{questionLabel(a)}</strong>
            <p>{a.text}</p>
            <small>{a.by && <>Answered by the person’s {a.by} · </>}{date(a.createdAt, true)}</small>
            {!readOnly && <a href={'#answer-' + a.id}>Go to answer {a.id}</a>}
          </div>
          <div>
            {!findings.length && <strong>{noLink}</strong>}
            {findings.map(f => <div key={f.id} className="research-statement">
              <strong>{f.concept}</strong>
              <p>“{f.quote}”</p>
              <small>{human(f.status)} · {human(f.subject)}{f.timeContext && ' · ' + f.timeContext}</small>
              {!readOnly && <a href={'#finding-' + f.id}>Go to finding {f.id}</a>}
            </div>)}
          </div>
        </div>)}
    </>}
  </details>
}
