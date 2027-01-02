// The shapes the server sends. Times are milliseconds since 1970.

export type CheckState = 'ok' | 'warn' | 'down' | 'stale' | 'off' | 'none'

export interface Check {
  key: string
  label: string
  isp?: string
  host?: string
  state: CheckState
  reason?: string
  ms: number
  spark?: number[]
  at?: number
  since?: number
  sinceMin?: boolean
  month: number
  strip?: number[]
  counts?: Record<string, number>
}

export interface SiteMachines {
  total: number
  online: number
  outdated: number
  away: number
  act: number
  threats: number
  critical: number
}

export interface Site {
  slug: string
  name: string
  state: CheckState
  links: Check[]
  modems?: Check[]
  phones?: Check
  firewall?: Check
  switches?: Check
  wifi?: Check
  other?: Check[]
  machines?: SiteMachines
  month: number
  strip?: number[]
}

export interface Group {
  name: string
  kind: 'domain' | 'shares' | 'apps' | 'other'
  state: CheckState
  checks: Check[]
}

export type Area = 'network' | 'phones' | 'wifi' | 'servers' | 'apps' | 'shares' | 'security' | 'desk' | 'monitoring'

export interface Issue {
  id: string
  severity: 'crit' | 'warn'
  area: Area
  title: string
  detail: string
  site?: string
  since?: number
  sinceMin?: boolean
  to: string
}

export interface FeedEvent {
  at: number
  tone: 'err' | 'warn' | 'ok' | 'info'
  area: Area
  title: string
  to?: string
  count: number
}

export type ThreatState = 'failed' | 'active' | 'working' | 'contained' | 'benign'

export interface Threat {
  id: string
  name: string
  kind?: string
  engines?: string[]
  machine: string
  machineId?: string
  site?: string
  at: number
  open: boolean
  state: ThreatState
  reboot?: boolean
  infected?: boolean
}

export interface ActMachine {
  name: string
  site?: string
  user?: string
  state: ThreatState
  infected?: boolean
  newest: number
  threats: Threat[]
}

export interface ThreatDay {
  date: string
  stopped: number
  act: number
}

export interface SecurityNow {
  configured: boolean
  ok: boolean
  /** False until the source has answered once; the numbers mean nothing before that. */
  known: boolean
  error?: string
  console?: string
  deep: boolean
  act: ActMachine[]
  toClose: number
  found: number
  stopped: number
  newToday: number
  total: number
  online: number
  infected: number
  outdated: number
  away: number
  licUsed: number
  licTotal: number
  critical: number
  criticalMachines: number
  days: ThreatDay[]
  patch: { name: string; critical: number; high: number; machines: number; exploit?: boolean }[]
}

export interface Ticket {
  key: string
  summary: string
  type: string
  status: string
  category: string
  priority: string
  assignee: string
  created: string
  updated: string
  slaBreached: boolean
  slaName?: string
  slaBreachEpoch?: number
  slaActive: boolean
  slaPaused?: boolean
}

export interface DeskNow {
  configured: boolean
  ok: boolean
  /** False until the source has answered once; the numbers mean nothing before that. */
  known: boolean
  error?: string
  baseUrl?: string
  project?: string
  open: number
  unassigned: number
  breached: number
  dueSoon: number
  openedToday: number
  closedToday: number
  closedMonth: number
  targetDay: number
  targetMonth: number
  slaPct: number
  urgent: Ticket[]
}

export interface State {
  now: number
  version: string
  engine: { ok: boolean; error?: string; seenAt?: number; version?: string; url?: string }
  sites: Site[]
  groups: Group[]
  issues: Issue[]
  events: FeedEvent[]
  security: SecurityNow
  desk: DeskNow
}

