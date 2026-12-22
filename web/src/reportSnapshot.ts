import type { Report } from './rehearsal'

const reportFields = new Set([
  'format', 'simulation', 'model', 'startedAt', 'generatedAt', 'visits', 'started', 'confirmed',
  'remoteCalls', 'modelCostUSD', 'notice', 'meanSecondsToLastConfirmedUpdate', 'exercise',
  'differenceSecondsPerConfirmedVisit', 'limits',
])
const exerciseFields = new Set([
  'revision', 'department', 'usualSeconds', 'missing', 'assisted', 'startedAt', 'endedAt', 'elapsedSeconds',
])

export function supportedRehearsal(report: Report) {
  return report.format === 'healthctl/rehearsal-1' && report.simulation === true &&
    report.remoteCalls === 0 && report.modelCostUSD === 0 &&
    Object.keys(report).every(key => reportFields.has(key)) &&
    (!report.exercise || Object.keys(report.exercise).every(key => exerciseFields.has(key)))
}

// The server serializes report fields in deterministic order. Only the time of
// generation and a running clock can advance without changing the exercise.
function comparable(report: Report) {
  const exercise = report.exercise
  return JSON.stringify({
    ...report,
    generatedAt: undefined,
    exercise: exercise && !exercise.endedAt ? { ...exercise, elapsedSeconds: undefined } : exercise,
  })
}

export function sameRehearsal(reviewed: Report, latest: Report) {
  return supportedRehearsal(reviewed) && supportedRehearsal(latest) &&
    comparable(reviewed) === comparable(latest)
}
