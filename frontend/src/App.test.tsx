// SPDX-License-Identifier: AGPL-3.0-or-later
import React from 'react'
import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import App from './App'
import { getLanguage, t } from './i18n'
import { stubApp } from './preview/stub'
import { api } from './api'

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

it('shows the Mac App Store gateway without external updates or partner purchases', async () => {
  localStorage.removeItem('anyproxy.updateCheckedAt')
  const engine = await stubApp.Status()
  vi.spyOn(stubApp, 'Status').mockResolvedValue({ ...engine, backend: 'macos-store-gateway' })
  const check = vi.spyOn(stubApp, 'CheckForUpdates')
  try {
    render(<App />)
    await screen.findByText(t.engine.gatewayOnly)
    await userEvent.click(screen.getByText(t.nav.proxies))
    expect(screen.queryByText(t.proxies.buy)).toBeNull()
    await userEvent.click(screen.getByText(t.nav.settings))
    await screen.findByText(t.settings.macStoreUpdates)
    expect(screen.queryByText(t.settings.openStore)).toBeNull()
    expect(screen.queryByText(t.settings.checkUpdates)).toBeNull()
    expect(check).not.toHaveBeenCalled()
  } finally {
    vi.restoreAllMocks()
  }
})

it('shows the Microsoft trial and opens its listing without checking GitHub', async () => {
  localStorage.removeItem('anyproxy.updateCheckedAt')
  const engine = await stubApp.Status()
  vi.spyOn(stubApp, 'Status').mockResolvedValue({ ...engine, backend: 'windows-store-gateway', storeId: '9TESTAPP0001', storeLicense: 'trial', trialEndsAt: 2000000000 })
  const check = vi.spyOn(stubApp, 'CheckForUpdates')
  const open = vi.spyOn(api, 'openExternal').mockImplementation(() => {})
  try {
    render(<App />)
    await screen.findByText(t.engine.gatewayOnly)
    await userEvent.click(screen.getByText(t.nav.settings))
    await userEvent.click(await screen.findByRole('button', { name: t.settings.openStore }))
    expect(open).toHaveBeenCalledWith('https://apps.microsoft.com/detail/9TESTAPP0001')
    expect(screen.getByText(t.settings.storeUpdates)).toBeTruthy()
    expect(screen.getByText(t.settings.storeTrial(new Date(2000000000000).toLocaleString(getLanguage())))).toBeTruthy()
    expect(screen.queryByText(t.settings.checkUpdates)).toBeNull()
    expect(check).not.toHaveBeenCalled()
  } finally {
    vi.restoreAllMocks()
  }
})

it('explains Windows system proxy limits in both views', async () => {
  const engine = await stubApp.Status()
  vi.spyOn(stubApp, 'Status').mockResolvedValue({ ...engine, backend: 'windows-sysproxy' })
  try {
    const { container } = render(<App />)
    await screen.findByText(t.engine.systemProxyOnly)
    await userEvent.click(screen.getByTitle(t.nav.compactMode))
    const shell = container.querySelector('.compact-shell') as HTMLElement
    expect(within(shell).getByText(t.engine.systemProxyOnly)).toBeTruthy()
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