export interface Machine {
  id: string
  name: string
  site?: string
  user?: string
  os?: string
  osType?: string
  type?: string
  model?: string
  serial?: string
  version?: string
  online: boolean
  upToDate: boolean
  infected: boolean
  threats?: number
  lastSeen?: number
  scannedAt?: number
  reboot?: boolean
  firewall?: boolean
  isolated?: boolean
  localIp?: string
  externalIp?: string
  critical?: number
  high?: number
  recent?: number
}

export type Severity = 'critical' | 'high' | 'medium' | 'low'

export interface VulnApp {
  name: string
  vendor?: string
  critical: number
  high: number
  medium: number
  low: number
  exploit?: boolean
  machines: number
  clears: number
  cves: string[]
}

export interface VulnCVE {
  id: string
  severity: Severity | ''
  score?: string
  app: string
  machines: number
  exploit?: boolean
  published?: number
}

export interface Vulns {
  cves: number
  machines: number
  truncated?: boolean
  severity: { name: Severity; cves: number; machines: number }[]
  apps: VulnApp[]
  list: VulnCVE[]
}

export interface SiteRisk extends SiteMachines {
  slug: string
  name: string
}

export interface Security {
  now: number
  summary: SecurityNow
  threats: Threat[]
  bySite: SiteRisk[]
  repeat: Machine[]
  kinds: { name: string; count: number }[]
  activity: { id: string; kind: string; tone: string; primary: string; createdAt: string; threatId?: string; endpoint?: string }[]
  activityOk: boolean
  vulns: Vulns | null
  vulnBusy: boolean
  errors: string[]
  machinesAt: number
  threatsAt: number
  vulnsAt: number
}

export interface Bucket {
  closed: number
  opened: number
  frtMedianMs: number
  resMedianMs: number
  slaMet: number
  slaBreach: number
}

export interface DeskRow {
  name: string
  bucket: Bucket
  slaPct: number
}

export interface DeskPeriod {
  id: 'today' | 'yesterday' | 'mtd'
  label: string
  bucket: Bucket
  slaPct: number
  byLocation: DeskRow[]
  byTech: DeskRow[]
}

export interface DeskProject {
  key: string
  name: string
  open: number
  unassigned: number
  opened7: number
  closed7: number
  byPriority: { name: string; count: number }[]
  byStatus: { name: string; count: number }[]
  trend: { date: string; created: number; resolved: number }[]
  tickets: Ticket[]
  periods: DeskPeriod[]
  baseline?: Bucket
  targetDay: number
  targetMonth: number
  targetFrtMs: number
  targetResMs: number
  targetSla: number
}

export interface Desk {
  now: number
  summary: DeskNow
  projects: DeskProject[]
  monthDay: number
  monthDays: number
}

export interface Point {
  t: number
  v: number | null
}

export interface Outage {
  key: string
  site: string
  name: string
  label: string
  from: number
  to: number
}

export interface Phone {
  ext: string
  name: string
  model?: string
  ip?: string
  online: boolean
  excluded?: boolean
  sipStatus?: string
}

export interface SitePage {
  now: number
  site: Site
  latency: { name: string; points: Point[] }[]
  outages: Outage[]
  phones: Phone[]
  gateway?: string
  uplinks: { name: string; up: boolean; plugged: boolean; ip?: string; speed?: string }[]
  aps: { name: string; model: string; online: boolean; ignored?: boolean }[]
  switches: { name: string; model?: string; online: boolean; pinged?: boolean }[]
  machines: Machine[]
  threats: Threat[]
  issues: Issue[]
}

export interface LinkReport {
  site: string
  slug: string
  label: string
  isp: string
  up: number
  outages: number
  downMs: number
  longestMs: number
  days: { date: string; up: number; checks: number }[]
}

export interface Report {
  now: number
  days: number
  from: string
  to: string
  sitesUp: number
  links: LinkReport[]
  carriers: { name: string; links: number; up: number; outages: number; downMs: number }[]
  threats: number
  stopped: number
  daily: ThreatDay[]
  security: SecurityNow
  desk?: DeskProject
}
