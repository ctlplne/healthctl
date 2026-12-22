import { useEffect, useRef, useState } from 'react'
import { api, SIGNED_OUT, updateToken } from './api'
import { Brand } from './shared'
import type { Session } from './types'

export async function visitSession(expected: Session, signal?: AbortSignal) {
  const current = await api<Session>('/session?passive=1', 'GET', undefined, { signal, timeoutMs: 8000 })
  if (current?.authenticated === false && current.csrf === '' && !current.role && !current.actorScope) return 'closed'
  if (current?.authenticated !== true || !current.actorScope || !current.csrf) throw Error('Unable to verify visit')
  return current.role === expected.role && current.actorScope === expected.actorScope && current.csrf === expected.csrf
    ? 'same' : 'changed'
}

export async function closeVisit(expected: Session) {
  const before = await visitSession(expected)
  if (before !== 'same') return before
  // A replacement login must not be signed out via an automatic token refresh.
  await api('/logout', 'POST', {}, { retried: true, timeoutMs: 8000 })
  return visitSession(expected)
}

function ConfirmExit({ stay, leave }: {stay: () => void; leave: () => void}) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => { dialog.current?.showModal() }, [])
  return (
    <dialog className="plan-welcome" ref={dialog} aria-labelledby="leave-title"
      onCancel={event => { event.preventDefault(); stay() }}>
      <h2 id="leave-title">Sign out of this visit?</h2>
      <p>Saved answers stay with the clinic. Unsaved changes will be lost. A private link can reopen this visit until it expires or the desk cancels it.</p>
      <p>Wait for sign-out before returning a shared device.</p>
      <div className="actions">
        <button className="secondary" autoFocus onClick={stay}>Stay in visit</button>
        <button className="primary" onClick={leave}>Sign out now</button>
      </div>
    </dialog>
  )
}

type State = 'active' | 'confirm' | 'closing' | 'failed' | 'closed' | 'changed'
export function useVisitExit(session: Session | null) {
  const [state, setState] = useState<State>('active')
  const [shield, setShield] = useState<'hidden' | 'checking' | 'retry' | null>(null)
  const [attempt, setAttempt] = useState(0)
  const active = state === 'active' || state === 'confirm'
  const channel = useRef<BroadcastChannel | null>(null)
  useEffect(() => {
    if (!session?.authenticated || !active) return
    const controller = new AbortController()
    let sequence = 0
    let timer: ReturnType<typeof setTimeout>
    const check = async (cover = false) => {
      clearTimeout(timer)
      const mine = ++sequence
      if (document.hidden) { setShield('hidden'); return }
      if (cover) setShield('checking')
      try {
        const result = await visitSession(session, controller.signal)
        if (controller.signal.aborted || mine !== sequence) return
        if (result !== 'same') { setState(result); return }
        setShield(null)
      } catch {
        if (controller.signal.aborted || mine !== sequence) return
        // Keep drafts in the mounted form during a temporary interruption.
        setShield('retry')
      }
      timer = setTimeout(() => void check(), 15000)
    }
    const refresh = () => void check(true)
    const hide = () => { ++sequence; clearTimeout(timer); setShield('hidden') }
    const restore = (event: PageTransitionEvent) => { if (event.persisted) refresh() }
    if (typeof BroadcastChannel !== 'undefined') {
      channel.current = new BroadcastChannel('healthctl-visit')
      channel.current.onmessage = refresh
    }
    document.addEventListener('visibilitychange', refresh)
    window.addEventListener('pagehide', hide)
    window.addEventListener('pageshow', restore)
    window.addEventListener(SIGNED_OUT, refresh)
    if (attempt || document.hidden) refresh()
    else timer = setTimeout(() => void check(), 15000)
    return () => {
      controller.abort()
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', refresh)
      window.removeEventListener('pagehide', hide)
      window.removeEventListener('pageshow', restore)
      window.removeEventListener(SIGNED_OUT, refresh)
      channel.current?.close()
      channel.current = null
    }
  }, [active, session, attempt])

  const finish = async () => {
    if (!session) return
    setState('closing')
    try {
      const outcome = await closeVisit(session)
      if (outcome === 'same') { setState('failed'); return }
      updateToken('')
      setState(outcome)
      if (typeof BroadcastChannel !== 'undefined') {
        const signal = new BroadcastChannel('healthctl-visit')
        signal.postMessage('check')
        signal.close()
      }
    } catch {
      setState('failed')
    }
  }
  const leave = () => setState('confirm')
  const confirm = state === 'confirm' && !shield && <ConfirmExit stay={() => setState('active')} leave={() => void finish()} />
  const cover = session && (!active || shield) && (
    <main className="loading">
      <Brand name={session.displayName} />
      {session.evaluation && <strong className="simulation">Fictional clinic · Simulation only</strong>}
      {state === 'closed' ? <>
        <h1>Signed out of this visit</h1>
        <p role="status">Close all visit tabs before returning the device. Ask the desk to cancel any shared link.</p>
      </> : state === 'changed' ? <>
        <h1>This sign-in changed</h1>
        <p role="alert">Keep the device private. Close all visit tabs and ask the desk to check access.</p>
      </> : state === 'failed' || (active && shield === 'retry') ? <>
        <h1>{active ? 'Visit hidden' : 'Sign-out unconfirmed'}</h1>
        <p role="alert">Keep the device with you. Reconnect and try again, or ask the desk to revoke the link.</p>
        <button className="primary" onClick={active ? () => setAttempt(count => count + 1) : () => void finish()}>
          {active ? 'Check visit again' : 'Retry sign-out'}
        </button>
      </> : <p role="status">{active ? 'Checking visit access…' : 'Signing out… Keep the device with you.'}</p>}
    </main>
  )
  return { active, leave, confirm, cover }
}
