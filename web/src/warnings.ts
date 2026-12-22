import type { Warning } from './types'

// Keep the two safety tiers. The non-interrupting language limitation needs
// different wording from an instruction to seek prompt review. Unknown and
// missing levels default to urgent, as in clinical.Warning.DisplayKind.
export function warningKind(w: Pick<Warning, 'rule' | 'level'>) {
  if (w.level !== 'check') return 'urgent'
  return w.rule === 'unread_language' ? 'language' : 'check'
}

export const activeTitle = {
  urgent: 'Active urgent warning',
  check: 'Active warning · get this checked promptly',
  language: 'Language assistance needed',
}

export const promptTitle = {
  urgent: 'Urgent warning',
  check: 'Get this checked promptly',
  language: activeTitle.language,
}

export function noticeTitle(w: Warning) {
  const kind = warningKind(w)
  if (w.active) return activeTitle[kind]
  if (w.fromDiary) return 'Earlier diary notice'
  return kind === 'language' ? 'Earlier language notice' : 'Earlier warning, since corrected'
}

export type WarningGroup = {
  level: ReturnType<typeof warningKind>
  messages: string[]
  quotes: string[]
}

// groupWarnings shows each warning level once. Several urgent phrases in one
// answer used to stack identical banners; one banner now lists every reported
// wording, urgent first. Distinct messages, such as a crisis line, are kept.
export function groupWarnings(warnings: Warning[]): WarningGroup[] {
  const groups: WarningGroup[] = []
  for (const level of ['urgent', 'check', 'language'] as const) {
    const matching = warnings.filter((w) => w.active && warningKind(w) === level)
    if (!matching.length) continue
    groups.push({
      level,
      messages: [...new Set(matching.map((w) => w.message))],
      quotes: [...new Set(matching.map((w) => w.quote))],
    })
  }
  return groups
}

// appSignFacts lists the findings the app recorded itself from urgent words in
// the user's answers, so the review can say where they came from.
export function appSignFacts(warnings: Warning[]): Set<string> {
  return new Set(warnings.filter((w) => w.active && w.rule === 'reported_warning' && w.factId).map((w) => w.factId as string))
}

