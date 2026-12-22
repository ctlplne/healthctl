import { expect, test } from 'vitest'
import { questionLabel } from './visitPrep'

test('separate checklists remain distinguishable when an answer is reviewed', () => {
  const question = 'In the past month, have you had any of these? Tick all that apply.'
  const source = { key: 'systems:movement', reason: '', rowId: '', documentId: '', reviewId: '', pathway: '' }
  const section = 'Other symptoms · Muscles, joints and skin (6 of 8)'
  expect(questionLabel({ question, questionSource: { ...source, section } })).toBe(section + ' · ' + question)
  expect(questionLabel({ question, questionSource: { ...source, key: 'background', section } })).toBe(question)
  expect(questionLabel({ question })).toBe(question)
})
