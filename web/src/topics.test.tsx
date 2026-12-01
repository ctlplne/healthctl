import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { byName, Estimate } from './report'
import type { Assessment } from './types'

const item = (name: string) => ({ name, explanation: 'This condition can cause a cough.', supporting: [], conflicting: [], limitations: [], vetted: true })
const assessment = (names: string[]) =>
  ({ version: 1, historyRevision: 1, createdAt: '2026-12-01T00:00:00Z', provider: { provider: 'fixture', requestedModel: 'm' }, items: names.map(item), outstanding: [] }) as unknown as Assessment

describe('topics to raise at your visit', () => {
  it('lists topics alphabetically and keeps each original index', () => {
    expect(byName([{ name: 'Pneumonia' }, { name: 'Asthma' }, { name: 'Common cold' }]).map((x) => [x.item.name, x.i])).toEqual([
      ['Asthma', 1],
      ['Common cold', 2],
      ['Pneumonia', 0],
    ])
  })
  it('shows the not-a-diagnosis notice beside the list, with no numbering', () => {
    const { container } = render(<Estimate a={assessment(['Pneumonia', 'Asthma'])} facts={[]} />)
    expect(screen.getByRole('note').textContent).toMatch(/This is not a diagnosis\..*Only a qualified healthcare professional who examines you can diagnose or rule out a condition\./)
    expect(container.querySelector('ol')).toBeNull()
    expect([...container.querySelectorAll('ul.topics h3')].map((h) => h.textContent)).toEqual(['Asthma', 'Pneumonia'])
    expect(container.textContent).not.toMatch(/\d+\s?%|rank|likely to have/i)
  })
})
