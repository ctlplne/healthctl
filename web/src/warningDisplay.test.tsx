import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ReportBody, UrgencyReminder } from './report'
import { QueueWarnings } from './clinic'
import type { Encounter, Warning } from './types'
import { BriefBody, type Brief } from './handoff'

afterEach(cleanup)
const urgent: Warning = {
  id: 'legacy', message: 'Emergency message', quote: 'Private phrase', active: true,
  createdAt: '2026-12-10T00:00:00Z', answerId: 'a1',
}
const check: Warning = { ...urgent, id: 'check', level: 'check', message: 'Prompt message' }
const language: Warning = { ...check, id: 'language', rule: 'unread_language', message: 'Translation message' }
const previous: Warning = { ...urgent, id: 'old', active: false, message: 'Old message' }

describe('warning display', () => {
  it('keeps historical warnings but retires older specialist topics even on a matching revision', () => {
    const assessment = { version: 1, historyRevision: 2, items: [{ name: 'Fictional topic' }] }
    const warnings = [urgent]
    const shared = { warnings, notice: 'Fictional notice.', updatedAt: urgent.createdAt,
      historyRevision: 2, scopeReason: 'History only for this case.' }
    const b = { ...shared, assessment } as Brief
    const e = { ...shared, provider: { kind: 'demo' }, createdAt: urgent.createdAt, age: 10, answers: [], facts: [],
      assessments: [assessment] } as unknown as Encounter
    const { rerender } = render(<BriefBody b={b} e={e} name="Fictional visit" />)
    expect(screen.getByText('No current topics are available.')).toBeTruthy()
    expect(screen.getByText(urgent.message)).toBeTruthy()
    expect(screen.queryByText(/Fictional topic/)).toBeNull()
    rerender(<ReportBody e={e} name="Fictional visit" />)
    expect(screen.getByText(/Any earlier topics are outdated/)).toBeTruthy()
    expect(screen.getByText(urgent.message)).toBeTruthy()
    expect(screen.queryByText(/Fictional topic/)).toBeNull()
  })

  it('keeps a language-only encounter out of the urgent category, even with a past emergency', () => {
    render(<UrgencyReminder warnings={[previous, language]} />)
    expect(screen.getByRole('complementary', { name: 'Language assistance needed' }).textContent).toContain(language.message)
    expect(screen.queryByText(/urgent|promptly|Old message/i)).toBeNull()
  })

  it('orders groups by action and retains different messages in a single group', () => {
    render(<UrgencyReminder warnings={[language, check, urgent, { ...urgent, message: 'Second message' }, urgent]} />)
    const groups = screen.getAllByRole('complementary')
    expect(groups.map(g => g.getAttribute('aria-label'))).toEqual([
      'Active urgent warning', 'Active warning · get this checked promptly', 'Language assistance needed',
    ])
    expect(groups.map(g => [...g.querySelectorAll('p')].map(p => p.textContent))).toEqual([
      [urgent.message, 'Second message'], [check.message], [language.message],
    ])
  })

  it('keeps earlier non-diary messages in the clinician brief with their own date and state', () => {
    const warnings = [previous, { ...language, id: 'prior-language', active: false }, check]
    const b = { warnings, notice: 'Fictional notice.', updatedAt: check.createdAt, historyRevision: 2 } as Brief
    render(<BriefBody b={b} e={{ warnings } as Encounter} name="Fictional visit" />)
    expect(screen.getByText('Old message').closest('aside')?.textContent).toContain('Earlier warning, since corrected')
    expect(screen.getByText(language.message).closest('aside')?.textContent).toContain('Earlier language notice')
    expect(screen.getByText(check.message).closest('aside')?.textContent).toContain('Active warning · get this checked promptly')
    expect(screen.queryByText(/urgent|private phrase/i)).toBeNull()
  })

  it('only counts active emergencies as urgent in the clinic queue without exposing text', () => {
    const { container, rerender } = render(<QueueWarnings warnings={[previous, check, language]} />)
    expect(container.textContent).toBe('1 prompt check · 1 language notice · 1 earlier warning')
    rerender(<QueueWarnings warnings={[previous, urgent, { ...previous, fromDiary: true }, check, language, urgent]} />)
    expect(container.textContent).toBe('2 urgent warnings · 1 prompt check · 1 language notice · 1 earlier warning · 1 earlier diary notice')
    rerender(<QueueWarnings warnings={[]} />)
    expect(container.textContent).toBe('None shown')
  })
})
