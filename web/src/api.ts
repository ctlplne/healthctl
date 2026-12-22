import type { Fields } from './types'
let token = ''
let actor = ''
export function updateToken(value: string, scope = '') {
  actor = scope
  token = value
}
export class RequestError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

// SIGNED_OUT is dispatched on window when the server says the session ended,
// so the app can ask the user to sign in again without losing what is on screen.
export const SIGNED_OUT = 'healthctl:signed-out'

export type RequestOptions = {
  ndjson?: boolean
  asyncModel?: boolean
  signal?: AbortSignal
  audioConsent?: boolean
  // timeoutMs bounds the whole request. Uploads get longer by default.
  timeoutMs?: number
  // retried marks the one retry after a CSRF token refresh.
  retried?: boolean
  // reauthed marks the one retry after the user entered the password again.
  reauthed?: boolean
}

// A sensitive action needs a password entered recently. The app registers a
// handler that asks for it; the request is then sent once more.
let reauthHandler: (() => Promise<boolean>) | null = null
export function setReauthHandler(handler: (() => Promise<boolean>) | null) {
  reauthHandler = handler
}

const defaultTimeout = (method: string, body?: Fields | FormData | Blob) =>
  body instanceof FormData || body instanceof Blob ? 300_000 : method === 'GET' ? 20_000 : 60_000

// api is the one way the app talks to its server: it times out, honors the
// caller's cancellation, reports an ended session, and refreshes the CSRF
// token once when the server asks for it.
export async function api<T>(
  path: string,
  method = 'GET',
  body?: Fields | FormData | Blob,
  options: RequestOptions = {},
): Promise<T> {
  const controller = new AbortController()
  let timedOut = false
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, options.timeoutMs ?? defaultTimeout(method, body))
  const cancel = () => controller.abort()
  if (options.signal?.aborted) controller.abort()
  options.signal?.addEventListener('abort', cancel, { once: true })
  let response: Response
  let text: string
  const requestedActor = actor
  try {
    response = await fetch('/api' + path, {
      method,
      credentials: 'same-origin',
      cache: 'no-store',
      signal: controller.signal,
      headers: {
        Accept: 'application/json',
        ...(actor ? { 'X-Healthctl-Actor': actor } : {}),
        ...(options.asyncModel ? { Prefer: 'respond-async' } : {}),
        ...(options.audioConsent ? { 'X-Audio-Consent': 'openai-api' } : {}),
        ...(body instanceof Blob ? { 'Content-Type': 'audio/wav' } : {}),
        ...(body && !(body instanceof FormData) && !(body instanceof Blob)
          ? { 'Content-Type': 'application/json' }
          : {}),
        ...(method !== 'GET' ? { 'X-CSRF-Token': token } : {}),
      },
      ...(body
        ? {
            body:
              body instanceof FormData || body instanceof Blob
                ? body
                : JSON.stringify(body),
          }
        : {}),
    })
    // fetch resolves at the headers. A partial body is still an
    // outstanding request and must share its timeout and cancellation.
    if (response.status === 401 && path !== '/session' && path !== '/login') {
      window.dispatchEvent(new Event(SIGNED_OUT))
    }
    text = await response.text()
  } catch (err) {
    if (timedOut) {
      throw new RequestError(0, 'The application took too long to answer. Check what was saved before trying again.')
    }
    if (options.signal?.aborted) throw err
    throw new RequestError(
      0,
      'The application could not be reached. Reconnect, then retry only after checking what was saved.',
    )
  } finally {
    clearTimeout(timer)
    options.signal?.removeEventListener('abort', cancel)
  }
  if (response.status === 403 && method !== 'GET' && !options.retried &&
      requestedActor === actor && (await refreshToken(requestedActor, options.signal)) &&
      requestedActor === actor && !options.signal?.aborted) {
    return api<T>(path, method, body, { ...options, retried: true })
  }
  if (!response.ok) {
    let error: { error?: unknown; reauth?: boolean } = {}
    try {
      error = JSON.parse(text) ?? {}
    } catch {
      // Never display arbitrary proxy error pages or partial replies.
    }
    if (response.status === 403 && error.reauth && reauthHandler && !options.reauthed &&
        requestedActor === actor && (await reauthHandler()) && requestedActor === actor && !options.signal?.aborted) {
      return api<T>(path, method, body, { ...options, reauthed: true })
    }
    throw new RequestError(
      response.status,
      typeof error.error === 'string'
        ? error.error
        : 'The request could not be completed.',
    )
  }
  if (options.ndjson) {
    if (response.headers.get('Content-Type') !== 'application/x-ndjson' || !text.endsWith('\n')) {
      throw new RequestError(0,'Incomplete monitoring download. Verify the audit history and try again.')
    }
    const lines = text.trimEnd().split('\n').map(line=>JSON.parse(line))
    const last = lines.at(-1)
    if(typeof last?.checkpoint!=='string'||typeof last.more!=='boolean'||!lines.slice(0,-1).every(v=>Number.isInteger(v.index))){
      throw new RequestError(0,'Invalid monitoring download. Recheck the audit history.')
    }
    return text as T
  }
  try {
    return text ? (JSON.parse(text) as T) : (undefined as T)
  } catch {
    throw new RequestError(0, 'The reply was incomplete. Check what was saved before trying again.')
  }
}

