import { useState } from 'react'
import { api } from './api'
import type { Work } from './forms'

const names: Record<string, string> = {
  'bmi': 'BMI',
  'egfr-2021': 'eGFR · CKD-EPI 2021',
  'phq-9': 'PHQ-9',
  'gad-7': 'GAD-7',
  'audit-c': 'AUDIT-C',
  'cha2ds2-vasc': 'CHA₂DS₂-VASc',
  'centor': 'Centor',
}

type Example = {
  age: number
  basis: string
  missing: string
  interrupted?: boolean
  outdatedAfterCorrection: boolean
  result: {
    id: string
    version: string
    value: number
    unit: string
    history: number
    inputs: Record<string, { value: number; unit: string; source: string }>
  }
}

function label(key: string) {
  if (/^q\d+$/.test(key)) return 'Response ' + key.slice(1)
  if (key === 'female') return 'Female coefficient selected'
  const spaced = key.replace(/[A-Z]/g, char => ' ' + char.toLowerCase())
  return spaced[0].toUpperCase() + spaced.slice(1).replace(' tia', ' TIA')
}

export function ScoreExamples({ run, busy }: Work) {
  const [examples, show] = useState<Example[]>([])
  const [selection, select] = useState(0)
  const load = () => run(async () => {
    const response = await api<{ simulation: boolean; examples: Example[] }>('/clinic/arithmetic-examples')
    if (response.simulation !== true || !response.examples.length || response.examples.some(x => !names[x.result.id])) {
      throw new Error('Cannot verify this worksheet. Reopen the fictional clinic.')
    }
    select(0)
    show(response.examples)
  })
  const example = examples[selection]
  const result = example?.result
  return <details className="panel fixed-scores">
    <summary>Calculator examples · fictional inputs</summary>
    <p>Practice checking a calculation and its sources. These software tests have no clinical approval. No visit is attached. Nothing is saved to a record.</p>
    {!example && <button className="secondary" disabled={busy} onClick={load}>Load fixed examples</button>}
    {example && result && <>
      <label>Choose a calculation
        <select value={selection} onChange={event => select(Number(event.target.value))}>
          {examples.map((x, i) => <option key={x.result.id} value={i}>{names[x.result.id]}</option>)}
        </select>
      </label>
      <section aria-label="Fixed example" aria-live="polite">
        <p className="score-banner">Fictional example · No clinical approval</p>
        <h3>{names[result.id]} · {result.value.toFixed(result.id === 'bmi' ? 1 : 0)} {result.unit}</h3>
        <p>{example.basis} · fictional age {example.age} · history {result.history} · {result.version}</p>
        <dl>{Object.entries(result.inputs).sort(([a], [b]) => a.localeCompare(b)).map(([key, v]) =>
          <div key={key}>
            <dt>{label(key)}</dt>
            <dd>{key === 'female' ? (v.value ? 'Yes' : 'No') : v.value + ' ' + (v.unit === 'points' && v.value === 1 ? 'point' : v.unit)}</dd>
            <dd>{v.source}</dd>
          </div>)}</dl>
        <h4>When the example changes</h4>
        <p>Calculation stopped with {example.missing.replace(/^missing (\w+)/, (_, key) => 'missing ' + label(key).toLowerCase())}.</p>
        {example.interrupted && <p>The separate safety check interrupted the fictional interview even with an incomplete questionnaire.</p>}
        <p>After a correction, the earlier result is {example.outdatedAfterCorrection ? 'outdated' : 'unverified'}.</p>
      </section>
    </>}
  </details>
}
