import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { byName, editionLabel, Estimate } from './report'
import type { Assessment } from './types'

afterEach(cleanup)

const item = (name: string) => ({ name, explanation: 'This condition can cause a cough.', supporting: [], conflicting: [], limitations: [], vetted: true })
const assessment = (names: string[]) =>
  ({ version: 1, historyRevision: 1, createdAt: '2026-12-01T00:00:00Z', provider: { provider: 'fixture', requestedModel: 'm' }, items: names.map(item), outstanding: [] }) as unknown as Assessment

describe('topics to raise at your visit', () => {
  it('compares full edition fingerprints and keeps the original policy visible', () => {
    const old = 'sha256:' + '1'.repeat(64)
    const installed = old.slice(0, -1) + '2'
    const past = { ...assessment([]), policyVersion: 'previous', contentEdition: old }
    const { container } = render(<Estimate a={past} installed={installed} facts={[]} />)
    expect(container.textContent).toContain('previous · Content 111111111111 · Recorded with different content')
    expect(editionLabel(past, old)).toBe('previous · Content 111111111111')
    expect(editionLabel(past)).toContain('Installed version unverified')
    expect(editionLabel({ policyVersion: 'older' }, installed)).toContain('Original content version unverified')
    expect(editionLabel({ contentEdition: 'x' }, 'x')).toContain('unverified')
  })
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
