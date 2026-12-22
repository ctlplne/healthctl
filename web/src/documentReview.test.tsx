import { afterEach, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { compareLines, DocumentComparison, type ClinicalDraft } from './documentReview'

afterEach(cleanup)

const note = { text: 'Fictional review', origin: 'clinician', ref: 'author' }
const reading = { text: 'Recorded value', origin: 'measurement', ref: '1' }
const earlier: ClinicalDraft = {
  id: 'd1', kind: 'referral', template: 'development-2', note: note.text,
  author: 'Example', created: '2026-01-01T00:00:00Z', revision: 7, history: 4,
  measurementRevision: 1, labRevision: 0, simulation: true, approved: false,
  outdated: false, lines: [note, reading],
}

it('keeps repeated entries separate and treats a different source as a replacement', () => {
  const rows = compareLines([note, note, reading], [note, { ...note, text:'Edited' }, { ...reading, ref:'2' }])
  expect(rows.map(r => r.status)).toEqual(['Unchanged', 'Changed', 'Removed', 'Added'])
  expect(rows[1].left?.text).toBe(note.text)
  expect(rows[1].right?.text).toBe('Edited')
  expect(compareLines([note], [{ ...note, origin:'answer' }]).map(r => r.status)).toEqual(['Removed','Added'])
})

it('refuses to compare unrelated versions or expose their words', () => {
  render(<DocumentComparison previous={earlier} current={{...earlier, id:'d3',previous:'d2'}} />)
  expect(screen.getByRole('alert').textContent).toContain('could not be matched')
  expect(screen.queryByText(/Fictional review/)).toBeNull()
})

it('distinguishes approval without wording changes from a new edit', () => {
  render(<DocumentComparison previous={earlier} current={{...earlier, id:'d2', previous:'d1', approved:true}} />)
  expect(screen.getByText(/references match/)).toBeTruthy()
})
