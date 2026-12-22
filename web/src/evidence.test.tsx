import { describe, expect, it, vi } from 'vitest'
import { render, screen, cleanup, act, renderHook, fireEvent } from '@testing-library/react'
import { AttachedLiterature, PassageView, type Passage, type SearchResult } from './evidence'

import { ResearchComparison, type FeatureComparison } from './researchComparison'
import type { Answer, Fact } from './types'
import { checkedResult, matchesPassage, matchesSavedPassage, useExpired } from './currentEvidence'

const passage = {
  collection:'fictional', version:'v2', id:'sample', status:'active', title:'Training material',
  text:'Fictional fixture.', verified:'2026-04-10', publisher:'Fictional publisher', published:'2026',
  population:'Training', limitations:'Exercise only', section:'Test', url:'', rightsUrl:'',
  rights:'Training', reviewStatus:'unreviewed_for_application', conflictsWith:[],
} satisfies Passage

describe('Evidence origin and changes', () => {
  it('identifies the exact edition of a passage above the quotation', () => {
    render(<PassageView p={passage}/>)
    expect(screen.getByText(/Source excerpt/).textContent).toContain('fictional/v2/sample')
    cleanup()
  })
  it('keeps the original beta 7 excerpt distinct from a new lookup', () => {
    const result: SearchResult = {outcome:'passages', passages:[passage], reason:'Saved', corpusVersion:'earlier', conflicts:[]}
    const fetch = vi.fn()
    vi.stubGlobal('fetch',fetch)
    try {
      const view = render(<AttachedLiterature result={result} facts={[]}/>)
      fireEvent.click(screen.getByText('View saved excerpt'))
      expect(screen.getByText('Fictional fixture.')).toBeTruthy()
      expect(screen.getByText(/Showing the original saved text/)).toBeTruthy()
      expect(screen.queryByText('Open cited passage')).toBeNull()
      view.rerender(<AttachedLiterature result={{...result,passages:[{...passage,status:'withdrawn'}]}} facts={[]}/>)
      expect(screen.queryByText('View saved excerpt')).toBeNull()
      expect(screen.queryByText('Fictional fixture.')).toBeNull()
      expect(fetch).not.toHaveBeenCalled()
    } finally {
      cleanup()
      vi.unstubAllGlobals()
    }
  })
  it('discards late attached passage replies and refuses substituted text', async () => {
    const first = {...passage, manifestHash:'fixed', text:'Earlier excerpt.'}
    const second = {...first, id:'other', text:'Later excerpt.'}
    const result: SearchResult = {outcome:'passages', passages:[first,second], reason:'Local', corpusVersion:'library', conflicts:[]}
    let complete!: (r:Response) => void
    const slow = new Promise<Response>(resolve => {complete = resolve})
    const reply = (p:Passage) => new Response(JSON.stringify(p), {status:200, headers:{'Content-Type':'application/json'}})
    const fetch = vi.fn().mockReturnValueOnce(slow).mockResolvedValueOnce(reply(second))
      .mockResolvedValueOnce(reply({...first,text:'Substituted text.'}))
    vi.stubGlobal('fetch',fetch)
    try {
      render(<AttachedLiterature result={result} facts={[]}/>)
      const [a,b] = screen.getAllByRole('button', {name:'Open cited passage'})
      fireEvent.click(a)
      fireEvent.click(b)
      expect(await screen.findByText('Later excerpt.')).toBeTruthy()
      await act(async () => { complete(reply(first)); await slow })
      expect(screen.queryByText('Earlier excerpt.')).toBeNull()
      expect(screen.getByText('Later excerpt.')).toBeTruthy()
      fireEvent.click(a)
      expect(await screen.findByRole('alert')).toBeTruthy()
      expect(screen.queryByText('Later excerpt.')).toBeNull()
      expect(screen.queryByText('Substituted text.')).toBeNull()
    } finally {
      cleanup()
      vi.unstubAllGlobals()
    }
  })
  it('opens only the same usable or retired edition from a saved history', () => {
    const saved = {...passage, manifestHash:'training-version'}
    const retired = {...saved,status:'retired'}
    expect(matchesSavedPassage(saved, saved)).toBe(true)
    expect(matchesSavedPassage(retired, retired)).toBe(true)
    expect(matchesSavedPassage(passage, passage)).toBe(false)
    expect(matchesSavedPassage(saved, retired)).toBe(false)
    expect(matchesSavedPassage(retired, saved)).toBe(false)
    for (const change of [{id:'other'}, {text:'Changed'}, {version:'v1'}, {collection:'different'}, {manifestHash:'other'}]) {
      expect(matchesSavedPassage(saved, {...saved, ...change})).toBe(false)
    }
  })
  for(const status of ['withdrawn','retired','unavailable','disputed','earlier history','population not verified']) {
    it('marks '+status+' citations as historical without losing the old quote', () => {
      const result: SearchResult = {
        relation:'supported_context', corpusVersion:'training', outcome:'passages', reason:'Original reason',
        passages:[{...passage,status:status==='disputed'||status==='earlier history'?'active':status}],
        conflicts:status==='disputed'?['Training disagreement']:[],
        claimLinks:[{quote:'Fictional fixture.',passageId:'fictional/v2/sample',factIds:['f1']}],
      }
      render(<AttachedLiterature result={result} facts={[]} earlier={status==='earlier history'}/>)
      expect(screen.getByText('Historical citation only')).toBeTruthy()
      expect(screen.getByText('Fictional fixture.')).toBeTruthy()
      expect(screen.queryByText('Support for specific context')).toBeNull()
      expect(screen.queryByText('Original reason')).toBeNull()
      cleanup()
    })
  }
})

