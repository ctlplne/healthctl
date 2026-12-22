import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { AnswerLinks, interviewLinks, noLink } from './answerLinks'
import type { Answer, Fact } from './types'

afterEach(cleanup)
const a: Answer = {
  id: 'a1', question: 'What happened?', text: 'Yesterday I saw two fictional changes.',
  kind: 'concern', active: true, createdAt: '2026-08-01T00:00:00Z',
}
const b = { ...a, id: 'a2', kind: 'reply', question: 'When?', text: 'Yesterday' }
const f: Fact = {
  id: 'f1', answerId: a.id, sourceType: 'patient_answer', quote: 'Yesterday',
  concept: 'Change', status: 'uncertain', subject: 'family', timeContext: 'past',
  active: true, confirmed: false, corrected: false, value: '', units: '',
}

it('keeps partial quotes with their actual answer, exposes the rest and supports a keyboard filter', () => {
  const history = { answers: [a, b], facts: [f, { ...f, id: 'f2', quote: 'two' }] }
  const { container } = render(<AnswerLinks history={history} />)
  expect(container.textContent).toContain('1 of 2 without')
  expect(screen.queryByText(a.text)).toBeNull()
  fireEvent.click(screen.getByText('Compare answers with findings'))
  return screen.findByText(a.text).then(() => {
    expect(screen.getByText(/Other details can still be missing/)).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Go to finding f2' }).getAttribute('href')).toBe('#finding-f2')
    expect(screen.getByRole('link', { name: 'Go to answer a2' }).getAttribute('href')).toBe('#answer-a2')
    expect(screen.getAllByText('uncertain · family · past')).toHaveLength(2)
    fireEvent.click(screen.getByRole('checkbox'))
    expect(screen.queryByText(a.text)).toBeNull()
    expect(screen.getByText(noLink)).toBeTruthy()
    expect(screen.getByText(b.text)).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox'))
    expect(screen.getByText(a.text)).toBeTruthy()
  })
})

it('keeps superseded, ambiguous and non-interview answers out of the comparison', () => {
  const answers = [
    a, { ...a, active: false }, { ...b, sourceOutdated: true },
    ...['skipped', 'not_applicable', 'none', 'unknown'].map(disposition => ({ ...b, id: disposition, disposition })),
    ...['screen', 'agenda', 'safety_net', 'witness', 'correction'].map(kind => ({ ...a, id: kind, kind })),
  ]
  expect(interviewLinks({ answers, facts: [f] }).size).toBe(0)
  const { container } = render(<AnswerLinks history={{ answers, facts: [f] }} />)
  expect(container.textContent).toBe('')
})

it('does not reuse inexact, obsolete, mismatched, document or unrelated quotes', () => {
  const facts = [
    { ...f, quote: 'yesterday' }, { ...f, quote: '' }, { ...f, quote: ' ' }, { ...f, sourceOutdated: true },
    { ...f, active: false }, { ...f, answerId: 'a42' }, { ...f, documentId: 'doc' },
    { ...f, sourceType: 'witness_observation' }, { ...f, sourceType: 'report_entry' },
    { ...f, sourceType: undefined }, { ...f, sourceType: 'patient_correction' },
  ]
  expect(interviewLinks({ answers: [a], facts }).get(a.id)?.findings).toEqual([])
})

it('keeps carer attribution on read-only comparisons without correction links', async () => {
  const answer = { ...a, by: 'sister', kind: 'background' }
  const witness = { ...f, id: 'f2', sourceType: 'witness_observation' }
  const history = { answers: [answer], facts: [f, witness] }
  expect(interviewLinks(history).get(a.id)?.findings).toEqual([witness])
  render(<AnswerLinks history={history} readOnly />)
  fireEvent.click(screen.getByText('Compare answers with findings'))
  expect(await screen.findByText(/Answered by the person’s sister/)).toBeTruthy()
  expect(screen.queryByRole('link')).toBeNull()
  expect(screen.queryByRole('checkbox')).toBeNull()
})
