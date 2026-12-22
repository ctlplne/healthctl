import { describe, expect, it } from 'vitest'
import { sameRehearsal } from './reportSnapshot'

const report = {
  format: 'healthctl/rehearsal-1', simulation: true, remoteCalls: 0, modelCostUSD: 0,
  generatedAt: '2026-01-02T12:10:03Z', startedAt: '2026-01-02T12:00:00Z',
  visits: 1, started: 1, confirmed: 0,
  exercise: { revision: 1, elapsedSeconds: 5, department: 'general', missing: [], usualSeconds: 0, assisted: false },
}

describe('fictional report snapshots', () => {
  it('preserves the reviewed time while an exercise is running', () => {
    const fresh = { ...report, generatedAt: '2026-01-02T12:10:13Z', exercise: { ...report.exercise, elapsedSeconds: 15 } }
    expect(sameRehearsal(report, fresh)).toBe(true)
    expect(report.exercise.elapsedSeconds).toBe(5)
    expect(sameRehearsal({ ...report, exercise: undefined }, { ...fresh, exercise: undefined })).toBe(true)
  })

  it('requires a new preview for changed counts, settings, scope or completed measurements', () => {
    for (const delta of [{ visits: 2 }, { confirmed: 1 }, { simulation: false }, { modelCostUSD: 1 },
      { startedAt: report.generatedAt }, { exercise: { ...report.exercise, revision: 2 } },
      { exercise: { ...report.exercise, assisted: true } }]) {
      expect(sameRehearsal(report, { ...report, ...delta })).toBe(false)
    }
    const done = { ...report.exercise, endedAt: report.generatedAt }
    expect(sameRehearsal({ ...report, exercise: done }, { ...report, exercise: { ...done, elapsedSeconds: 8 } })).toBe(false)
    for (const unreviewed of [{ ...report, name: 'Example' }, { ...report, exercise: { ...report.exercise, operator: 'Example' } }]) {
      expect(sameRehearsal(unreviewed, unreviewed)).toBe(false)
    }
    const unsupported = { ...report, simulation: false }
    expect(sameRehearsal(unsupported, unsupported)).toBe(false)
  })
})
