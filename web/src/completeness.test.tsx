import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { completenessLine, HistoryCompleteness } from './redflags'
import type { Completeness } from './records'

const c: Completeness = {
  version: 'completeness-1',
  expected: 10,
  answered: 6,
  declined: 1,
  notAsked: 3,
  noChecklist: false,
  full: true,
  summary: 'The app covered 6 of the 10 items it expects for this history.',
  sections: [
    { name: 'Details of the concern', expected: 4, answered: 3, declined: 0, notAsked: 1, open: ['Not asked: when it started'] },
    { name: 'Safety questions', expected: 0, answered: 0, declined: 0, notAsked: 0, open: [] },
    { name: 'Background', expected: 6, answered: 3, declined: 1, notAsked: 2, open: ['Asked, not answered: What allergies do you know you have?'] },
  ],
}

describe('history completeness', () => {
  it('shows the app’s summary, each counted section and what is open', () => {
    render(<HistoryCompleteness c={c} />)
    expect(screen.getByRole('heading', { name: 'How complete this history is' })).toBeTruthy()
    expect(screen.getByText(c.summary)).toBeTruthy()
    expect(screen.getByRole('row', { name: /Details of the concern 3 of 4 0 1/ })).toBeTruthy()
    expect(screen.queryByRole('row', { name: /Safety questions/ })).toBeNull()
    expect(screen.getByText('Not asked: when it started')).toBeTruthy()
  })
  it('renders nothing without a count', () => {
    const { container } = render(<HistoryCompleteness />)
    expect(container.textContent).toBe('')
  })
  it('writes the one-line form for the brief', () => {
    expect(completenessLine(c)).toBe('6 of 10 expected items covered · 1 asked, not answered · 3 not asked')
    expect(completenessLine({ ...c, declined: 0, notAsked: 0, noChecklist: true, full: false })).toBe(
      '6 of 10 expected items covered · no checklist for this concern · not a full interview',
    )
  })
})
