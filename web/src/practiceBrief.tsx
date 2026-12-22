import { useEffect, useRef, useState } from 'react'
import { api } from './api'
import { date, type Encounter } from './types'

type Mode = 'personal' | 'visit' | 'clinician'
type Action = 'preview' | 'approve' | 'request' | 'withdraw' | 'read'
type Result = {
  preview?: string
  lines?: { label: string; text: string; active?: boolean }[]
  reference?: string
  clinician?: string
  expiresAt?: string
}
const titles = {
  personal: 'Share a personal summary with my practice',
  visit: 'Request a summary from my personal journal',
  clinician: 'Open a personal summary for this consultation',
}

export function PracticeBrief({ e, mode }: { e: Encounter; mode: Mode }) {
  if (e.demo || e.pending || e.confirmedRevision !== e.historyRevision || !e.historyRevision) return null
  return <Handoff key={e.id + '/' + e.revision + '/' + mode} e={e} mode={mode} />
}

function Handoff({ e, mode }: { e: Encounter; mode: Mode }) {
  const [reference, setReference] = useState('')
  const [person, setPerson] = useState('')
  const [checked, setChecked] = useState(false)
  const [result, setResult] = useState<Result>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const generation = useRef(0)
  const details = useRef<HTMLDetailsElement>(null)
  const clear = () => {
    generation.current++
    setReference('')
    setPerson('')
    setResult(undefined)
    setChecked(false)
    setMessage('')
    setError('')
    setBusy(false)
  }
  const close = () => {
    clear()
    if (details.current) details.current.open = false
  }

  useEffect(() => {
    const hide = () => { if (document.hidden && mode === 'clinician') close() }
    document.addEventListener('visibilitychange', hide)
    window.addEventListener('pagehide', close)
    return () => {
      generation.current++
      document.removeEventListener('visibilitychange', hide)
      window.removeEventListener('pagehide', close)
    }
  }, [mode])
  useEffect(() => {
    if (!result) return
    const timer = window.setTimeout(close, mode === 'clinician' ? 120000 :
      Math.max(0, Date.parse(result.expiresAt || '') - Date.now()))
    return () => window.clearTimeout(timer)
  }, [result, mode])

  async function send(action: Action) {
    if (busy) return
    const current = ++generation.current
    setError('')
    setMessage('')
    setBusy(true)
    try {
      const reply = await api<Result>('/encounters/' + e.id + '/consultation-brief', 'POST', {
        revision: e.revision, action, policy: 'consultation-history/1',
        confirm: action === 'withdraw' || checked,
        ...(action === 'preview' || action === 'approve'
          ? { reference: reference.trim(), registeredName: person.trim(), preview: result?.preview } : {}),
      })
      if (current !== generation.current || !details.current?.open || (mode === 'clinician' && document.hidden)) return
      setChecked(false)
      if (action === 'withdraw' || action === 'approve') {
        clear()
        setMessage(action === 'withdraw'
          ? 'No pending handoff remains for this visit. This cannot recall anything already seen.'
          : 'Approved for one read. Keep both sessions active until the clinician opens it. Access expires ' + date(reply.expiresAt!, true) + '.')
      } else {
        setResult(reply)
        setMessage(action === 'read' ? 'Opened once. This view closes in two minutes or when hidden.'
          : action === 'request' ? 'Reference ready. Keep it private.' : 'Check every line before approving.')
      }
    } catch (err) {
      if (generation.current !== current) return
      setChecked(false)
      setError((err instanceof Error ? err.message : 'Handoff unavailable.') +
        (action === 'read' ? ' If delivery was interrupted, request a new handoff.' : ''))
    } finally {
      if (generation.current === current) setBusy(false)
    }
  }
  return (
    <details className="practice-brief" ref={details} onToggle={ev => { if (!ev.currentTarget.open) clear() }}>
      <summary>{titles[mode]}</summary>
      <p>One read by the assigned clinician on this installation. The two visits stay separate. The handoff sends no text to a model and creates no download or clinical draft. Someone who sees it can still copy it.</p>
      {mode !== 'clinician' && <p>Access ends after ten minutes or sooner if either session ends or times out, the journal switches profiles, the link expires, a visit changes, the assignment changes or you withdraw. Use separate browser profiles for the journal and visit.</p>}
      {error && <p role="alert">{error}</p>}
      {message && <p role="status">{message}</p>}
      {mode === 'visit' && <>
        <p>Use this only for your own history. Enter the reference in your personal journal under Report. A new reference cancels any earlier permission for this visit.</p>
        {result?.reference && <label>Private reference for {result.clinician}
          <input readOnly autoComplete="off" value={result.reference} onFocus={ev => ev.currentTarget.select()} />
        </label>}
        <label><input type="checkbox" checked={checked} disabled={busy} onChange={ev => setChecked(ev.target.checked)} /> I want to pair this confirmed visit with my own personal journal.</label>
        <button type="button" className="secondary" disabled={busy || !checked} onClick={() => void send('request')}>Create private reference</button>
      </>}
      {mode === 'personal' && !result?.preview && <>
        <p>Open your confirmed clinic visit and request a private reference. Select only a visit for the same person. Your summary can include identifying details.</p>
        <label>Registered name at the practice<input autoComplete="off" maxLength={120} value={person} disabled={busy} onChange={ev => setPerson(ev.target.value)} /></label>
        <label>Private reference from my visit<input autoComplete="off" spellCheck={false} maxLength={32} value={reference} disabled={busy} onChange={ev => setReference(ev.target.value)} /></label>
        <button type="button" className="secondary" disabled={busy || !person.trim() || !/^[a-f0-9]{32}$/.test(reference.trim())} onClick={() => void send('preview')}>Preview personal summary</button>
      </>}
      {result?.expiresAt && <p>{result.clinician} · Expires {date(result.expiresAt, true)}</p>}
      {result?.lines && <section aria-label="Personal consultation summary">
        <h3>Personal consultation summary</h3>
        {result.lines.map((line,i) => <div key={i} className={line.active ? 'callout alert screen-alert' : 'history-row'} role={line.active ? 'alert' : undefined}>
          <strong>{line.label}</strong><p>{line.text}</p>
        </div>)}
      </section>}
      {mode === 'personal' && result?.preview && <>
        <label><input type="checkbox" disabled={busy} checked={checked} onChange={ev => setChecked(ev.target.checked)} /> I verified this history belongs to {person}. I authorize {result.clinician} to read this exact summary once for the consultation.</label>
        <button type="button" className="secondary" disabled={busy || !checked} onClick={() => void send('approve')}>Approve one read</button>
        <button type="button" className="text-button" disabled={busy} onClick={clear}>Discard preview</button>
      </>}
      {mode === 'clinician' && !result?.lines && <>
        <label><input type="checkbox" disabled={busy} checked={checked} onChange={ev => setChecked(ev.target.checked)} /> I verified the person and need this summary for the assigned visit. Opening consumes permission.</label>
        <button type="button" className="secondary" disabled={busy || !checked} onClick={() => void send('read')}>Read approved summary once</button>
      </>}
      {mode !== 'clinician' && <button type="button" className="text-button" disabled={busy} onClick={() => void send('withdraw')}>Withdraw handoff</button>}
      {mode === 'clinician' && result?.lines && <button type="button" className="secondary" onClick={close}>Close summary</button>}
    </details>
  )
}
