import { promptTitle, warningKind } from './warnings'

export type ScreenResult = {
  level: 'emergency' | 'check'
  quote: string
  message: string
  policyVersion: string
  rule?: string
  languageQuote?: string
}

// ScreenAlert shows the application's warning for words that were just saved
// or dictated. The wording comes from the server's safety policy.
export function ScreenAlert({ warning }: { warning: ScreenResult }) {
  return (
    <div className={'callout screen-alert ' + warning.level} role="alert">
      <strong>{warningKind(warning) === 'urgent' ? 'Seek emergency care now' : promptTitle[warningKind(warning)]}</strong>
      <p>{warning.message}</p>
      <small>Matched words “{warning.quote}” · policy {warning.policyVersion}</small>
      {warning.languageQuote && warning.rule !== 'unread_language' &&
        <p>Some words could not be checked, including “{warning.languageQuote}”.</p>}
    </div>
  )
}
