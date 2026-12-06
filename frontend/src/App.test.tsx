// SPDX-License-Identifier: AGPL-3.0-or-later
import React from 'react'
import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import App from './App'
import { t } from './i18n'
import { stubApp } from './preview/stub'

afterEach(() => cleanup())

it('retries applying a saved profile without saving the rule again', async () => {
  const engine = await stubApp.Status()
  const status = vi.spyOn(stubApp, 'Status').mockResolvedValue({ ...engine, profileApplyPending: true })
  const retry = vi.spyOn(stubApp, 'RetryProfileSync').mockImplementation(async () => {
    status.mockResolvedValue(engine)
    return engine
  })
  const save = vi.spyOn(stubApp, 'SaveRule')
  try {
    render(<App />)
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain(t.health.profilePending)
    await userEvent.click(within(alert).getByRole('button', { name: t.health.retry }))
    await waitFor(() => expect(screen.queryByText(t.health.profilePending)).toBeNull())
    expect(retry).toHaveBeenCalledTimes(1)
    expect(save).not.toHaveBeenCalled()
  } finally {
    vi.restoreAllMocks()
  }
})

it('renders the pending profile alert inside CompactView below the header', async () => {
  const engine = await stubApp.Status()
  vi.spyOn(stubApp, 'Status').mockResolvedValue({ ...engine, profileApplyPending: true })
  try {
    const { container } = render(<App />)
    await screen.findByRole('alert')
    await userEvent.click(screen.getByTitle(t.nav.compactMode))
    const shell = container.querySelector('.compact-shell')
    expect(shell).not.toBeNull()
    const alert = within(shell as HTMLElement).getByRole('alert')
    expect(alert.previousElementSibling?.classList.contains('compact-top')).toBe(true)
  } finally {
    vi.restoreAllMocks()
  }
})
