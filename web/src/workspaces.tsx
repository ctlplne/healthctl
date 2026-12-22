import { Worksheet, type Report } from './rehearsal'
import { useState } from 'react'
import { BookOpen, Building2, FlaskConical, Stethoscope } from 'lucide-react'
import { api, saveLocalFile } from './api'
import { sameRehearsal, supportedRehearsal } from './reportSnapshot'
import { date } from './types'

type Actions = { run: (job: () => Promise<void>) => void; busy: boolean }

export function StartingPoints({ clinic, busy, run, personal, settings }: Actions & {
  clinic: boolean; personal: () => void; settings: () => void
}) {
  const [view, setView] = useState('')
  return <section className="starting-points" aria-label="Choose a starting point">
    <div className="starting-grid">
      {[
        ['For myself', BookOpen],
        ['For my practice', Stethoscope],
        ['For my organization', Building2],
        ['Evaluate healthctl', FlaskConical],
      ].map(([name, Icon]) => <button key={String(name)} type="button" aria-expanded={view === name}
          onClick={() => setView(view === name ? '' : String(name))}>
        <Icon size={18} aria-hidden="true" />{String(name)}
      </button>)}
    </div>
    {view && <div className="starting-detail">
      {view === 'For myself' && <>
        <p>Describe a concern or start with a report. Review what was understood, correct it and take a brief to your visit.</p>
        <button className="primary" onClick={personal}>Prepare my visit</button>
      </>}
      {view === 'For my practice' && <>
        <p>Set up separate sign-ins for the front desk and clinicians. Assign each visit before anyone reads the history. Only use fictional information during this experimental beta.</p>
        {clinic ? <a className="primary" href="/clinic">Open clinic</a> : <p>For a staffed installation, enable CLINICAL_CLINIC_MODE=on and restart the app. You can rehearse now under Evaluate healthctl.</p>}
      </>}
      {view === 'For my organization' && <>
        <p>Start with the recovery kit, test a restore, then review model destinations and content approval. A successful connection alone cannot authorize clinical use.</p>
        <button className="primary" onClick={settings}>Review installation settings</button>
      </>}
      {view === 'Evaluate healthctl' && <>
        <p>Practice a handoff with a fictional clinic and scripted responses. No model account is needed. This ends your current sign-in. Sign in again to return to your journal.</p>
        <button disabled={busy} className="primary" onClick={() => run(async () => {
          await api('/evaluation', 'POST', {})
          location.replace('/clinic')
        })}>Enter fictional clinic</button>
      </>}
    </div>}
  </section>
}

export function Evaluation({ busy, run }: Actions) {
  const [report, setReport] = useState<Report>()
  const [reset, setReset] = useState('')
  const supported = report && supportedRehearsal(report)
  const [changed, setChanged] = useState(false)
  const showReport = (value: Report) => {
    setReport(value)
    setChanged(false)
  }
  const saveReport = async () => {
    // Recheck server permission, audit and current totals. Never substitute
    // the response for a snapshot a team already inspected.
    const latest = await api<Report>('/evaluation')
    if (!report || !sameRehearsal(report, latest)) {
      setReport(latest)
      setChanged(true)
      return
    }
    saveLocalFile(JSON.stringify(report, null, 2), 'fictional-evaluation.json')
    setChanged(false)
  }
  return <section className="panel" aria-labelledby="rehearsal-heading">
    <h2 id="rehearsal-heading">Rehearse a visit</h2>
    <ol>
      <li>Add a front desk and a clinician account below. Use fictional names and new passwords. Sign in on separate devices.</li>
      <li>Register a fictional adult. Scan the QR code on the clinic network or use the same-device handoff.</li>
      <li>Try “My nose is runny and I keep sneezing.” Review and confirm the history, then open it as the assigned clinician.</li>
      <li>Search for hay fever, inspect the passage and prepare a referral. Return here to measure the exercise.</li>
    </ol>
    <Worksheet busy={busy} run={run} report={report} show={setReport} />
    <div className="actions">
      <button className="secondary" disabled={busy} onClick={() => run(async () => showReport(await api<Report>('/evaluation')))}>Review rehearsal results</button>
      {supported && <button className="text-button" disabled={busy} onClick={() => run(saveReport)}>Download local report</button>}
    </div>
    {report && !supported && <p role="alert">This version cannot verify the feedback fields. Reload the app before reviewing or downloading.</p>}
    {changed && supported && <p role="alert">The results changed. No file was saved. Review the updated preview before downloading again.</p>}
    {supported && <div>
      <details>
        <summary>Preview feedback fields</summary>
        <p>Snapshot taken {date(report.generatedAt, true)}. The download keeps this snapshot, including the timer reading. Choose Review rehearsal results to refresh it.</p>
        <p>The report includes fictional totals, times and any exercise settings. Times may identify a team. It excludes names and histories. Nothing is submitted.</p>
        <pre className="exercise-preview">{JSON.stringify(report, null, 2)}</pre>
      </details>
      <p role="status">Since {date(report.startedAt, true)} · {report.visits} visits · {report.started} started · {report.confirmed} confirmed · 0 remote calls · $0 model usage</p>
      {report.meanSecondsToLastConfirmedUpdate !== undefined && <>
        <p>Mean time from registration to last confirmed update, including waits, was {Math.round(report.meanSecondsToLastConfirmedUpdate)} seconds.</p>
      </>}
    </div>}
    <details>
      <summary>Reset fictional clinic</summary>
      <p>Erase this exercise, all fictional accounts, histories and links. Your personal journal stays intact. Previous downloads remain on each device.</p>
      <label>Type RESET<input value={reset} autoComplete="off" onChange={e => setReset(e.target.value)} /></label>
      <button className="danger-button" disabled={busy || reset !== 'RESET'} onClick={() => run(async () => {
        await api('/evaluation','DELETE',{confirm:reset})
        location.replace('/')
      })}>Erase fictional clinic</button>
    </details>
  </section>
}
