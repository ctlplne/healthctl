import { MedicineChoices } from './medicine'
import type { EntryField } from './records'

export type Entry = Record<string, string>

// cleanEntries drops empty entries and empty fields before saving.
export function cleanEntries(entries: Entry[]): Entry[] {
  return entries
    .map((entry) => Object.fromEntries(Object.entries(entry).map(([k, v]) => [k, v.trim()]).filter(([, v]) => v)))
    .filter((entry) => Object.keys(entry).length > 0)
}

// entriesReady reports whether there is at least one entry and every entry
// has its required fields.
export function entriesReady(fields: EntryField[], entries: Entry[]) {
  const clean = cleanEntries(entries)
  return clean.length > 0 && clean.every((entry) => fields.every((f) => !f.required || !!entry[f.id]))
}

// EntryFields gives each entry of a background answer its own fields, for
// example a medicine's name, dose and how often it is taken.
export function EntryFields({
  fields,
  entries,
  hint,
  onChange,
  onOwnWords,
}: {
  fields: EntryField[]
  entries: Entry[]
  hint?: string
  onChange: (entries: Entry[]) => void
  onOwnWords: () => void
}) {
  const medicines = fields.some(f => f.id === 'missed') && fields[0]?.id === 'name'
  const set = (i: number, id: string, value: string) =>
    onChange(entries.map((entry, n) => {
      if (n !== i) return entry
      const next = {...entry, [id]: value}
      if (id === 'name') delete next.selection
      return next
    }))
  return (
    <div className="entry-fields">
      {hint && <p className="status">{hint}</p>}
      {entries.map((entry, i) => (
        <fieldset key={i}>
          <legend>Entry {i + 1}</legend>
          {fields.map((f) => (
            <label key={f.id}>
              {f.label}
              {!f.required && <span className="status"> (optional)</span>}
              <input
                type="text"
                autoComplete="off"
                maxLength={200}
                required={f.required}
                value={entry[f.id] || ''}
                onChange={(ev) => set(i, f.id, ev.target.value)}
              />
            </label>
          ))}
          {medicines && <MedicineChoices key={entry.name} name={entry.name || ''} selection={entry.selection || ''} set={value => set(i,'selection',value)} />}
          {entries.length > 1 && (
            <button type="button" className="text-button" onClick={() => onChange(entries.filter((_, n) => n !== i))}>
              Remove entry {i + 1}
            </button>
          )}
        </fieldset>
      ))}
      <div className="actions">
        <button type="button" className="secondary" disabled={entries.length >= 20} onClick={() => onChange([...entries, {}])}>
          Add another
        </button>
        <button type="button" className="text-button" onClick={onOwnWords}>
          Use my own words instead
        </button>
      </div>
    </div>
  )
}