async function refreshToken(scope: string, caller?: AbortSignal): Promise<boolean> {
  if (caller?.aborted) return false
  const controller = new AbortController()
  const cancel = () => controller.abort()
  const timer = setTimeout(cancel, defaultTimeout('GET'))
  caller?.addEventListener('abort', cancel, { once: true })
  try {
    const r = await fetch('/api/session', { signal: controller.signal, credentials: 'same-origin', cache: 'no-store', headers: { Accept: 'application/json' } })
    const s = (await r.json()) as { csrf?: string; authenticated?: boolean; actorScope?: string }
    if (scope !== actor || (s.actorScope ?? '') !== actor || !s.authenticated || !s.csrf || s.csrf === token) return false
    token = s.csrf
    return true
  } catch {
    return false
  } finally {
    caller?.removeEventListener('abort', cancel)
    clearTimeout(timer)
  }
}

// latest wraps an async loader so only the newest call's result is used. An
// older response that arrives late is dropped instead of overwriting newer data.
export function latest<A extends unknown[], T>(load: (...args: A) => Promise<T>) {
  let sequence = 0
  return async (...args: A): Promise<{ value: T; current: boolean }> => {
    const mine = ++sequence
    const value = await load(...args)
    return { value, current: mine === sequence }
  }
}

// upload sends a form with progress and cancel. fetch can't report upload
// progress, so this one request uses XMLHttpRequest with the same headers.
export function upload<T>(
  path: string,
  data: FormData,
  { onProgress, signal, makeRequest = () => new XMLHttpRequest() }: { onProgress?: (fraction: number) => void; signal?: AbortSignal; makeRequest?: () => XMLHttpRequest } = {},
): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = makeRequest()
    xhr.open('POST', '/api' + path)
    xhr.withCredentials = true
    xhr.timeout = defaultTimeout('POST', data)
    xhr.setRequestHeader('Accept', 'application/json')
    xhr.setRequestHeader('X-CSRF-Token', token)
    if (actor) xhr.setRequestHeader('X-Healthctl-Actor', actor)
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && onProgress) onProgress(ev.loaded / ev.total)
    }
    xhr.onload = () => {
      let parsed: { error?: unknown } = {}
      try {
        parsed = xhr.responseText ? JSON.parse(xhr.responseText) : {}
      } catch {
        if (xhr.status >= 200 && xhr.status < 300) {
          reject(new RequestError(0, 'The upload reply was incomplete. Check what was saved before trying again.'))
          return
        }
        parsed = {}
      }
      if (xhr.status === 401) window.dispatchEvent(new Event(SIGNED_OUT))
      if (xhr.status >= 200 && xhr.status < 300) resolve(parsed as T)
      else reject(new RequestError(xhr.status, typeof parsed.error === 'string' ? parsed.error : 'The upload could not be completed.'))
    }
    xhr.onerror = () => reject(new RequestError(0, 'The application could not be reached. Reconnect, then retry only after checking what was saved.'))
    xhr.ontimeout = () => reject(new RequestError(0, 'The upload took too long. Check what was saved before trying again.'))
    const cancel = () => xhr.abort()
    xhr.onloadend = () => signal?.removeEventListener('abort', cancel)
    xhr.onabort = () => reject(new RequestError(0, 'Upload cancelled. Check what was saved before trying again.'))
    if (signal?.aborted) {
      reject(new RequestError(0, 'Upload cancelled.'))
      return
    }
    signal?.addEventListener('abort', cancel, { once: true })
    xhr.send(data)
  })
}

// download fetches a file through api(), so an expired password window asks
// for the password instead of saving an error, and then saves it under name.
export async function download(path: string, name: string, doc: Document = document) {
  const ndjson = name.endsWith('.ndjson')
  const data = await api<unknown>(path, 'GET', undefined, {ndjson})
  const body = ndjson ? String(data) : JSON.stringify(data, null, 2)
  saveLocalFile(body, name, doc, ndjson)
}

export function saveLocalFile(body: string, name: string, doc: Document = document, ndjson = false) {
  const url = URL.createObjectURL(new Blob([body], { type: ndjson ? 'application/x-ndjson' : 'application/json' }))
  const link = doc.createElement('a')
  link.href = url
  link.download = name
  doc.body.append(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}
