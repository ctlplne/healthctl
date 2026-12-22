import { date } from './types'

type SourceLine = { text: string; origin: string; ref: string }

export type ClinicalDraft = {
  id: string
  previous?: string
  kind: string
  template: string
  author: string
  created: string
  note: string
  revision: number
  history: number
  measurementRevision: number
  labRevision: number
  simulation: boolean
  approved: boolean
  outdated: boolean
  lines: SourceLine[]
}

// Compare exact lines within the same source reference. Some references
// repeat (including a clinician's own paragraphs). Match by occurrence in
// that reference only. Never equate similar wording from different sources.
function indexed(lines: SourceLine[]) {
  const counts = new Map<string, number>()
  const result = new Map<string, SourceLine>()
  for (const line of lines) {
    const source = JSON.stringify([line.origin, line.ref])
    const index = counts.get(source) ?? 0
    counts.set(source, index + 1)
    result.set(source + index, line)
  }
  return result
}

export function compareLines(earlier: SourceLine[], current: SourceLine[]) {
  const before = indexed(earlier)
  const after = indexed(current)
  return Array.from(new Set([...before.keys(), ...after.keys()]), key => {
    const left = before.get(key)
    const right = after.get(key)
    const status = !left ? 'Added' : !right ? 'Removed'
      : left.text === right.text ? 'Unchanged' : 'Changed'
    return { key, left, right, status }
  })
}

export function DocumentComparison({ previous, current }: {
  previous?: ClinicalDraft
  current: ClinicalDraft
}) {
  if (!previous || !current.previous || previous.id !== current.previous || current.kind !== previous.kind) {
    return <p role="alert">The preceding version could not be matched. Reopen this visit to check the document.</p>
  }
  const lines = compareLines(previous.lines, current.lines)
  const changed = lines.filter(row => row.status !== 'Unchanged')
  return (
    <details className="document-comparison">
      <summary>Compare clinician wording and sources</summary>
      <p>Earlier version · {date(previous.created, true)} · {previous.author} · {previous.template}</p>
      <p>This version · {date(current.created, true)} · {current.author} · {current.template}</p>
      <p>{changed.length === 0
        ? 'Wording and source references match the preceding version.'
        : `${changed.length} changed, added or removed ${changed.length === 1 ? 'line' : 'lines'}. ${lines.length - changed.length} unchanged.`}</p>
      <small>Lines sharing a source are compared in order. Check each version in full.</small>
      {changed.map(({ key, left, right, status }) => (
        <div className="history-row" key={key}>
          <strong>{status} · {right?.origin ?? left?.origin} · {right?.ref ?? left?.ref}</strong>
          {left && <p>Earlier wording · {left.text}</p>}
          {right && <p>Current wording · {right.text}</p>}
        </div>
      ))}
    </details>
  )
}
