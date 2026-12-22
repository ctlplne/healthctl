import { useEffect, useState } from 'react'
import { api, RequestError } from './api'
import type { Passage, SearchResult } from './evidence'

type Checkpoint = { revision?: number; corpusVersion: string; checked: string }
export type CheckedSearch = SearchResult & { checked: string; expires: number }
type Visit = { base: string; revision: number }
const maxAge = 5 * 60 * 1000

export const unavailable = 'The active sources could not be verified. Search again to check the current collection.'

export function checkedResult(result: SearchResult, stamp: Checkpoint, started: number, visit?: Visit): CheckedSearch {
  if (stamp.revision !== visit?.revision) {
    throw new RequestError(409, 'The history changed. Reopen the visit before searching again.')
  }
  const checked = Date.parse(stamp.checked)
  if (!stamp.corpusVersion || stamp.corpusVersion !== result.corpusVersion || !Number.isFinite(checked)) throw Error(unavailable)
  // Bound every snapshot, including an abstention. Never display beyond the
  // first review or access deadline. Use server time, subtracting the whole
  // round trip so a slow connection cannot extend display permissions.
  let duration = maxAge
  for (const p of result.passages ?? []) {
    if (p.status !== 'active') throw Error(unavailable)
    if (!p.license) continue
    if (!p.license.index || !p.license.display) throw Error(unavailable)
    for (const day of [p.license.until, p.license.reviewUntil ?? p.license.until]) {
      duration = Math.min(duration, Date.parse(day+'T00:00:00Z') - checked)
    }
  }
  const expires = started + duration
  if (!Number.isFinite(expires) || expires <= Date.now()) throw Error(unavailable)
  return { ...result, checked: stamp.checked, expires }
}

export async function verifyResult(result: SearchResult, visit?: Visit) {
  const started = Date.now()
  const stamp = await api<Checkpoint>(visit ? visit.base+'/research' : '/evidence/revision')
  return checkedResult(result, stamp, started, visit)
}

export function matchesPassage(p: Passage, actual: Passage) {
  return p.status === 'active' && actual.status === 'active' && sameEdition(p, actual)
}

// Previously issued references can still point to an explicitly retired
// edition. Never substitute a changed edition or a different access state.
export function matchesSavedPassage(p: Passage, actual: Passage) {
  return !p.license && !actual.license && !!p.manifestHash && p.status === actual.status &&
    (p.status === 'active' || p.status === 'retired') && sameEdition(p, actual)
}

function sameEdition(p: Passage, actual: Passage) {
  return actual.collection === p.collection &&
    actual.version === p.version && actual.id === p.id && actual.text === p.text &&
    actual.manifestHash === p.manifestHash
}

// No background requests that would renew an idle sign-in or resubmit a
// question. A restored tab also checks elapsed time after device sleep.
export function useExpired(result?: CheckedSearch | null) {
  const [invalid, setInvalid] = useState<CheckedSearch>()
  useEffect(() => {
    if (!result) return
    const check = () => {
      if (Date.now() >= result.expires) setInvalid(result)
    }
    const timer = window.setTimeout(() => setInvalid(result), Math.max(0,result.expires - Date.now()))
    document.addEventListener('visibilitychange', check)
    window.addEventListener('pageshow', check)
    return () => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', check)
      window.removeEventListener('pageshow', check)
    }
  }, [result])
  return !!result && (invalid === result || Date.now() >= result.expires)
}
