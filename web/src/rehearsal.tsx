import { useEffect, useState } from 'react'
import { api } from './api'
import type { Work } from './forms'

export type Exercise = {
  revision: number
  department: string
  elapsedSeconds: number
  endedAt?: string
  usualSeconds: number
  missing: string[]
  assisted: boolean
}

export type Report = {
  format: string
  simulation: boolean
  generatedAt: string
  remoteCalls: number
  modelCostUSD: number
  visits: number
  started: number
  confirmed: number
  startedAt: string
  exercise?: Exercise
  differenceSecondsPerConfirmedVisit?: number
  meanSecondsToLastConfirmedUpdate?: number
}

const exercises = [
  ['general', 'General practice', 'Register a fictional adult with sneezing. Practice assignment and replace the link before the person opens it.', 'general'],
  ['respiratory', 'Respiratory clinic', 'Hand off a visit on another device. Check who described the cough and where the report came from. Leave uncertain statements unresolved.', 'respiratory'],
  ['metabolic', 'Metabolic clinic', 'Review the sample glucose report. Keep the missing unit unresolved. Record a separate observed measurement and correct it.', 'metabolic'],
]
const gaps = ['setup', 'role', 'link', 'language', 'report', 'review', 'evidence', 'integration', 'recovery', 'accessibility']

export function Worksheet({ busy, run, report, show }: Work & { report?: Report; show: (r: Report) => void }) {
  const exercise = report?.exercise
  const [department, select] = useState('general')
  const [minutes, change] = useState('')
  const [missing, mark] = useState<string[]>([])
  const [assisted, assist] = useState(false)
  const [failed, failure] = useState(false)
  useEffect(() => {
    let current = true
    if (!report) api<Report>('/evaluation').then(r => {
      if (current && r.exercise) show(r)
    }).catch(() => { if (current) failure(true) })
    return () => { current = false }
  }, [report, show])
  useEffect(() => {
    if (exercise) {
      select(exercise.department)
      change(exercise.usualSeconds ? String(exercise.usualSeconds / 60) : '')
      mark(exercise.missing)
      assist(exercise.assisted)
    }
  }, [exercise])
  const current = exercises.find(item => item[0] === department) || exercises[0]
  const invalid = !!minutes && (!Number.isFinite(Number(minutes)) || Number(minutes) <= 0 || Number(minutes) > 1440)
  const save = (finish = false) => run(async () => {
    show(await api<Report>('/evaluation', 'PUT', {
      revision: exercise?.revision || 0, department, missing, assisted, finish,
      usualSeconds: Math.round(60 * Number(minutes)),
    }))
  })
  return <details>
    <summary>Timed exercise and process comparison</summary>
    <p>Choose one department per rehearsal. Timing continues between sign-ins and includes waiting. The report counts visits since the last reset. Save your results before resetting for another department.</p>
    {failed && !report && <p role="alert">Could not resume the worksheet. Review rehearsal results and try again.</p>}
    <label>Fictional department<select disabled={busy || !!exercise} value={department} onChange={e => select(e.target.value)}>
      {exercises.map(([key, label]) => <option key={key} value={key}>{label}</option>)}
    </select></label>
    <p>{current[2]}</p>
    <a href={'/sample-' + current[3] + '.txt'} download>Save fictional sample report</a>
    {exercise && <p role="status">{exercise.endedAt ? 'Finished' : 'In progress'} · {exercise.elapsedSeconds} seconds at last check. Review rehearsal results to refresh.</p>}
    <fieldset disabled={busy || !!exercise?.endedAt}>
      <legend>Local comparison</legend>
      <label>Usual process per visit in minutes (optional)<input inputMode="decimal" type="number" min="0.1" max="1440" step="0.1"
        value={minutes} aria-invalid={invalid} onChange={e => change(e.target.value)} /></label>
      {invalid && <p role="alert">Use a positive duration of at most 1,440 minutes or leave blank.</p>}
      <label><input type="checkbox" checked={assisted} disabled={exercise?.assisted} onChange={e => assist(e.target.checked)}/> Someone provided assistance</label>
      <p>Which requirements were missing or difficult?</p>
      <div className="exercise-gaps">{gaps.map(g => <label key={g}>
        <input type="checkbox" checked={missing.includes(g)} onChange={e => mark(e.target.checked ? [...missing, g] : missing.filter(v => v !== g))} /> {g}
      </label>)}</div>
      {!exercise?.endedAt && <div className="actions">
        <button type="button" className="secondary" disabled={invalid || busy || (failed && !report)} onClick={() => save()}>{exercise ? 'Save observations' : 'Start timed exercise'}</button>
        {exercise && <button type="button" disabled={invalid || busy} onClick={() => save(true)}>Finish timed exercise</button>}
      </div>}
    </fieldset>
    {report?.differenceSecondsPerConfirmedVisit !== undefined && <p>Mean registration to last confirmed update minus usual time · {(report.differenceSecondsPerConfirmedVisit / 60).toFixed(1)} minutes per confirmed visit.</p>}
  </details>
}
