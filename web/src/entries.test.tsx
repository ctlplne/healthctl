import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { cleanEntries, entriesReady, EntryFields } from './entries'

const fields = [
  { id: 'name', label: 'Name', required: true },
  { id: 'dose', label: 'Dose', required: false },
]

describe('structured entries', () => {
  it('drops empty entries and fields, and needs the required field', () => {
    expect(cleanEntries([{ name: ' Aspirin ', dose: ' ' }, {}])).toEqual([{ name: 'Aspirin' }])
    expect(entriesReady(fields, [{ name: 'Aspirin' }, {}])).toBe(true)
    expect(entriesReady(fields, [{ dose: '75 mg' }])).toBe(false)
    expect(entriesReady(fields, [{}])).toBe(false)
  })
  it('shows a labelled field for each part of each entry', () => {
    const onChange = vi.fn()
    render(<EntryFields fields={fields} entries={[{ name: 'Aspirin' }, {}]} onChange={onChange} onOwnWords={() => {}} />)
    expect(screen.getAllByRole('group').map((g) => g.textContent?.slice(0, 7))).toEqual(['Entry 1', 'Entry 2'])
    expect(screen.getAllByLabelText('Name')).toHaveLength(2)
    fireEvent.change(screen.getAllByLabelText(/Dose/)[0], { target: { value: '75 mg' } })
    expect(onChange).toHaveBeenCalledWith([{ name: 'Aspirin', dose: '75 mg' }, {}])
    fireEvent.click(screen.getByRole('button', { name: 'Add another' }))
    expect(onChange).toHaveBeenLastCalledWith([{ name: 'Aspirin' }, {}, {}])
    fireEvent.click(screen.getByRole('button', { name: 'Remove entry 2' }))
    expect(onChange).toHaveBeenLastCalledWith([{ name: 'Aspirin' }])
  })
})
