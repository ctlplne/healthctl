import { fireEvent, render, screen, waitFor, cleanup } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { AssignmentChoice } from './assignment'
import { api } from './api'

vi.mock('./api', async importOriginal=>({...await importOriginal<typeof import('./api')>(), api:vi.fn()}))
afterEach(()=>{cleanup();vi.resetAllMocks()})
const visit={visitId:'sample',assignmentVersion:'before',patient:{name:'Fictional Drew'}}
const members=[{id:4,name:'Example'},{id:8,name:'Example'}]

it('distinguishes same-name observers, checks account and version, then refreshes',async()=>{
  const refresh=vi.fn()
  vi.mocked(api).mockResolvedValue({observerId:8,assignmentVersion:'after'})
  render(<AssignmentChoice observer visit={visit} members={members} current={4} refresh={refresh}/>)
  expect(screen.getByRole('option',{name:'Example · account 4'})).toBeTruthy()
  expect(screen.getByRole('option',{name:'Example · account 8'})).toBeTruthy()
  fireEvent.change(screen.getByLabelText('Observer for Fictional Drew'),{target:{value:'8'}})
  expect(api).not.toHaveBeenCalled()
  fireEvent.click(screen.getByText('Save measurement assignment'))
  await waitFor(()=>expect(refresh).toHaveBeenCalledTimes(1))
  expect(api).toHaveBeenCalledWith('/clinic/visits/sample/observer','PUT',{observerId:8,assignmentVersion:'before'})
})

it('cannot approve after a potential recipient disappears',()=>{
  const props={visit,members,current:4,refresh:vi.fn()}
  const view=render(<AssignmentChoice {...props}/>)
  fireEvent.change(screen.getByLabelText('Assignment'),{target:{value:'8'}})
  view.rerender(<AssignmentChoice {...props} members={members.slice(0,1)}/>)
  expect(screen.getByRole('alert').textContent).toContain('no longer available')
  fireEvent.click(screen.getByText('Save clinician assignment'))
  expect(api).not.toHaveBeenCalled()
  fireEvent.click(screen.getByText('Cancel change'))
  expect(document.activeElement).toBe(screen.getByLabelText('Assignment'))
})

it.each([undefined, {clinicianId:0,assignmentVersion:'before'}, {clinicianId:8,assignmentVersion:'after'}])(
  'requires a refresh after an unverified reply %#', async response=>{
    const refresh=vi.fn()
    vi.mocked(api).mockResolvedValue(response)
    render(<AssignmentChoice visit={visit} members={members} current={4} refresh={refresh}/>)
    fireEvent.change(screen.getByLabelText('Assignment'),{target:{value:'0'}})
    fireEvent.click(screen.getByText('Save clinician assignment'))
    expect((await screen.findByRole('alert')).textContent).toContain('Could not confirm')
    expect(refresh).not.toHaveBeenCalled()
    expect(screen.queryByText('Save clinician assignment')).toBeNull()
    fireEvent.click(screen.getByText('Refresh day list'))
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(api).toHaveBeenCalledTimes(1)
  })
