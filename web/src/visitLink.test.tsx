import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from './api'
import { LinkPanel } from './visitLink'

vi.mock('./api', async original => ({ ...await original<typeof import('./api')>(), api: vi.fn() }))
const check = vi.mocked(api)
const version = 'a'.repeat(64)
const live = { active: true, remainingMs: 3600000, linkVersion: version }
const link = {
  qr: 'data:image/png;base64,ZmFrZQ==', url: 'https://example.invalid/visit#private',
  visitId: 'visit', patientId: 'reg', token: 'private', linkVersion: version, expiresAt: '2026-06-01T00:00:00Z',
}
beforeEach(() => { vi.useFakeTimers(); check.mockResolvedValue(live) })
afterEach(() => { cleanup(); vi.useRealTimers(); vi.resetAllMocks() })

const panel = <LinkPanel link={link} name="Synthetic" />
function hidden() {
  expect(document.querySelector('.visit-qr,.visit-link,a')).toBeNull()
  expect(document.body.textContent).not.toContain('private-response')
  expect(document.body.innerHTML).not.toContain(link.url)
}
async function advance(ms: number) {
  await act(() => vi.advanceTimersByTimeAsync(ms).then(() => {}))
}

it('never sends the invitation to check status and hides a replacement from the same issuer', async () => {
  check.mockResolvedValueOnce(live).mockResolvedValueOnce({ ...live, linkVersion: 'b'.repeat(64) })
  render(panel)
  hidden()
  await advance(0)
  expect(screen.getByRole('link').getAttribute('href')).toBe(link.url)
  await advance(5000)
  hidden()
  expect(screen.getByText(/no longer current/)).toBeTruthy()
  expect(screen.queryByRole('button')).toBeNull()
  await advance(20000)
  expect(check).toHaveBeenCalledTimes(2)
  for (const args of check.mock.calls) {
    expect(args.slice(0,3)).toEqual(['/clinic/visits/visit/link/status', 'GET', undefined])
    expect(JSON.stringify(args)).not.toContain(link.token)
  }
})

it.each([null, {active:false}, {}, {...live, remainingMs: '5'}, {...live,remainingMs:0},
  {...live, remainingMs:43200001}, {...live,linkVersion:undefined}, {...live,active:1}])(
  'withholds unverified or inactive displays %#', async reply => {
    check.mockResolvedValueOnce(reply)
    render(panel)
    await advance(10000)
    hidden()
    expect(check).toHaveBeenCalledTimes(1)
  })

it('stops at the server lifetime even before the next poll', async () => {
  check.mockResolvedValueOnce({...live, remainingMs:200})
  render(panel)
  await advance(100)
  expect(screen.getByRole('img')).toBeTruthy()
  await advance(100)
  hidden()
})

it('does not show the code when an outstanding check finishes after hiding', async () => {
  let resolve!: (value: unknown) => void
  check.mockResolvedValueOnce(live).mockReturnValueOnce(new Promise(done => { resolve = done }))
  render(panel)
  await advance(5001)
  fireEvent.click(screen.getByRole('button', {name:'Hide link'}))
  hidden()
  expect(check.mock.calls[1][3]?.signal?.aborted).toBe(true)
  resolve(live)
  await advance(5000)
  hidden()
  fireEvent.click(screen.getByText('Check and show link'))
  hidden()
  await advance(0)
  expect(screen.getByRole('img')).toBeTruthy()
})

it('stops checking on loss of connectivity, failure, page exit and timed concealment', async () => {
  render(panel)
  await advance(0)
  fireEvent(window, new Event('offline'))
  hidden()
  check.mockRejectedValueOnce(Error('private-response'))
  fireEvent.click(screen.getByText('Check and show link'))
  await advance(0)
  hidden()
  fireEvent.click(screen.getByText('Check and show link'))
  await advance(0)
  fireEvent(window, new Event('pagehide'))
  hidden()
  fireEvent.click(screen.getByText('Check and show link'))
  await advance(89999)
  expect(screen.getByRole('img')).toBeTruthy()
  await advance(1)
  hidden()
  const calls = check.mock.calls.length
  await advance(30000)
  expect(check).toHaveBeenCalledTimes(calls)
})