describe('Active search checkpoints', () => {
  const stamp = {corpusVersion:'training', checked:'2026-04-10T23:59:50Z'}
  const visit = {base:'/encounters/fixture',revision:42}
  const result: SearchResult = {
    corpusVersion:stamp.corpusVersion, outcome:'passages', reason:'Fictional',
    passages:[passage], conflicts:[],
  }
  it('matches the exact citation, source version and active excerpt', () => {
    expect(matchesPassage(passage,{...passage})).toBe(true)
    for (const change of [{status:'retired'},{version:'v3'},{text:'Changed'},{manifestHash:'different'}]) {
      expect(matchesPassage(passage,{...passage,...change})).toBe(false)
    }
  })
  it('rejects mismatched scope, collection changes, inaccessible and unchecked results', () => {
    const start = Date.now()
    expect(checkedResult(result,{...stamp,revision:42},start,visit).expires).toBe(start+300000)
    expect(()=>checkedResult(result,stamp,start,visit)).toThrow(/history changed/)
    expect(()=>checkedResult(result,{...stamp,revision:42},start)).toThrow(/history changed/)
    expect(()=>checkedResult(result,{...stamp,revision:41},start,visit)).toThrow(/history changed/)
    expect(()=>checkedResult(result,{...stamp,corpusVersion:'other'},start)).toThrow(/active sources/)
    expect(()=>checkedResult(result,{...stamp,checked:''},start)).toThrow(/active sources/)
    expect(()=>checkedResult({...result,passages:[{...passage,status:'withdrawn'}]},stamp,start)).toThrow(/active sources/)
  })
  it('expires a displayed result at the earlier deadline without repeating the request', () => {
    vi.useFakeTimers()
    try {
      const start = Date.now()
      const license = {kind:'licensed',audience:'clinic',attribution:'Fixture',jurisdiction:'IN',
        until:'2026-07-01',reviewUntil:'2026-04-11',display:true,index:true,model:false,redistribute:false}
      const withLicense = {...result, passages:[{...passage,license}]}
      const checked = checkedResult(withLicense,stamp,start)
      expect(checked.expires).toBe(start+10000)
      const hook = renderHook(()=>useExpired(checked))
      expect(hook.result.current).toBe(false)
      act(()=>{vi.advanceTimersByTime(10000)})
      expect(hook.result.current).toBe(true)
      expect(()=>checkedResult(withLicense, stamp, start)).toThrow(/active sources/)
      hook.unmount()
      for (const change of [{display:false},{index:false},{until:'2026-04-10'},{reviewUntil:'invalid'}]) {
        expect(()=>checkedResult({...result,passages:[{...passage,license:{...license,...change}}]},stamp,Date.now())).toThrow(/active sources/)
      }
    } finally { vi.useRealTimers() }
  })
})

