import { useEffect, useRef, useState } from 'react'
import { api } from './api'
import { Callout } from './shared'
import { date } from './types'

export type Link = {
  qr: string
  url: string
  visitId: string
  patientId: string
  token: string
  expiresAt: string
  linkVersion: string
}
type Check = { active: boolean; linkVersion?: string; remainingMs: number }
type State = 'checking' | 'visible' | 'hidden' | 'changed' | 'unavailable'

// The server remains authoritative when the person opens the invitation.
// Limit the desk display separately, including on a slow or suspended tab.
function useDisplay(link: Link) {
  const [state, setState] = useState<State>('checking')
  const [attempt, setAttempt] = useState(0)
  const conceal = useRef<() => void>(() => {})
  useEffect(() => {
    let stopped = false
    const controller = new AbortController()
    let poll: number | undefined
    let expiry: number | undefined
    const stop = (next?: State) => {
      if (stopped) return
      stopped = true
      controller.abort()
      window.clearTimeout(limit)
      window.clearTimeout(poll)
      window.clearTimeout(expiry)
      if (next) setState(next)
    }
    const hide = () => stop('hidden')
    conceal.current = hide
    const lost = () => stop('unavailable')
    const visibility = () => { if (document.hidden) hide() }
    const limit = window.setTimeout(hide, 90000)
    const check = async () => {
      const started = performance.now()
      try {
        const current = await api<Check>('/clinic/visits/' + link.visitId + '/link/status', 'GET', undefined,
          { timeoutMs: 4000, signal: controller.signal })
        if (stopped) return
        if (current.active === false) return stop('changed')
        if (current.active !== true || !/^[0-9a-f]{64}$/.test(current.linkVersion ?? '') ||
            !Number.isSafeInteger(current.remainingMs) || current.remainingMs > 43200000) return lost()
        const remaining = current.remainingMs - (performance.now() - started)
        if (current.linkVersion !== link.linkVersion || remaining <= 0) return stop('changed')
        window.clearTimeout(expiry)
        expiry = window.setTimeout(() => stop('changed'), remaining)
        setState('visible')
        poll = window.setTimeout(check, 5000)
      } catch {
        lost()
      }
    }
    window.addEventListener('offline', lost)
    window.addEventListener('pagehide', hide)
    document.addEventListener('visibilitychange', visibility)
    if (document.hidden) hide()
    else void check()
    return () => {
      stop()
      window.removeEventListener('offline', lost)
      window.removeEventListener('pagehide', hide)
      document.removeEventListener('visibilitychange', visibility)
    }
  }, [attempt, link.visitId, link.linkVersion])
  return { state, hide: () => conceal.current(), retry: () => { setState('checking'); setAttempt(n => n + 1) } }
}

export function LinkPanel({ link, name }: { link: Link; name: string }) {
  const url = link.url
  const { state, hide, retry } = useDisplay(link)
  const [copy, setCopy] = useState('')
  if (state !== 'visible') return <Callout title={'Visit link for ' + name}>
    <p role="status">{{
      checking: 'Checking the visit link…',
      changed: 'This link is no longer current. Refresh the day list and check with the desk before issuing another link.',
      hidden: 'The private code is hidden. Check who is present before showing it again.',
      unavailable: 'Could not verify this link. Check your connection before showing the code again.',
    }[state]}</p>
    {(state === 'hidden' || state === 'unavailable') &&
      <button className="secondary" type="button" onClick={() => { setCopy(''); retry() }}>Check and show link</button>}
  </Callout>
  return (
    <Callout title={'Visit link for ' + name}>
      <p>
        Give this link only to the person attending. It expires {date(link.expiresAt, true)} or sooner if replaced or revoked.
        The code hides after 90 seconds or when you leave the tab. Reloading this page removes it from view.
      </p>
      <p>
        <img className="visit-qr" alt="QR code for this private visit link" src={link.qr} />
        <code className="visit-link">{url}</code>
        {['127.0.0.1','localhost','[::1]'].includes(location.hostname) &&
          <small> This address works only on this device. For a separate phone, use the clinic’s HTTPS address.</small>}
      </p>
      <div className="actions">
        <button
          type="button"
          className="secondary"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(url)
              setCopy('Copied')
            } catch {
              setCopy('Copy failed. Show the code directly.')
            }
          }}
        >
          Copy link
        </button>
        <button type="button" className="secondary" onClick={hide}>Hide link</button>
        <a className="primary" href={url}>
          Start on this device
        </a>
      </div>
      <p role="status">{copy}</p>
      <p className="status">
        Starting on this device signs you out here, so the next user cannot reach the front desk screens.
      </p>
    </Callout>
  )
}
