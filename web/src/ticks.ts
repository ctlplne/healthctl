// A tick-box question stores its answer as the ticked choices joined by ", ",
// in the order the app lists them. The last choice is "none of these": it
// clears the others, and ticking anything else clears it.

export function ticked(answer: string, choices: string[]): string[] {
  const parts = answer.split(', ')
  return parts.every((p) => choices.includes(p)) ? parts : []
}

export function toggleTick(answer: string, choice: string, choices: string[]): string {
  const none = choices[choices.length - 1]
  const current = ticked(answer, choices)
  if (choice === none) return current.includes(none) ? '' : none
  const next = current.includes(choice)
    ? current.filter((c) => c !== choice)
    : [...current.filter((c) => c !== none), choice]
  return choices.filter((c) => next.includes(c)).join(', ')
}
