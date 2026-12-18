// SPDX-License-Identifier: AGPL-3.0-or-later
import React, { useEffect, useRef, useState } from 'react'
import { api } from './api'
import { t } from './i18n'
import { normalizeConnectionLog, normalizeFlow } from './lib/normalize-traffic'
import { Sidebar, type Page } from './components/sidebar'
import { CompactView } from './components/compact-view'
import { StatusBar } from './components/status-bar'
import { LeakCheckDialog } from './components/leak-check-dialog'
import { Icon } from './components/icons'
import { ProxiesPage } from './pages/proxies-page'
import { RulesPage } from './pages/rules-page'
import { ConnectionsPage } from './pages/connections-page'
import { ActivityPage } from './pages/activity-page'
import { SettingsPage } from './pages/settings-page'
import { storeManaged } from './types'
import type {
  Profile,
  ProfileListSummary,
  EngineStatus,
  Flow,
  ConnectionLogEntry,
  ActivityLogEntry,
  ProxyConfig,
  ProxyRule,
  ReleaseInfo,
  ProxyHealthStatus,
} from './types'

export default function App() {
  const [page, setPage] = useState<Page>('connections')
  const [compact, setCompact] = useState(false)
  const [alwaysOnTop, setAlwaysOnTop] = useState(false)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)
  const [profile, setProfile] = useState<Profile | null>(null)
  const [profiles, setProfiles] = useState<ProfileListSummary>({ names: [], active: '' })
  const [engine, setEngine] = useState<EngineStatus | null>(null)
  const [flows, setFlows] = useState<Flow[]>([])
  const [connLogs, setConnLogs] = useState<ConnectionLogEntry[]>([])
  const [activityLogs, setActivityLogs] = useState<ActivityLogEntry[]>([])
  const [toasts, setToasts] = useState<{ id: string; type: string; msg: string }[]>([])
  const [releaseInfo, setReleaseInfo] = useState<ReleaseInfo | null>(null)
  const [checkingUpdates, setCheckingUpdates] = useState(false)
  const [installingUpdate, setInstallingUpdate] = useState(false)
  const [updateProgress, setUpdateProgress] = useState<{ done: number; total: number } | null>(null)
  const [updateError, setUpdateError] = useState('')
  const [proxyHealth, setProxyHealth] = useState<ProxyHealthStatus | null>(null)
  const [retryingHealth, setRetryingHealth] = useState(false)
  const [retryingProfile, setRetryingProfile] = useState(false)
  const [showLeakModal, setShowLeakModal] = useState(false)
  const [profileDialog, setProfileDialog] = useState<{
    mode: 'create' | 'duplicate' | 'rename'
    targetName: string
    value: string
  } | null>(null)

  const toast = (msg: string, type: 'info' | 'success' | 'error' = 'info') => {
    const id = Math.random().toString(36).slice(2)
    setToasts((prev) => [...prev, { id, type, msg }])
    setTimeout(() => {
      setToasts((prev) => prev.filter((item) => item.id !== id))
    }, 4000)
  }

  const app = api.getApp()
  const live = useRef({ page, engine, compact })
  live.current = { page, engine, compact }

  const pollLive = async () => {
    if (typeof document !== 'undefined' && document.hidden) return
    const { page: curPage, engine: curEngine, compact: isCompact } = live.current
    const active = curEngine?.state === 'running' || curEngine?.state === 'paused'
    const wantConn = !isCompact && (curPage === 'connections' || curPage === 'rules')
    const wantAct = !isCompact && curPage === 'activity'
    try {
      const [st, fl, cl, al, ph] = await Promise.all([
        app.Status(),
        active ? app.GetFlows(100) : null,
        active && wantConn ? app.GetConnectionLogs(100) : null,
        wantAct ? app.GetActivityLogs(100) : null,
        app.ProxyHealth ? app.ProxyHealth() : null,
      ])
      if (st && (st.state !== curEngine?.state || st.message !== curEngine?.message || st.enabled !== curEngine?.enabled || st.profileApplyPending !== curEngine?.profileApplyPending || st.storeLicense !== curEngine?.storeLicense || st.trialEndsAt !== curEngine?.trialEndsAt)) {
        setEngine(st)
        live.current.engine = st
      }
      if (fl) setFlows(fl.map(normalizeFlow))
      if (cl) setConnLogs(cl.map(normalizeConnectionLog))
      if (al) setActivityLogs(al)
      if (ph) setProxyHealth(ph)
    } catch {}
  }

  const reloadData = async (silent = false): Promise<boolean> => {
    try {
      const p = await app.ActiveProfile()
      setProfile(p)
      const list = await app.ListProfiles()
      setProfiles(list)
      const st = await app.Status()
      setEngine(st)
      live.current.engine = st
      return true
    } catch (e: unknown) {
      const message = e instanceof Error ? e.message : String(e)
      if (silent && message.includes('service is not initialized')) return false
      toast(message, 'error')
      return true
    }
  }

  useEffect(() => {
    let cancelled = false
    let startupTimer: ReturnType<typeof setTimeout>
    const waitForStartup = async () => {
      if (!(await reloadData(true)) && !cancelled) {
        startupTimer = setTimeout(waitForStartup, 150)
      } else if (!cancelled) {
        void pollLive()
        const last = Number(localStorage.getItem('anyproxy.updateCheckedAt') || 0)
        if (live.current.engine && !storeManaged(live.current.engine) && (!last || Date.now() - last >= 24 * 60 * 60 * 1000)) {
          localStorage.setItem('anyproxy.updateCheckedAt', String(Date.now()))
          app.CheckForUpdates().then((res) => {
            if (!cancelled && res.isUpdateAvailable) {
              setReleaseInfo(res)
              toast(`${t.messages.updateAvailable}: v${res.latestVersion}`, 'info')
            }
          }).catch(() => {})
        }
      }
    }
    void waitForStartup()
    let pollTimer: ReturnType<typeof setInterval> | null = setInterval(() => void pollLive(), 1200)
    let hibernateTimer: ReturnType<typeof setTimeout> | null = null

    const enterTrayHibernation = () => {
      if (pollTimer) {
        clearInterval(pollTimer)
        pollTimer = null
      }
      if (!hibernateTimer) {
        hibernateTimer = setTimeout(() => {
          hibernateTimer = null
          setFlows([])
          setConnLogs([])
          setActivityLogs([])
          try {
            void app.TrimMemory?.()
          } catch {}
        }, 3000)
      }
    }

    const wakeFromTrayHibernation = () => {
      if (hibernateTimer) {
        clearTimeout(hibernateTimer)
        hibernateTimer = null
      }
      void pollLive()
      if (!pollTimer) {
        pollTimer = setInterval(() => void pollLive(), 1200)
      }
    }

    const onVis = () => {
      if (document.hidden) enterTrayHibernation()
      else wakeFromTrayHibernation()
    }
    document.addEventListener('visibilitychange', onVis)
    const unsubVis = api.subscribeEvent('ui:visibility', (visible: unknown) => {
      if (visible === false) enterTrayHibernation()
      else wakeFromTrayHibernation()
    })

    const unsubProfile = api.subscribeEvent('profile:changed', (data: unknown) => {
      if (data) {
        const next = data as Profile
        setProfile(next)
        if (next.name) {
          setProfiles((prev) => ({
            names: prev.names.includes(next.name) ? prev.names : [...prev.names, next.name],
            active: next.name,
          }))
        }
      }
    })
    const unsubCompact = api.subscribeEvent('ui:compact', (data: unknown) => {
      setCompact(Boolean(data))
    })
    const unsubMenu = api.subscribeEvent('menu', (data: unknown) => {
      const target = typeof data === 'string' ? data : ''
      if (target === 'settings' || target === 'check-update') {
        void handleExpandFromCompact('settings')
      }
      if (target === 'check-update') {
        void handleCheckUpdates()
      }
    })
    const unsubEngine = api.subscribeEvent('engine:status', (data: unknown) => {
      if (data) {
        const st = data as EngineStatus
        live.current.engine = st
        setEngine(st)
        void pollLive()
      }
    })
    const unsubUpdateProgress = api.subscribeEvent('update:progress', (data: unknown) => {
      if (data && typeof data === 'object') {
        const p = data as { done?: number; total?: number }
        setUpdateProgress({ done: Number(p.done || 0), total: Number(p.total ?? -1) })
      }
    })
    const unsubHealth = api.subscribeEvent('proxy:health', (data: unknown) => {
      if (data && typeof data === 'object') {
        setProxyHealth(data as ProxyHealthStatus)
      }
    })

    return () => {
      cancelled = true
      clearTimeout(startupTimer)
      if (pollTimer) clearInterval(pollTimer)
      if (hibernateTimer) clearTimeout(hibernateTimer)
      document.removeEventListener('visibilitychange', onVis)
      unsubVis()
      unsubProfile()
      unsubCompact()
      unsubMenu()
      unsubEngine()
      unsubUpdateProgress()
      unsubHealth()
    }
  }, [])

  useEffect(() => {
    void pollLive()
  }, [page, compact])

  const handleEnterCompact = async () => {
    setCompact(true)
    try {
      await app.SetCompactMode(true, alwaysOnTop)
    } catch {}
  }

  const handleExpandFromCompact = async (targetPage?: Page) => {
    if (targetPage) setPage(targetPage)
    setCompact(false)
    try {
      await app.SetCompactMode(false, false)
    } catch {}
  }

  const handleCheckUpdates = async () => {
    if (storeManaged(live.current.engine) || checkingUpdates || installingUpdate) return
    setCheckingUpdates(true)
    setUpdateError('')
    toast(t.messages.checkingUpdates, 'info')
    try {
      const res = await app.CheckForUpdates()
      setReleaseInfo(res)
      if (res.error) setUpdateError(res.error)
      toast(
        res.error
          ? res.error
          : res.isUpdateAvailable
            ? `${t.messages.updateAvailable}: v${res.latestVersion}`
            : t.messages.upToDate,
        res.error ? 'error' : 'info'
      )
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : String(e)
      setUpdateError(msg)
      toast(msg, 'error')
    } finally {
      setCheckingUpdates(false)
    }
  }

  const handleInstallUpdate = async () => {
    if (storeManaged(live.current.engine) || installingUpdate) return
    setInstallingUpdate(true)
    setUpdateError('')
    setUpdateProgress(null)
    try {
      await app.InstallUpdate()
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : String(e)
      setUpdateError(msg)
      setInstallingUpdate(false)
      toast(msg, 'error')
    }
  }

  const handleToggleAlwaysOnTop = async () => {
    const next = !alwaysOnTop
    setAlwaysOnTop(next)
    try {
      await app.SetCompactMode(true, next)
    } catch {}
  }

  const handleToggleEngine = async () => {
    try {
      const isRunning = engine?.state === 'running'
      const next = isRunning ? await app.StopEngine() : await app.StartEngine()
      setEngine(next)
      toast(isRunning ? t.messages.engineStopped : t.messages.engineStarted, 'success')
    } catch (e: unknown) {
      toast(e instanceof Error ? e.message : String(e), 'error')
    }
  }

  const handleSetDefaultProxy = async (id: string) => {
    try {
      const updated = await app.SetDefaultProxy(id)
      setProfile(updated)
      toast(t.messages.defaultUpdated, 'success')
    } catch (e: unknown) {
      toast(e instanceof Error ? e.message : String(e), 'error')
    }
  }

  const handleTestProxy = async (px: ProxyConfig, opts?: { silent?: boolean }) => {
    if (!opts?.silent) toast(`${t.messages.testing} ${px.name}...`, 'info')
    try {
      const rep = await app.TestProxy(px.id, 'httpbin.org', 80)
      const success = rep.success ?? rep.ok
      if (!opts?.silent) {
        toast(
          success
            ? `${t.messages.testSuccess}: ${rep.avgMs ?? rep.totalDurationMs} ms`
            : `${t.messages.testFailed}: ${rep.summary}`,
          success ? 'success' : 'error'
        )
      }
      void reloadData()
      return rep
    } catch (e: unknown) {
      if (!opts?.silent) {
        toast(`${t.messages.testError}: ${e instanceof Error ? e.message : String(e)}`, 'error')
      }
    }
  }

  const handleSaveRule = async (r: ProxyRule) => {
    const updated = await app.SaveRule(r)
    setProfile(updated)
    toast(t.messages.ruleSaved, 'success')
  }

  const handleCreateProfile = () => {
    setProfileDialog({ mode: 'create', targetName: '', value: '' })
  }

  const handleSwitchProfile = async (name: string) => {
    try {
      const p = await app.SwitchProfile(name)
      setProfile(p)
      setProfiles((prev) => ({ ...prev, active: name }))
      void reloadData()
    } catch (err: unknown) {
      toast(err instanceof Error ? err.message : String(err), 'error')
    }
  }

  const handleDeleteProfile = async (name: string) => {
    try {
      const p = await app.DeleteProfile(name)
      setProfile(p)
      void reloadData()
      toast(t.messages.profileDeleted, 'info')
    } catch (e: unknown) {
      toast(e instanceof Error ? e.message : String(e), 'error')
    }
  }

  const handleRenameProfile = (oldName: string) => {
    setProfileDialog({
      mode: 'rename',
      targetName: oldName,
      value: oldName,
    })
  }

  const handleProfileDialogSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!profileDialog) return
    const nextName = profileDialog.value.trim()
    if (!nextName) return
    try {
      if (profileDialog.mode === 'create') {
        const p = await app.CreateProfile(nextName)
        setProfile(p)
        toast(t.messages.profileCreated, 'success')
      } else if (profileDialog.mode === 'duplicate') {
        const p = await app.DuplicateProfile(profileDialog.targetName, nextName)
        setProfile(p)
        toast(t.messages.profileDuplicated, 'success')
      } else if (profileDialog.mode === 'rename') {
        if (nextName !== profileDialog.targetName) {
          const p = await app.RenameProfile(profileDialog.targetName, nextName)
          setProfile(p)
          toast(t.messages.profileRenamed, 'success')
        }
      }
      setProfileDialog(null)
      void reloadData()
    } catch (err: unknown) {
      toast(err instanceof Error ? err.message : String(err), 'error')
    }
  }

  const knownApps = Array.from(
    new Set([
      ...flows.map((f) => f.processName),
      ...connLogs.map((l) => l.processName),
    ])
  ).filter(Boolean)

  const pendingProfileAlert = engine?.profileApplyPending && (
    <div className="health-alert-bar" role="alert">
      <span className="health-alert-copy">{t.health.profilePending}</span>
      <button type="button" className="btn sm" disabled={retryingProfile} onClick={async () => {
        setRetryingProfile(true)
        try {
          const st = await app.RetryProfileSync()
          setEngine(st)
          live.current.engine = st
        } catch (err) {
          toast(err instanceof Error ? err.message : String(err), 'error')
        } finally {
          setRetryingProfile(false)
        }
      }}>{t.health.retry}</button>
    </div>
  )

  if (compact) {
    return (
      <>
        <CompactView
          engine={engine}
          profile={profile}
          profiles={profiles.names.length > 0 ? profiles.names : [profile?.name || 'Default']}
          flows={flows}
          alwaysOnTop={alwaysOnTop}
          banner={pendingProfileAlert}
          onToggleEngine={handleToggleEngine}
          onSetDefaultProxy={handleSetDefaultProxy}
          onTestProxy={handleTestProxy}
          onSwitchProfile={handleSwitchProfile}
          onToggleAlwaysOnTop={() => void handleToggleAlwaysOnTop()}
          onExpand={(targetPage) => void handleExpandFromCompact(targetPage)}
        />
        {profileDialog && (
        <div className="dialog-backdrop">
          <div className="dialog-box">
            <form onSubmit={handleProfileDialogSubmit}>
              <div className="dialog-head">
                <h2>
                  {profileDialog.mode === 'create'
                    ? t.nav.newProfile
                    : profileDialog.mode === 'duplicate'
                      ? t.settings.duplicateBtn
                      : t.settings.renameBtn}
                </h2>
              </div>
              <div className="dialog-body">
                <div className="field">
                  <label>
                    {profileDialog.mode === 'create'
                      ? t.messages.profilePrompt
                      : profileDialog.mode === 'duplicate'
                        ? t.settings.duplicatePrompt
                        : t.settings.renamePrompt}
                  </label>
                  <input
                    className="input"
                    value={profileDialog.value}
                    onChange={(e) =>
                      setProfileDialog({ ...profileDialog, value: e.target.value })
                    }
                    autoFocus
                    required
                  />
                </div>
              </div>
              <div className="dialog-foot">
                <button
                  type="button"
                  className="btn"
                  onClick={() => setProfileDialog(null)}
                >
                  {t.actions.cancel}
                </button>
                <button type="submit" className="btn primary">
                  {t.actions.save}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {showLeakModal && (
        <LeakCheckDialog
          onCheckLeak={() => app.CheckLeak()}
          onClose={() => setShowLeakModal(false)}
        />
      )}

      <div className="toasts">
          {toasts.map((item) => (
            <div key={item.id} className={`toast ${item.type}`}>
              <span>{item.msg}</span>
            </div>
          ))}
        </div>
      </>
    )
  }

  return (
    <div className="app">
      <Sidebar
        page={page}
        onNavigate={setPage}
        engine={engine}
        onToggleEngine={handleToggleEngine}
        profiles={profiles}
        onSwitchProfile={handleSwitchProfile}
        onCreateProfile={handleCreateProfile}
        onRenameProfile={handleRenameProfile}
        onDeleteProfile={handleDeleteProfile}
        proxies={profile?.proxies || []}
        defaultProxyId={profile?.defaultProxyId || ''}
        onSetDefaultProxy={handleSetDefaultProxy}
        onTestProxy={handleTestProxy}
        onOpenLeakCheck={() => setShowLeakModal(true)}
        liveFlowCount={flows.filter((f) => f.state === 'open').length}
        rulesCount={profile?.rules?.length || 0}
        collapsed={sidebarCollapsed}
        updateAvailable={Boolean(releaseInfo?.isUpdateAvailable)}
        onToggleCollapsed={() => setSidebarCollapsed((prev) => !prev)}
        onEnterCompact={() => void handleEnterCompact()}
      />

      <main className="main">
        {pendingProfileAlert}
        {proxyHealth?.checked && !proxyHealth.healthy && engine?.state === 'running' && (
          <div className="health-alert-bar" role="alert">
            <Icon name="warn" className="icon sm health-alert-icon" />
            <div className="health-alert-copy">
              <b>{t.health.failClosedTitle}</b>
              <span>
                {t.health.failClosedBody(
                  proxyHealth.proxyName || t.rules.defaultProxy,
                  proxyHealth.proxyAddr || ''
                )}
              </span>
            </div>
            <div className="health-alert-actions">
              {(profile?.proxies || []).filter((p) => p.id !== profile?.defaultProxyId).length > 0 ? (
                <select
                  className="select health-backup-select"
                  aria-label={t.health.switchBackup}
                  value=""
                  onChange={(e) => {
                    if (e.target.value) void handleSetDefaultProxy(e.target.value)
                  }}
                >
                  <option value="">{t.health.switchBackup}</option>
                  {(profile?.proxies || [])
                    .filter((p) => p.id !== profile?.defaultProxyId)
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} ({p.type.toUpperCase()} {p.host}:{p.port})
                      </option>
                    ))}
                </select>
              ) : (
                <button
                  type="button"
                  className="btn sm"
                  onClick={() => setPage('proxies')}
                >
                  {t.health.openProxies}
                </button>
              )}
              <button
                type="button"
                className="btn sm"
                disabled={retryingHealth}
                aria-busy={retryingHealth}
                onClick={async () => {
                  if (!app.CheckActiveProxyHealth || retryingHealth) return
                  setRetryingHealth(true)
                  try {
                    const next = await app.CheckActiveProxyHealth()
                    setProxyHealth(next)
                  } finally {
                    setRetryingHealth(false)
                  }
                }}
              >
                <Icon name="refresh" className="icon xs" />
                {t.health.retry}
              </button>
            </div>
          </div>
        )}

        {page === 'connections' && (
          <ConnectionsPage
            flows={flows}
            logs={connLogs}
            onClearClosed={async () => {
              await app.ClearClosedFlows()
              setFlows([])
            }}
            onClearLogs={async () => {
              await app.ClearConnectionLogs()
              setConnLogs([])
            }}
            onQuickCreateRule={handleSaveRule}
          />
        )}

        {page === 'activity' && (
          <ActivityPage
            logs={activityLogs}
            onClearLogs={async () => {
              await app.ClearActivityLogs()
              setActivityLogs([])
            }}
          />
        )}

        {page === 'proxies' && (
          <ProxiesPage
            showPartners={!!engine && !storeManaged(engine)}
            proxies={profile?.proxies || []}
            defaultProxyId={profile?.defaultProxyId || ''}
            onSaveProxy={async (px, opts) => {
              const updated = await app.SaveProxy(px)
              setProfile(updated)
              if (!opts?.silent) toast(t.messages.proxySaved, 'success')
              const found = px.id
                ? updated.proxies?.find((p) => p.id === px.id)
                : updated.proxies?.[updated.proxies.length - 1]
              return found || px
            }}
            onDeleteProxy={async (id) => {
              try {
                const updated = await app.DeleteProxy(id)
                setProfile(updated)
                toast(t.messages.proxyDeleted, 'info')
              } catch (e: unknown) {
                toast(e instanceof Error ? e.message : String(e), 'error')
              }
            }}
            onSetDefault={handleSetDefaultProxy}
            onTestProxy={handleTestProxy}
          />
        )}

        {page === 'rules' && (
          <RulesPage
            gatewayOnly={engine?.backend === 'macos-store-gateway'}
            rules={profile?.rules || []}
            proxies={profile?.proxies || []}
            defaultProxyId={profile?.defaultProxyId || ''}
            knownApps={knownApps}
            onSetDefaultProxy={handleSetDefaultProxy}
            onSaveRule={handleSaveRule}
            onDeleteRule={async (id) => {
              try {
                const updated = await app.DeleteRule(id)
                setProfile(updated)
                toast(t.messages.ruleDeleted, 'info')
              } catch (e: unknown) {
                toast(e instanceof Error ? e.message : String(e), 'error')
              }
            }}
            onToggleRule={async (id, en) => {
              const updated = await app.ToggleRule(id, en)
              setProfile(updated)
            }}
            onMoveRule={async (id, delta) => {
              const updated = await app.MoveRule(id, delta)
              setProfile(updated)
            }}
            onCloneRule={async (id) => {
              const updated = await app.CloneRule(id)
              setProfile(updated)
              toast(t.messages.ruleCloned, 'success')
            }}
            onPickExecutable={async () => app.PickProcessExecutable()}
            onImportRules={async (raw) => {
              const updated = await app.ImportRulesJSON(raw)
              setProfile(updated)
              toast(t.messages.rulesImported, 'success')
            }}
            onExportRules={async () => {
              const raw = await app.ExportRulesJSON([])
              await navigator.clipboard.writeText(raw)
              toast(t.messages.rulesExported, 'success')
            }}
            onSimulateRule={async (proc, host, port, proto) => app.SimulateRule(proc, host, port, proto)}
          />
        )}

        {page === 'settings' && (
          <SettingsPage
            managedByStore={storeManaged(engine)}
            microsoftStore={engine?.backend === 'windows-store-gateway' ? engine : undefined}
            profile={profile}
            profiles={profiles.names}
            onUpdateOptions={async (tl, dns, lgc, clr) => {
              const updated = await app.UpdateOptions(tl, dns, lgc, clr)
              setProfile(updated)
              toast(t.messages.settingsUpdated, 'success')
            }}
            onCheckUpdates={handleCheckUpdates}
            onInstallUpdate={handleInstallUpdate}
            releaseInfo={releaseInfo}
            checkingUpdates={checkingUpdates}
            installingUpdate={installingUpdate}
            updateProgress={updateProgress}
            updateError={updateError}
            onSwitchProfile={handleSwitchProfile}
            onCreateProfile={handleCreateProfile}
            onDuplicateProfile={(srcName) => {
              setProfileDialog({
                mode: 'duplicate',
                targetName: srcName,
                value: `${srcName} Copy`,
              })
            }}
            onRenameProfile={handleRenameProfile}
            onDeleteProfile={handleDeleteProfile}
            onImportProfile={async (raw) => {
              const p = await app.ImportProfileJSON(raw, true)
              setProfile(p)
              void reloadData()
              toast(t.messages.profileImported, 'success')
            }}
            onExportProfile={async (includePasswords) => {
              if (!profile) return
              const raw = await app.ExportProfileJSON(profile.name, includePasswords)
              await navigator.clipboard.writeText(raw)
              toast(t.messages.profileExported, 'success')
            }}
            onOpenActivityLogs={() => setPage('activity')}
          />
        )}

        <StatusBar
          engine={engine}
          profile={profile}
          connRate={flows.filter((f) => f.state === 'open').length}
        />
      </main>

      {profileDialog && (
        <div className="dialog-backdrop">
          <div className="dialog-box">
            <form onSubmit={handleProfileDialogSubmit}>
              <div className="dialog-head">
                <h2>
                  {profileDialog.mode === 'create'
                    ? t.nav.newProfile
                    : profileDialog.mode === 'duplicate'
                      ? t.settings.duplicateBtn
                      : t.settings.renameBtn}
                </h2>
              </div>
              <div className="dialog-body">
                <div className="field">
                  <label>
                    {profileDialog.mode === 'create'
                      ? t.messages.profilePrompt
                      : profileDialog.mode === 'duplicate'
                        ? t.settings.duplicatePrompt
                        : t.settings.renamePrompt}
                  </label>
                  <input
                    className="input"
                    value={profileDialog.value}
                    onChange={(e) =>
                      setProfileDialog({ ...profileDialog, value: e.target.value })
                    }
                    autoFocus
                    required
                  />
                </div>
              </div>
              <div className="dialog-foot">
                <button
                  type="button"
                  className="btn"
                  onClick={() => setProfileDialog(null)}
                >
                  {t.actions.cancel}
                </button>
                <button type="submit" className="btn primary">
                  {t.actions.save}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {showLeakModal && (
        <LeakCheckDialog
          onCheckLeak={() => app.CheckLeak()}
          onClose={() => setShowLeakModal(false)}
        />
      )}

      <div className="toasts">
        {toasts.map((item) => (
          <div key={item.id} className={`toast ${item.type}`}>
            <span>{item.msg}</span>
          </div>
        ))}
      </div>
    </div>
  )
}