describe('Clinician passage comparison', () => {
  const fact: Fact = {
    id:'f1', sourceType:'patient_answer', quote:'example', concept:'Fictional observation', answerId:'a1',
    status:'explicitly_denied', subject:'self', timeContext:'today', active:true, confirmed:true,
    corrected:false, value:'', units:'',
  }
  const answer: Answer = {id:'a1', kind:'reply', question:'Which example?', text:'No example here.', active:true, createdAt:''}
  const row: FeatureComparison = { passageId:'fictional/v2/sample', quote:'Fictional fixture.', denied:['f1'] }
  const evidence = {
    outcome:'passages', reason:'Test', corpusVersion:'version', conflicts:[] as string[],
    passages:[passage], comparison:[row],
  }
  it('keeps denial, uncertainty, disagreement and missing statements distinct', () => {
    const view=render(<ResearchComparison evidence={evidence} facts={[fact]} answers={[answer]} />)
    try {
      expect(screen.getByText('Explicitly denied')).toBeTruthy()
      expect(screen.queryByText('Reported present')).toBeNull()
      fireEvent.click(screen.getByText('Read answer a1'))
      expect(screen.getByText('No example here.')).toBeTruthy()
      view.rerender(<ResearchComparison evidence={{...evidence,comparison:[{...row,denied:[],uncertain:['f1'],disputed:true}]}}
        facts={[{...fact,status:'uncertain'}]} answers={[answer]} />)
      expect(screen.getByText('Uncertain')).toBeTruthy()
      expect(screen.getByText(/Conflicting accounts/)).toBeTruthy()
      expect(screen.queryByText('Reported present')).toBeNull()
      view.rerender(<ResearchComparison evidence={{...evidence,comparison:[{...row,denied:[]}]}} facts={[fact]} answers={[answer]} />)
      expect(screen.getByText(/No matching current statement/)).toBeTruthy()
      expect(screen.queryByText('Explicitly denied')).toBeNull()
    } finally { cleanup() }
  })
  it('does not render unsupported, substituted or expired chart material', () => {
    const view=render(<ResearchComparison evidence={evidence} facts={[{...fact,status:'reported_present'}]} answers={[answer]} />)
    try {
      expect(screen.getByRole('alert').textContent).toContain('could not be verified')
      for (const invalid of [{...answer,sourceOutdated:true}, {...answer,by:'Carer'}, {...answer,text:'Substituted.'}]) {
        view.rerender(<ResearchComparison evidence={evidence} facts={[fact]} answers={[invalid]} />)
        expect(screen.getByRole('alert').textContent).toContain('could not be verified')
        expect(screen.queryByText(/Fictional observation/)).toBeNull()
      }
      view.rerender(<ResearchComparison evidence={{...evidence,passages:[{...passage,status:'withdrawn'}]}} facts={[fact]} answers={[answer]} />)
      expect(screen.getByRole('alert').textContent).toContain('Source changed')
      expect(screen.queryByText('Explicitly denied')).toBeNull()
      view.rerender(<ResearchComparison evidence={{...evidence,conflicts:['disagreement']}} facts={[fact]} answers={[answer]} />)
      expect(screen.queryByRole('region')).toBeNull()
    } finally { cleanup() }
  })
})
