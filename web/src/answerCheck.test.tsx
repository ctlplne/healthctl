import {cleanup,fireEvent,render,screen,waitFor} from '@testing-library/react'
import {afterEach,expect,it,vi} from 'vitest'
import {AnswerCheck} from './answerCheck'
import {api} from './api'
import type {Encounter} from './types'

vi.mock('./api',async original=>({...await original<typeof import('./api')>(),api:vi.fn()}))
afterEach(()=>{cleanup();vi.resetAllMocks()})
const history={id:'visit-1',historyRevision:2,confirmedRevision:2,revision:6,answers:[
  {id:'one',kind:'concern',active:true,question:'What happened?',text:'Fictional words'},
  {id:'two',kind:'reply',active:true,question:'When?',text:'Yesterday'},
  {id:'old',kind:'reply',active:true,sourceOutdated:true,question:'Old source'},
  {id:'retired',kind:'background',active:false,question:'Superseded'},
  {id:'separate',kind:'witness',active:true,question:'Another speaker'},
]} as Encounter
const initial={revision:6,status:'none',version:'first'}
const pending={revision:6,status:'requested',version:'second',answerId:'one',updatedAt:'2026-12-01T00:00:00Z'}
it('keeps unsupported, pending and unconfirmed visits outside this workflow',()=>{
  for(const fields of [{scopeReason:'Earlier restrictions'},{pending:'interview'},{confirmedRevision:1}]){
    render(<AnswerCheck e={{...history,...fields}}/>)
  }
  expect(api).not.toHaveBeenCalled()
  expect(screen.queryByRole('region')).toBeNull()
})
it('requires approval of the selected answer again after a change',async()=>{
  vi.mocked(api).mockResolvedValueOnce(initial).mockResolvedValueOnce(pending)
  render(<AnswerCheck e={history} clinician/>)
  const menu=await screen.findByRole('combobox')
  expect(screen.getAllByRole('option')).toHaveLength(3)
  const select=(value:string)=>fireEvent.change(menu,{target:{value}})
  select('two')
  fireEvent.click(screen.getByRole('checkbox'))
  select('one')
  const ask=screen.getByRole('button',{name:'Ask in this visit'})
  expect(ask.hasAttribute('disabled')).toBe(true)
  expect(screen.getByText('Fictional words')).toBeTruthy()
  fireEvent.click(screen.getByRole('checkbox'))
  fireEvent.click(ask)
  await screen.findByText('Waiting for a reply in the visit.')
  expect(api).toHaveBeenCalledWith('/encounters/visit-1/answer-check','POST',expect.objectContaining({
    version:'first',action:'request',approved:true,answerId:'one',revision:6,
  }),expect.anything())
})
it('checks an uncertain reply through a read without replaying it',async()=>{
  vi.mocked(api).mockResolvedValueOnce(pending).mockRejectedValueOnce(Error('offline'))
    .mockResolvedValueOnce({...pending,status:'discuss',version:'after'})
  render(<AnswerCheck e={history}/>)
  fireEvent.click(await screen.findByText('Discuss in person'))
  await screen.findByRole('alert')
  expect(screen.queryByText('Fictional words')).toBeNull()
  fireEvent.click(screen.getByText('Refresh request'))
  await waitFor(()=>expect(screen.getByRole('status').textContent).toContain('You asked to discuss'))
  expect(vi.mocked(api).mock.calls.map(c=>c[1])).toEqual(['GET','POST','GET'])
})
it.each([{...pending,revision:5},{...pending,answerId:'old'},{...pending,answerId:'separate'}])(
  'rejects stale or unrelated references %#',async result=>{
    vi.mocked(api).mockResolvedValueOnce(result)
    render(<AnswerCheck e={history}/>)
    await screen.findByRole('alert')
    expect(screen.queryByText('Discuss in person')).toBeNull()
    expect(screen.queryByText('Fictional words')).toBeNull()
  })
