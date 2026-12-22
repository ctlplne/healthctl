import { render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { ProviderEditor } from './forms'
import { SourceReview } from './report'
import { providerDefaults } from './types'

it('offers scripted practice when a previously saved provider is blocked', () => {
  render(<ProviderEditor
    settings={{ provider: { ...providerDefaults(), kind: 'openai', model: 'fictional' }, allowlist: [], credentialStatus: {}, routing: { state: 'blocked', tasks: [] } }}
    chatgptSelection="" busy={false} run={vi.fn()} onSave={vi.fn()}
  />)
  const options = within(screen.getByLabelText('Provider')).getAllByRole('option')
  expect(options.map((o) => o.textContent)).toEqual(['Synthetic demo'])
  expect(screen.getByText(/blocks model traffic/)).toBeTruthy()
})

it('lists granted tasks without offering plan login for a managed site', () => {
  render(<ProviderEditor
    settings={{ provider: null, allowlist: [], credentialStatus: {}, routing: { state: 'restricted', region: 'fictional-region', tasks: ['probe', 'interview'] } }}
    busy={false} run={vi.fn()} onSave={vi.fn()}
  />)
  expect(screen.queryByRole('option', {name: 'ChatGPT plan'})).toBeNull()
  expect(screen.getByText(/probe, interview/)).toBeTruthy()
})

it('explains dropped details without rendering model text, including on earlier turns', () => {
  const turn = { reason: 'model text', task: 'interview', historyRevision: 1 }
  const {container, rerender} = render(<SourceReview encounter={{turns:[turn]}} />)
  expect(container.textContent).toBe('')
  rerender(<SourceReview encounter={{turns:[{ ...turn, meta: { settings: { rejectedItems: { concept_not_in_source: 1 } } } }, turn]}} />)
  expect(container.textContent).toMatch(/Check the original answers/)
  expect(container.textContent).not.toContain('model text')
})
