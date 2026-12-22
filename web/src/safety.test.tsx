import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { InstallationSafety } from './safety'
import { api } from './api'

vi.mock('./api', () => ({ api: vi.fn() }))

const desktop = {
  desktopArchive: true,
  recoveryKit: {confirmed:false, needsRecheck:false},
  backup: {recorded:false, state:'missing'},
}

afterEach(() => {
  cleanup()
  vi.resetAllMocks()
})

it('gives launcher steps without a checkout and reads a new backup on demand', async () => {
  vi.mocked(api).mockResolvedValueOnce(desktop).mockResolvedValueOnce({
    ...desktop, backup:{recorded:true, lastSuccess:'2026-12-21T01:20:00Z', ageSeconds:2, state:'current'},
  })
  render(<InstallationSafety />)
  expect(await screen.findByText('Back up workspace')).toBeTruthy()
  expect(screen.getByText(/No successful backup/)).toBeTruthy()
  expect(screen.queryByText(/python3|Docker|fingerprint/)).toBeNull()
  fireEvent.click(screen.getByText('Recheck backup status'))
  expect(await screen.findByText(/Last backup recorded/)).toBeTruthy()
  expect(screen.queryByText(/No successful backup|over 72 hours/)).toBeNull()
  expect(api).toHaveBeenCalledTimes(2)
})

it('retains the source recovery kit controls and handles missing successful dates', async () => {
  vi.mocked(api).mockResolvedValueOnce({
    recoveryKit: {confirmed:false, needsRecheck:false, command:'python3 scripts/recovery_kit.py'},
    backup: {recorded:true},
  })
  render(<InstallationSafety />)
  expect(await screen.findByText(/No successful backup/)).toBeTruthy()
  expect(screen.queryByText(/Infinity/)).toBeNull()
  expect(screen.getByLabelText('Recovery kit fingerprint')).toBeTruthy()
  expect(screen.getByText('python3 scripts/recovery_kit.py')).toBeTruthy()
})

it('announces an unavailable status and retries without implying a valid snapshot', async () => {
  vi.mocked(api).mockRejectedValueOnce(Error('private-raw-detail')).mockResolvedValueOnce({
    ...desktop, backup:{recorded:true, state:'clock', lastSuccess:'2090-01-01T00:00:00Z'},
  })
  render(<InstallationSafety />)
  expect((await screen.findByRole('alert')).textContent).toContain('Could not check')
  expect(screen.queryByText(/private-raw-detail/)).toBeNull()
  fireEvent.click(screen.getByText('Retry backup check'))
  expect((await screen.findByRole('alert')).textContent).toContain('inconsistent')
  expect(screen.queryByText(/Last backup recorded/)).toBeNull()
})

it('cannot suppress the freshness reminder by changing the browser date', async () => {
  vi.mocked(api).mockResolvedValueOnce({
    recoveryKit: {confirmed:true,needsRecheck:false},
    backup: {recorded:true,lastSuccess:'2090-01-01T00:00:00Z',ageSeconds:360000,state:'overdue'},
  })
  render(<InstallationSafety />)
  expect(await screen.findByText(/over 72 hours/)).toBeTruthy()
})
