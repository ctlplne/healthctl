import type { Encounter, Fact, Provider } from './types'
export type ReportRow = {
  region?: { x: number; y: number; width: number; height: number; pageWidth: number; pageHeight: number }
  id: string
  original: string
  excerpt?: string
  locator: string
  name: string
  value: string
  units: string
  referenceRange: string
  flag: string
  collectionDate: string
  issueDate: string
  subject: string
  note: string
  uncertain: boolean
}
export type DocumentSource = {
  priorEncounter?: string
  priorRevision?: number
  medicationLabel?: boolean
  id: string
  title: string
  kind: string
  belongsTo: 'self' | 'other' | 'unknown'
  purpose: string
  priority: string
  issueDate: string
  rows: ReportRow[]
}
export type ReportReview = {
  id: string
  documentId: string
  rowId: string
  row: ReportRow
  active: boolean
  withdrawn: boolean
  historyRevision: number
  factId: string
  approvedFor?: Provider
}
export type Outcome = {
  id: string
  date: string
  source: 'documented' | 'patient_reported' | 'symptom_change'
  text: string
  documentId?: string
  assessmentVersion: number
  createdAt: string
}
export type EntryField = { id: string; label: string; required: boolean }
export type QuestionsSource = {
  key?: string
  entryLabel?: string
  answerHint?: string
  // The part of the history an app question belongs to, with its position.
  section?: string
  // The user can tick several choices; the last choice is "none of these".
  multiple?: boolean
  // Each entry of the answer has these separate fields.
  fields?: EntryField[]
  documentId: string
  rowId: string
  reviewId: string
  reason: string
  pathway: string
  topic?: string
  // The model's own note about a question it proposed, shown only as a labeled suggestion.
  modelNote?: string
}
export type Gap = { pathway: string; element: string; note: string }
// A count of what the app expects for a history against what it has. It is
// not a measure of clinical quality.
export type CompletenessSection = { name: string; expected: number; answered: number; declined: number; notAsked: number; open: string[] }
export type Completeness = {
  version: string
  expected: number
  answered: number
  declined: number
  notAsked: number
  sections: CompletenessSection[]
  noChecklist: boolean
  full: boolean
  summary: string
}
export type RedFlagQuestion = { key: string; pathway: string; question: string }
export type Region = {
  locale: string
  units: string
  emergency: string
  careDestination: string
}
export type Origin = {
  category?: string
  reconciliationStatus?: string
  encounterId: string
  factId: string
  historyRevision: number
  date: string
  note: string
  sourceType: string
  documentId?: string
  rowId?: string
}
export type Summary = {
  historyRevision: number
  confirmedAt: string
  factIds: string[]
  answerIds: string[]
  gaps?: Gap[]
  unansweredRedFlags?: RedFlagQuestion[]
}
export function latestReview(e: Encounter, docId: string, rowId: string) {
  return (e.reportReviews || [])
    .filter((r) => r.documentId === docId && r.rowId === rowId)
    .at(-1)
}
export function factSource(f: Fact) {
  if (f.sourceType === 'witness_observation') return 'Witness observation'
  if (f.origin) return 'Reconciled from earlier history'
  if (f.sourceType === 'report_entry') return 'Reviewed report entry'
  if (f.sourceType === 'patient_correction') return 'Your correction'
  return 'Your account'
}
export function rowText(row: ReportRow) {
  return [
    row.name,
    row.value,
    row.units,
    row.referenceRange && 'Reference ' + row.referenceRange,
    row.flag && 'Flag ' + row.flag,
    row.collectionDate && 'Collected ' + row.collectionDate,
    row.issueDate && 'Issued ' + row.issueDate,
    row.note,
  ]
    .filter(Boolean)
    .join(' · ')
}
