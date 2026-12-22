import { useEffect, useState } from 'react'
import { api } from './api'
import { date } from './types'

type Safety = {
  desktopArchive?: boolean
  recoveryKit: {
    confirmed: boolean
    needsRecheck: boolean
    keyChanged?: boolean
    confirmedAt?: string
    command?: string
  }
  backup: {
    recorded: boolean
    state?: 'current' | 'clock' | 'missing' | 'overdue' | 'failed'
    ageSeconds?: number
    lastSuccess?: string
    lastAttempt?: string
    lastError?: string
    destinationKind?: string
  }
}

function backupMessage(backup: Safety['backup'], desktop: boolean) {
  const next = desktop ? '' : ' Check the backup worker and make a new copy.'
  if (backup.state === 'clock') return 'The backup dates are inconsistent. Check the server clock and verify a new copy.'
  if (backup.lastError || backup.state === 'failed') {
    return desktop
      ? 'The last backup attempt failed. Check available space and try a new filename.'
      : 'The last scheduled backup failed. Keep earlier copies. Check the backup worker logs.'
  }
  if (!backup.recorded || !backup.lastSuccess || backup.state === 'missing') {
    return 'No successful backup has been recorded yet.' + next
  }
  // Older servers only supply the timestamp. Prefer the database age to a
  // device clock that may be wrong or set to another time zone.
  const age = backup.ageSeconds ?? (Date.now() - Date.parse(backup.lastSuccess)) / 1000
  if (!Number.isFinite(age) || age < -300) return 'Could not verify the backup date. Check the clock and verify a new copy.'
  if (backup.state === 'overdue' || age > 72 * 3600) {
    return 'The last successful backup was over 72 hours ago.' + next
  }
  return ''
}

// InstallationSafety asks the owner to save a recovery kit and shows whether
// backups are running. Without the installation key nobody can open the
// journal, so the reminder stays until the owner confirms the kit's fingerprint.
export function InstallationSafety() {
  const [safety, setSafety] = useState<Safety>(),
    [attempt, retry] = useState(0),
    [failed, setFailed] = useState(false),
    [code, setCode] = useState(''),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    api<Safety>('/installation/safety', 'GET', undefined, { signal: controller.signal })
      .then(data => {
        if (!data?.backup || !data.recoveryKit) throw Error()
        if (!controller.signal.aborted) setSafety(data)
      })
      .catch(() => { if (!controller.signal.aborted) setFailed(true) })
    return () => controller.abort()
  }, [attempt])
  const reload = () => {
    setFailed(false)
    setSafety(undefined)
    retry(i => i + 1)
  }
  if (failed) return <section className="panel installation-safety">
    <p role="alert">Could not check recovery and backup status. Your journal is still available.</p>
    <button className="secondary" type="button" onClick={reload}>Retry backup check</button>
  </section>
  if (!safety) return <p role="status">Checking recovery and backup status…</p>
  const {recoveryKit: kit, backup, desktopArchive} = safety
  const message = backupMessage(backup, Boolean(desktopArchive))
  if (!desktopArchive && kit.confirmed && !kit.needsRecheck && !message) return null
  return (
    <section className="panel installation-safety" aria-labelledby="installation-safety-title">
      <h2 id="installation-safety-title">Protect your journal</h2>
      {!desktopArchive && (!kit.confirmed || kit.needsRecheck) && (
        <div>
          <p>
            {kit.keyChanged
              ? 'The installation key changed, so your earlier recovery kit only opens older backups. Make a new kit.'
              : kit.needsRecheck
                ? 'It has been a while since you confirmed your recovery kit. Check that you can still find it.'
                : 'Save a recovery kit. Without the installation key, nobody can open this journal if this computer or its Docker data is lost.'}{' '}
            On the computer running healthctl, run <code>{kit.command}</code> from the healthctl folder, move the file somewhere safe, and enter the fingerprint it prints.
          </p>
          <form
            className="inline-form"
            onSubmit={async (ev) => {
              ev.preventDefault()
              if (busy) return
              setBusy(true)
              setError('')
              try {
                setSafety(await api<Safety>('/installation/recovery', 'POST', { fingerprint: code }))
                setCode('')
              } catch (err) {
                setError(err instanceof Error ? err.message : 'Could not confirm the recovery kit.')
              } finally {
                setBusy(false)
              }
            }}
          >
            <label>
              Recovery kit fingerprint
              <input value={code} onChange={(ev) => setCode(ev.target.value)} placeholder="xxxx-xxxx-xxxx" autoComplete="off" spellCheck={false} />
            </label>
            <button className="secondary" disabled={busy || !code.trim()}>
              Confirm recovery kit
            </button>
          </form>
          {error && <p role="alert">{error}</p>}
        </div>
      )}
      {message && (
        <p className={backup.lastError ? 'form-error' : ''} role={backup.lastError || backup.state === 'clock' ? 'alert' : undefined}>
          {message}
          {backup.destinationKind === 'docker_volume' && ' Backups are in a Docker volume on this computer. Set CLINICAL_BACKUP_DIRECTORY to a folder on another drive.'}
        </p>
      )}
      {desktopArchive && <>
        {!message && backup.lastSuccess && <p>Last backup recorded on {date(backup.lastSuccess, true)}.</p>}
        <div className="archive-steps">
          <p><strong>Back up workspace</strong> in the launcher creates an encrypted file with your journal key.
            Keep a copy on another device and store the passphrase separately. A password reset cannot unlock it.</p>
          <p><strong>Restore a backup</strong> opens a separate workspace.
            Keep the original while you check the restored entries and any later changes.</p>
        </div>
      </>}
      <button type="button" className="secondary" disabled={busy} onClick={reload}>Recheck backup status</button>
    </section>
  )
}
