import { afterEach, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { Encounter } from './types'
import { Rechecks } from './rechecks'

const encounter = { id:'fictional', revision:8, confirmedRevision:2, historyRevision:2 } as Encounter
const snapshot = { today:'2026-01-26', revision:8, measurements:2, labs:1, tasks:[] }
const path = '/api/encounters/fictional/rechecks'
const reply = (obj:unknown) => new Response(JSON.stringify(obj))
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

async function begin() {
  render(<Rechecks encounter={encounter} />)
  fireEvent.click(screen.getByText('Local rechecks for this visit'))
  fireEvent.change(await screen.findByLabelText('What to recheck'), {target:{value:'Fictional violet task'}})
  fireEvent.change(screen.getByLabelText('Clinician-selected date'), {target:{value:'2026-01-27'}})
  fireEvent.click(screen.getByLabelText(/I reviewed this visit/))
  fireEvent.click(screen.getByText('Save local recheck'))
  expect((await screen.findByRole('alert')).textContent).toContain('Check the receipt')
  expect(screen.queryByText('Save local recheck')).toBeNull()
}

it('checks only the interrupted change and keeps it until a valid receipt arrives',async () => {
  const calls = vi.fn()
    .mockResolvedValueOnce(reply(snapshot))
    .mockRejectedValueOnce(new Error('reply lost'))
    .mockResolvedValueOnce(reply(snapshot))
    .mockResolvedValueOnce(reply({...snapshot,saved:true}))
  vi.stubGlobal('fetch', calls)
  await begin()
  const {requestId} = JSON.parse(calls.mock.calls[1][1].body)
  expect(requestId).toBeTruthy()
  fireEvent.click(screen.getByText('Check saved change'))
  await screen.findByText(/task list was incomplete/)
  fireEvent.click(screen.getByText('Check saved change'))
  await screen.findByText(/earlier change was saved/)
  expect(calls).toHaveBeenCalledTimes(4)
  for (const [url, options] of calls.mock.calls.slice(2)) {
    expect(url).toBe(path+'/receipt')
    expect(JSON.parse(options.body)).toEqual({requestId})
  }
  expect((screen.getByLabelText('What to recheck') as HTMLInputElement).value).toBe('')
  expect((screen.getByLabelText(/I reviewed this visit/) as HTMLInputElement).checked).toBe(false)
})

it('requires a new review and keeps the original key if a receipt is missing',async () => {
  const calls = vi.fn()
    .mockResolvedValueOnce(reply(snapshot))
    .mockResolvedValueOnce(new Response(''))
    .mockResolvedValueOnce(reply({...snapshot,saved:false}))
    .mockResolvedValueOnce(reply(snapshot))
  vi.stubGlobal('fetch',calls)
  await begin()
  fireEvent.click(screen.getByText('Check saved change'))
  await screen.findByText(/No receipt found yet/)
  expect((screen.getByLabelText('What to recheck') as HTMLInputElement).value).toBe('Fictional violet task')
  expect((screen.getByText('Save local recheck') as HTMLButtonElement).disabled).toBe(true)
  expect(calls).toHaveBeenCalledTimes(3)
  fireEvent.click(screen.getByLabelText(/I reviewed this visit/))
  fireEvent.click(screen.getByText('Save local recheck'))
  await waitFor(()=>expect((screen.getByLabelText('What to recheck') as HTMLInputElement).value).toBe(''))
  expect(calls.mock.calls[3][1].body).toEqual(calls.mock.calls[1][1].body)
})

it('drops late data after closing the list and loads the current assignment on return',async () => {
  let finish!:(res:Response)=>void
  const held = new Promise<Response>(resolve=>{finish=resolve})
  const calls = vi.fn().mockReturnValueOnce(held).mockResolvedValueOnce(reply(snapshot))
  vi.stubGlobal('fetch',calls)
  render(<Rechecks encounter={encounter} />)
  const open = screen.getByText('Local rechecks for this visit')
  fireEvent.click(open)
  await screen.findByText('Checking saved tasks…')
  fireEvent.click(open)
  await waitFor(()=>expect(calls.mock.calls[0][1].signal.aborted).toBe(true))
  fireEvent.click(open)
  await screen.findByLabelText('What to recheck')
  await act(async () => {
    finish(reply({...snapshot,revision:7}))
    await held
  })
  expect(screen.queryByRole('alert')).toBeNull()
  expect(screen.getByText('Save local recheck')).toBeTruthy()
})
