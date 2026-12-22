// Help the writer check attribution without rewriting their words or
// deciding the subject from a pronoun alone.
export function CarerGuidance({ words }: { words: string }) {
  const firstPerson = /\b(?:i|me|my|mine|myself)\b/i.test(words)
  return (
    <div className="callout carer-guidance" role="note" aria-label="Writing for someone else" id="carer-guidance">
      <strong>Describe the person attending the visit.</strong>
      <p>Use their pronouns, for example “She has a cough.” The app may read “I” or “my” as referring to you.</p>
      <p role="status" aria-live="polite">
        {firstPerson && 'Check who each statement describes before you continue. You can edit your words above.'}
      </p>
    </div>
  )
}
