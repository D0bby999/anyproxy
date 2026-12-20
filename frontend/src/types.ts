// SPDX-License-Identifier: AGPL-3.0-or-later

export type ProxyType = 'socks5' | 'socks4' | 'http' | 'https'
export type RuleProtocol = 'tcp' | 'udp' | 'both'
export type RuleAction = 'proxy' | 'direct' | 'block'
export type EngineState = 'stopped' | 'starting' | 'running' | 'paused' | 'degraded' | 'error'

export interface ProxyConfig {
  id: string
  name: string
  type: ProxyType
  host: string
  port: number
  username?: string
  password?: string
  sendDomainToProxy?: boolean
  description?: string
  latencyMs?: number
  lastChecked?: number
  country?: string
  exitIp?: string
}

export interface ProxyRule {
  id: string
  name: string
  enabled: boolean
  processNames: string
  excludeProcess?: boolean
  targetHosts: string
  targetPorts: string
  protocol: RuleProtocol
  action: RuleAction
  proxyConfigId?: string
  localhostViaProxy?: boolean
}

export interface LogFilter {
  id: string
  name?: string
  enabled?: boolean
  mode: 'include' | 'exclude' | 'INCLUDE' | 'EXCLUDE'
  process?: string
  host?: string
  port?: string
  protocol?: string
  action?: string
}

export interface ReleaseInfo {
  currentVersion: string
  latestVersion: string
  isUpdateAvailable: boolean
  releaseDate?: string
  releaseNotes?: string
  downloadUrl?: string
  sha256?: string
  error?: string
}

export interface Profile {
  id: string
  name: string
  proxies: ProxyConfig[]
  rules: ProxyRule[]
  defaultProxyId: string
  trafficLoggingEnabled: boolean
  dnsViaProxy: boolean
  logEveryConnection: boolean
  autoClearConnectionLogs: boolean
  logFilters?: LogFilter[]
}

export interface ProfileListSummary {
  names: string[]
  active: string
}

export function storeManaged(engine: EngineStatus | null) {
  return engine?.backend === 'macos-store-gateway' || engine?.backend === 'windows-store-gateway'
}

export interface EngineStatus {
  state: EngineState
  enabled: boolean
  backend: string
  storeLicense?: 'full' | 'trial' | 'inactive' | 'unavailable'
  trialEndsAt?: number
  storeId?: string
  extensionInstalled: boolean
  dnsProxyActive?: boolean
  profileApplyPending?: boolean
  activeProxies: number
  activeRules: number
  activeFlows: number
  message?: string
}

export interface Flow {
  id: string
  pid: number
  processName: string
  processPath: string
  protocol: 'TCP' | 'UDP'
  destIP: string
  destPort: number
  resolvedDomain: string
  ruleId: string
  ruleName: string
  action: RuleAction
  proxyId: string
  proxyName: string
  state: 'open' | 'closed'
  bytesIn: number
  bytesOut: number
  startedAt: number
  endedAt?: number
}

export interface ConnectionLogEntry {
  id: string
  timestamp: number
  pid: number
  processName: string
  protocol: 'TCP' | 'UDP'
  destIP: string
  destPort: number
  resolvedDomain: string
  action: RuleAction
  proxyName: string
  ruleName: string
  error?: string
  bytesIn: number
  bytesOut: number
  durationMs: number
}

export interface ActivityLogEntry {
  id: string
  timestamp: number
  level: 'DEBUG' | 'INFO' | 'WARN' | 'ERROR'
  message: string
}

export interface CheckStep {
  name: string
  description: string
  status: 'pending' | 'running' | 'ok' | 'failed'
  durationMs?: number
  detail?: string
}

export interface CheckReport {
  success?: boolean
  avgMs?: number
  ok: boolean
  target: string
  proxyType: string
  steps: CheckStep[]
  summary: string
  resolvedIP?: string
  exitIp?: string
  country?: string
  responseStatus?: string
  totalDurationMs: number
}

export interface RuleSimulationResult {
  matched: boolean
  ruleId?: string
  ruleName?: string
  ruleIndex: number
  action: RuleAction
  proxyId?: string
  proxyName?: string
  proxyAddr?: string
  viaDefault: boolean
  failClosed: boolean
  reason: string
}

export interface LeakCheckItem {
  id: string
  name: string
  status: 'ok' | 'warn' | 'fail'
  detail: string
}

export interface LeakReport {
  overall: 'protected' | 'warning' | 'unprotected'
  exitIp?: string
  country?: string
  proxyName?: string
  proxyType?: string
  checkedAt: string
  items: LeakCheckItem[]
}

export interface ProxyHealthStatus {
  proxyId?: string
  proxyName?: string
  proxyAddr?: string
  healthy: boolean
  checked: boolean
  failClosed: boolean
  latencyMs?: number
  error?: string
  checkedAt?: string
}

export function countryFlag(code?: string): string {
  const c = (code || '').trim().toUpperCase()
  if (!/^[A-Z]{2}$/.test(c)) return ''
  return String.fromCodePoint(...[...c].map((ch) => 0x1f1e6 + ch.charCodeAt(0) - 65))
}

export function formatProxyLocation(country?: string, exitIp?: string): string {
  const c = (country || '').trim().toUpperCase()
  const ip = (exitIp || '').trim()
  if (!c && !ip) return ''
  const flag = countryFlag(c)
  const label = [flag, c].filter(Boolean).join(' ')
  if (label && ip) return `${label} · ${ip}`
  return label || ip
}

