import { expect, it } from 'vitest'
import { matchingEpisodes, type DiaryEntry } from './diary'

const entry: DiaryEntry = {
  id: 'fictional',
  text: 'Café walk · हिन्दी',
  onset: new Date(2025, 0, 2, 23, 59).toISOString(),
  end: new Date(2025, 0, 3, 0, 15).toISOString(),
  recordedAt: new Date(2025, 1, 1).toISOString(),
  approximate: true,
}
const all = { words: '', from: '', through: '' }

it('searches normalized words in episode text without changing the original', () => {
  for (const words of [' CAFE\u0301 ', 'हिन्दी', 'Walk', '']) {
    expect(matchingEpisodes([entry], { ...all, words })).toEqual([entry])
  }
  expect(matchingEpisodes([entry], { ...all, words: 'fictional' })).toEqual([])
  expect(entry.text).toBe('Café walk · हिन्दी')
})

it('filters by inclusive local start day independently of end and recording time', () => {
  expect(matchingEpisodes([entry], { ...all, from:'2025-01-02', through:'2025-01-02' })).toEqual([entry])
  expect(matchingEpisodes([entry], { ...all, from:'2025-01-03' })).toEqual([])
  expect(matchingEpisodes([entry], { ...all, through:'2025-01-01' })).toEqual([])
  expect(matchingEpisodes([entry], { ...all, from:'2025-01-03', through:'2025-01-01' })).toEqual([])
})
