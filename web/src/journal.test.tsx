import {cleanup, fireEvent, render, screen} from '@testing-library/react'
import {afterEach, expect, it, vi} from 'vitest'
import {Journal} from './forms'
import type {Settings, EncounterRow} from './types'

afterEach(cleanup)
it.each(['compatible','demo',''])('guards every journal start and saved row during a workspace refresh (%s)',kind=>{
  const action=vi.fn()
  const props={emergency:'Test desk',rows:[{id:'fixture',updatedAt:'2026-12-20T03:00:00Z',concern:'Fictional visit',state:'history_review'} as EncounterRow],
    settings:{provider:{kind}} as Settings,onNew:action,onReport:action,onDemo:action,onOpen:action,onReturn:action,onSettings:action}
  const view=render(<Journal {...props} busy/>)
  const buttons=screen.getAllByRole('button')
  expect(buttons.length).toBeGreaterThanOrEqual(4)
  for(const button of buttons){
    expect(button.hasAttribute('disabled')).toBe(true)
    fireEvent.click(button)
  }
  expect(action).not.toHaveBeenCalled()
  view.rerender(<Journal {...props} busy={false}/>)
  for(const button of screen.getAllByRole('button')) expect(button.hasAttribute('disabled')).toBe(false)
  fireEvent.click(screen.getByRole('button',{name:kind==='compatible'?'Start a return visit':kind?'New encounter':'Try the offline demo'}))
  expect(action).toHaveBeenCalledTimes(1)
})
