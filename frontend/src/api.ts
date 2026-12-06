// SPDX-License-Identifier: AGPL-3.0-or-later

import type {
  Profile,
  ProfileListSummary,
  EngineStatus,
  Flow,
  ConnectionLogEntry,
  ActivityLogEntry,
  CheckReport,
  ProxyConfig,
  ProxyRule,
  LogFilter,
  ReleaseInfo,
  RuleSimulationResult,
  LeakReport,
  ProxyHealthStatus,
} from './types'

interface WailsApp {
  StartupError(): Promise<string>
  ListProfiles(): Promise<ProfileListSummary>
  ActiveProfile(): Promise<Profile>
  SwitchProfile(name: string): Promise<Profile>
  CreateProfile(name: string): Promise<Profile>
  DuplicateProfile(srcName: string, newName: string): Promise<Profile>
  RenameProfile(oldName: string, newName: string): Promise<Profile>
  DeleteProfile(name: string): Promise<Profile>
  ImportProfileJSON(raw: string, makeActive: boolean): Promise<Profile>
  ExportProfileJSON(name: string, includePasswords: boolean): Promise<string>
  SaveProxy(px: ProxyConfig): Promise<Profile>
  DeleteProxy(proxyId: string): Promise<Profile>
  SetDefaultProxy(proxyId: string): Promise<Profile>
  TestProxy(proxyId: string, targetHost: string, targetPort: number): Promise<CheckReport>
  SaveRule(r: ProxyRule): Promise<Profile>
  DeleteRule(ruleId: string): Promise<Profile>
  ToggleRule(ruleId: string, enabled: boolean): Promise<Profile>
  MoveRule(ruleId: string, delta: number): Promise<Profile>
  CloneRule(ruleId: string): Promise<Profile>
  ImportRulesJSON(raw: string): Promise<Profile>
  ExportRulesJSON(ruleIds: string[]): Promise<string>
  SimulateRule(processName: string, host: string, port: number, protocol: string): Promise<RuleSimulationResult>
  CheckLeak(): Promise<LeakReport>
  ProxyHealth(): Promise<ProxyHealthStatus>
  CheckActiveProxyHealth(): Promise<ProxyHealthStatus>
  TrimMemory(): Promise<void>
  StartEngine(): Promise<EngineStatus>
  StopEngine(): Promise<EngineStatus>
  SetEngineEnabled(enabled: boolean): Promise<EngineStatus>
  Status(): Promise<EngineStatus>
  RetryProfileSync(): Promise<EngineStatus>
  UpdateOptions(
    trafficLogging: boolean,
    dnsViaProxy: boolean,
    logEveryConn: boolean,
    autoClearLogs: boolean
  ): Promise<Profile>
  SaveLogFilters(filters: LogFilter[]): Promise<Profile>
  GetFlows(limit: number): Promise<Flow[]>
  ClearClosedFlows(): Promise<number>
  GetConnectionLogs(limit: number): Promise<ConnectionLogEntry[]>
  ClearConnectionLogs(): Promise<void>
  GetActivityLogs(limit: number): Promise<ActivityLogEntry[]>
  ClearActivityLogs(): Promise<void>
  PickProcessExecutable(): Promise<string>
  CheckForUpdates(): Promise<ReleaseInfo>
  InstallUpdate(): Promise<void>
  SetCompactMode(compact: boolean, alwaysOnTop: boolean): Promise<void>
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsApp
      }
    }
    runtime?: {
      EventsOn?: (eventName: string, callback: (...args: unknown[]) => void) => () => void
      BrowserOpenURL?: (url: string) => void
    }
  }
}

function getApp(): WailsApp {
  if (typeof window !== 'undefined' && window.go?.main?.App) {
    return window.go.main.App
  }
  throw new Error('AnyProxy backend is unavailable. Open preview.html for the development preview.')
}

export const api = {
  getApp,

  openExternal(url: string) {
    if (window.runtime?.BrowserOpenURL) window.runtime.BrowserOpenURL(url)
    else window.open(url, '_blank', 'noopener,noreferrer')
  },

  subscribeEvent(topic: string, callback: (...args: unknown[]) => void): () => void {
    if (typeof window !== 'undefined' && window.runtime?.EventsOn) {
      return window.runtime.EventsOn(topic, callback)
    }
    return () => {}
  },
}

