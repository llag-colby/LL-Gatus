// A stand-in for the current dashboard and the SentinelOne console, for
// design work and tests. Site names and addresses are read from the repo's
// config.yaml; every person, computer, ticket and threat is made up.
//
//   node mock.mjs [busy|calm|outage] [port]
//
// The same scenario always produces the same data.

import http from 'node:http'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const scenario = process.argv[2] || 'busy'
const port = Number(process.argv[3] || 8091)
const now = Date.now()
const MIN = 60_000, HOUR = 60 * MIN, DAY = 24 * HOUR

let seed = 20270101
const rnd = () => {
  seed = (seed + 0x6d2b79f5) | 0
  let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}
const int = (a, b) => a + Math.floor(rnd() * (b - a + 1))
const pick = (list) => list[Math.floor(rnd() * list.length)]
const weighted = (pairs) => {
  let n = rnd() * pairs.reduce((s, [, w]) => s + w, 0)
  for (const [v, w] of pairs) if ((n -= w) <= 0) return v
  return pairs[0][0]
}
const iso = (t) => new Date(t).toISOString()
const clean = (s) => s.toLowerCase().replace(/[ /_.,#+&]/g, '-')
const keyOf = (group, name) => `${clean(group)}_${clean(name)}`
const id = () => String(1_900_000_000_000_000_000n + BigInt(int(1, 999_999_999)) * 7919n)

// --- Checks -----------------------------------------------------------------

const config = readFileSync(fileURLToPath(new URL('../../config.yaml', import.meta.url)), 'utf8')
const checks = []
let current = null
for (const line of config.split('\n')) {
  const name = line.match(/^ {2}- name:\s*"?([^"#]+?)"?\s*(#.*)?$/)
  const group = line.match(/^ {4}group:\s*"?([^"#]+?)"?\s*(#.*)?$/)
  const url = line.match(/^ {4}url:\s*"?([^"#]+?)"?\s*(#.*)?$/)
  if (name) checks.push((current = { name: name[1], group: '', url: '' }))
  else if (group && current) current.group = group[1]
  else if (url && current) current.url = url[1]
}
// Rows a person would add from the current dashboard, so the boxes for a store
// without UniFi can be seen filled in.
for (const [name, group, url] of [
  ['Hoover', 'Gateway', 'icmp://10.16.0.1'], ['Hoover', 'Core Switch', 'icmp://10.16.0.2'], ['Hoover', 'Parts Switch', 'icmp://10.16.0.3'],
  ['Florence', 'Modem 1', 'icmp://192.168.100.1'], ['Florence', 'Modem 2', 'icmp://192.168.101.1'], ['Florence', 'Gateway', 'icmp://10.8.0.1'],
]) checks.push({ name, group, url })
for (const c of checks) {
  c.key = keyOf(c.group, c.name)
  c.host = c.url.replace(/^\w+:\/\//, '').replace(/\/$/, '')
  c.base = /^WAN/.test(c.group) ? int(14, 46) : /^https/.test(c.url) ? int(90, 240) : int(1, 4)
  c.step = /^(Phones|Firewall|Wireless)$/.test(c.group) || /SMB|Hyper/.test(c.name) ? 5 * MIN : MIN
}
const at = (name, group) => checks.find((c) => c.name === name && c.group.startsWith(group))

// What is wrong, per scenario: how long ago it began, and the reason.
const faults = new Map()
const fault = (name, group, sinceMin, errors, success = false) => {
  const c = at(name, group)
  if (c) faults.set(c.key, { since: now - sinceMin * MIN, errors, success })
}
if (scenario === 'busy') {
  fault('Prattville', 'WAN 2', 134, ['read icmp: i/o timeout'])
  fault('Cullman', 'Phones', 41, ['3 of 24 phones offline (ext 2214, 2231, 2240)'], true)
  fault('Decatur KIA', 'Wireless', 410, ['1 of 9 access points offline: Detail Bay'], true)
  fault('SMB Shares', 'P:', 2, ['authentication failed for the service account'])
  fault('SMB Shares', 'K:', 5 * 60, ['12% free (warn at 15%)'], true)
  fault('Todd Oue', 'WAN 1', 9 * 24 * 60, ['stale'])
  fault('Decatur KIA', 'WAN 1', 20 * 24 * 60, ['read icmp: i/o timeout'])
}
if (scenario === 'outage') {
  fault('Bessemer', 'WAN 1', 22, ['read icmp: i/o timeout'])
  fault('Bessemer', 'WAN 2', 21, ['read icmp: i/o timeout'])
  fault('Bessemer', 'Phones', 19, ['no phone answered'])
  fault('Bessemer', 'Firewall', 18, ['gateway offline'])
  fault('Todd Oue', 'WAN 1', 64, ['read icmp: i/o timeout'])
  fault('Prattville', 'WAN 2', 134, ['read icmp: i/o timeout'])
  fault('Hoover', 'WAN 1', 7, ['read icmp: i/o timeout'])
  fault('Hoover', 'Parts Switch', 7, ['read icmp: i/o timeout'])
  fault('Florence', 'Gateway', 3, ['read icmp: i/o timeout'])
  fault('Cullman', 'Phones', 41, ['11 of 24 phones offline'], true)
  fault('Domain Controllers', 'DNS HV-DC01', 12, ['read udp: i/o timeout'])
  fault('Hosted Apps', 'DealQ', 6, ['x509: certificate has expired or is not yet valid'])
  fault('SMB Shares', 'P:', 25, ['authentication failed for the service account'])
}

const resultsOf = (c) => {
  const f = faults.get(c.key)
  const end = f?.errors[0] === 'stale' ? f.since : now
  const out = []
  for (let i = 49; i >= 0; i--) {
    const t = end - i * c.step - (now % 30_000)
    const bad = f && f.errors[0] !== 'stale' && t >= f.since
    const r = { hostname: c.host, duration: Math.round(c.base * (0.9 + rnd() * 0.25) * 1e6), success: true, timestamp: iso(t) }
    if (rnd() < 0.02) r.duration *= 3
    if (bad) Object.assign(r, { errors: f.errors, success: f.success })
    out.push(r)
  }
  return out
}

const flaky = new Set(['Prattville', 'Todd Oue', 'Tuscumbia', 'Bessemer'])
for (const c of checks) {
  c.results = resultsOf(c)
  // Past outages, oldest first, plus the one under way.
  c.outages = []
  const isWan = /^WAN/.test(c.group)
  const many = isWan ? (flaky.has(c.name) && /2|^WAN 1$/.test(c.group) ? int(3, 6) : weighted([[0, 6], [1, 3], [2, 1]])) : weighted([[0, 9], [1, 1]])
  for (let i = 0; i < many; i++) {
    const from = now - int(2, 29 * 24) * HOUR - int(0, 59) * MIN
    c.outages.push([from, from + int(3, weighted([[18, 6], [95, 3], [420, 1]])) * MIN])
  }
  c.outages.sort((a, b) => a[0] - b[0])
  const f = faults.get(c.key)
  if (f && !f.success && f.errors[0] !== 'stale') c.outages.push([f.since, null])
}
if (scenario === 'busy') {
  const c = at('Hoover', 'WAN 1')
  c?.outages.push([now - 9 * HOUR, now - 9 * HOUR + 11 * MIN])
  const d = at('Florence', 'WAN 2')
  d?.outages.push([now - 27 * HOUR, now - 27 * HOUR + 64 * MIN])
}
const downAt = (c, t) => c.outages.some(([a, b]) => t >= a && t < (b ?? Infinity))

const eventsOf = (c) => [
  { type: 'START', timestamp: iso(now - 60 * DAY) },
  ...c.outages.flatMap(([a, b]) => [
    { type: 'UNHEALTHY', timestamp: iso(a) },
    ...(b ? [{ type: 'HEALTHY', timestamp: iso(b) }] : []),
  ]),
]

const uptimeSeries = (c) => {
  const out = { timestamps: [], values: [], executions: [] }
  for (let t = now - 30 * DAY; t < now; t += HOUR) {
    let good = 0
    const n = HOUR / c.step
    for (let i = 0; i < n; i++) if (!downAt(c, t + i * c.step)) good++
    out.timestamps.push(Math.floor(t / HOUR) * HOUR)
    out.values.push(good / n)
    out.executions.push(n)
  }
  return { key: c.key, range: '30d', resolution: 'hourly', ...out }
}

const latency = (c) => {
  const timestamps = [], values = []
  let drift = 0
  for (let t = now - DAY; t < now; t += 2 * MIN) {
    drift = drift * 0.97 + (rnd() - 0.5) * 2
    const busy = Math.max(0, Math.sin(((new Date(t).getHours() - 7) / 12) * Math.PI)) * c.base * 0.25
    timestamps.push(t)
    values.push(downAt(c, t) ? null : Math.max(1, Math.round(c.base + drift + busy + (rnd() < 0.012 ? c.base * 2.2 * rnd() : 0))))
  }
  return { timestamps, values }
}

// --- People and phones ----------------------------------------------------------

const first = 'Avery Blake Casey Devin Ellis Finley Gray Harper Indy Jules Kendall Logan Morgan Noel Oakley Parker Quinn Reese Sage Tatum Uma Val Wren Yael Zion Ari Bailey Cameron Dakota Emery'.split(' ')
const last = 'Abbott Barnes Calder Dunn Easton Fields Grant Hale Irving Jensen Keller Lowe Mercer Nash Osborne Pruitt Quarles Rhodes Sutton Tate Underhill Vance Walsh Yates Zeller Ashby Boone Crane Dalton Everly'.split(' ')
const person = () => `${pick(first)} ${pick(last)}`
const phoneCount = { 'Ivory Tower': 46, 'Muscle Shoals': 58, Cullman: 24, Prattville: 52, Bessemer: 49, Hoover: 61 }
const phones = {}
for (const c of checks.filter((x) => x.group === 'Phones')) {
  const total = phoneCount[c.name] || int(18, 40)
  const offline = faults.get(c.key) ? Number(faults.get(c.key).errors[0].match(/^(\d+)/)?.[1] || total) : 0
  phones[c.key] = {
    updatedAt: iso(now - 90_000), status: offline ? 'degraded' : 'ok', counts: {},
    phones: Array.from({ length: total }, (_, i) => ({
      ext: String(2200 + i * 3), name: rnd() < 0.2 ? pick(['Parts Counter', 'Service Lane', 'Showroom', 'Body Shop', 'Front Desk', 'Detail']) + ' ' + (i + 1) : person(),
      did: '', department: '', email: '', ip: `10.${20 + checks.indexOf(c)}.4.${10 + i}`, mac: '', model: pick(['Yealink T46U', 'Yealink T54W', 'Yealink T33G']),
      firmware: '', sipStatus: i < offline ? 'Unregistered' : 'Registered', online: i >= offline, excluded: i === total - 1 && total > 40, source: 'demo',
    })),
  }
}

const switchNames = ['MDF Core', 'Service', 'Parts', 'Showroom', 'Body Shop', 'Offices', 'Warehouse']
const roster = (c) => switchNames.slice(0, { 'Ivory Tower': 7, Alabaster: 3, Bessemer: 4 }[c.name] ?? 2)
  .map((name) => ({ name, model: pick(['USW Pro Max 24', 'USW Pro 48', 'USW Lite 16']), switch: true, state: scenario !== 'calm' && c.name === 'Alabaster' && name === 'Parts' ? 'OFFLINE' : 'ONLINE' }))
const unifi = {}
for (const c of checks.filter((x) => x.group === 'Firewall')) {
  const wans = checks.filter((x) => x.name === c.name && /^WAN/.test(x.group))
  unifi[c.key] = {
    updatedAt: iso(now - 80_000), kind: 'firewall', status: 'ok', site: c.name,
    counts: { wansUp: wans.filter((w) => !faults.get(w.key)).length, wansTotal: wans.length, wansExpected: wans.length },
    detail: {
      gateway: { name: c.name, model: pick(['UDM Pro Max', 'UDM SE', 'UXG Enterprise']), version: '4.2.8', state: 'ONLINE' },
      devices: roster(c),
      wans: wans.map((w) => ({ id: w.group.split(' (')[0], up: c.name === 'Decatur KIA' || !faults.get(w.key), plugged: true, ip: w.host.replace(/\d+$/, (n) => String(Number(n) + 1)), speedType: 'GbE' })),
    },
  }
}
const apNames = ['Showroom East', 'Showroom West', 'Service Lane', 'Parts', 'Detail Bay', 'Offices', 'Body Shop', 'Lot North', 'Lot South', 'Conference', 'Lobby', 'Upstairs', 'Warehouse']
for (const c of checks.filter((x) => x.group === 'Wireless')) {
  const n = c.name === 'Ivory Tower' ? 13 : 9
  const bad = faults.get(c.key)
  const aps = apNames.slice(0, n).map((name) => ({ name, model: pick(['U7 Pro', 'U6 Enterprise', 'U6 LR']), state: bad && name === 'Detail Bay' ? 'OFFLINE' : 'ONLINE' }))
  const online = aps.filter((a) => a.state === 'ONLINE').length
  unifi[c.key] = {
    updatedAt: iso(now - 80_000), kind: 'wireless', status: bad ? 'degraded' : 'ok', site: c.name,
    counts: { apsOnline: online, apsTotal: n, apsCountedOnline: online, apsCountedTotal: n, apsIgnored: 0, clients: int(60, 180), guests: int(4, 30), txRetryPct: 7.4 },
    detail: { aps },
  }
}
const TB = 1024 ** 4
const shareSize = { 'L:': [18 * TB, 6.4 * TB], 'K:': [10 * TB, 1.2 * TB], 'P:': [24 * TB, 11.8 * TB] }
const smb = {}
for (const c of checks.filter((x) => x.name === 'SMB Shares')) {
  const [total, free] = scenario === 'calm' ? [10 * TB, 4 * TB] : shareSize[c.group] || [10 * TB, 4 * TB]
  smb[c.key] = { updatedAt: iso(now - 60_000), status: 'ok', drive: c.group, path: `\\\\files\\${c.group[0].toLowerCase()}`, counts: { freePct: Math.round((free / total) * 100) }, detail: { totalBytes: total, availBytes: free } }
}

// --- Computers -------------------------------------------------------------------

const prefix = {
  'Muscle Shoals': ['LLMS', 168], 'Ivory Tower': ['LLIT', 74], Prattville: ['LLPV', 118], Bessemer: ['LLBE', 124], Florence: ['LLFL', 61],
  Hoover: ['LLHO', 139], Tuscumbia: ['LLTU', 38], Alabaster: ['LLAL', 82], Cullman: ['LLCU', 57], 'Decatur GMC': ['LLDG', 29],
  'Alabaster Body Shop': ['LLAB', 14], 'Decatur KIA': ['LLDK', 33], 'Todd Oue': ['LLTO', 4],
}
const depts = ['SVC', 'PRTS', 'SLS', 'FIN', 'BDC', 'OFC', 'BODY', 'MGR']
const machines = []
const fillSites = Object.keys(prefix).filter((n) => checks.some((c) => c.name === n))
for (const site of fillSites) {
  const [pre, total] = prefix[site]
  const wans = checks.filter((c) => c.name === site && /^WAN/.test(c.group))
  for (let i = 1; i <= total; i++) {
    const laptop = rnd() < 0.27, server = i <= (total > 100 ? 2 : total > 50 ? 1 : 0)
    const mac = !server && rnd() < 0.015
    const seen = weighted([[int(0, 20) * MIN, 88], [int(1, 60) * HOUR, 7], [int(8, 60) * DAY, calmer(4)]])
    const away = seen > HOUR
    const dept = pick(depts)
    machines.push({
      id: id(), site, computerName: server ? `${pre}-SRV${String(i).padStart(2, '0')}` : `${pre}-${dept}-${laptop ? 'LAP' : 'WKS'}${i}`,
      lastLoggedInUserName: server ? 'administrator' : person().toLowerCase().replace(' ', '.').replace(/^(\w)\w+\./, '$1'),
      osName: server ? pick(['Windows Server 2022 Standard', 'Windows Server 2019 Standard']) : mac ? 'macOS Sequoia 15.5' : weighted([['Windows 11 Pro', 74], ['Windows 10 Pro', 24], ['Windows 11 Pro for Workstations', 2]]),
      osType: mac ? 'macos' : 'windows', machineType: server ? 'server' : laptop ? 'laptop' : 'desktop',
      modelName: server ? 'Dell Inc. - PowerEdge R650' : mac ? 'Apple - Mac15,12' : pick(['Dell Inc. - OptiPlex 7010', 'Dell Inc. - Latitude 5540', 'HP - ProDesk 400 G9', 'LENOVO - ThinkCentre M70q', 'Dell Inc. - OptiPlex 3080']),
      serialNumber: Math.floor(rnd() * 36 ** 7).toString(36).toUpperCase().padStart(7, '0'),
      agentVersion: '', isActive: !away, isUpToDate: true, isDecommissioned: false, isUninstalled: false, infected: false, activeThreats: 0,
      lastActiveDate: iso(now - seen), scanFinishedAt: iso(now - int(1, 20) * DAY), userActionsNeeded: rnd() < 0.03 ? ['reboot_needed'] : [],
      firewallEnabled: rnd() > 0.04, networkStatus: 'connected',
      lastIpToMgmt: `10.${10 + fillSites.indexOf(site)}.${int(1, 4)}.${int(10, 250)}`,
      externalIp: laptop && rnd() < 0.3 ? `73.${int(2, 250)}.${int(2, 250)}.${int(2, 250)}` : (pick(wans)?.host ?? '').replace(/\d+$/, (n) => String(Math.min(254, Number(n) + 1))),
    })
  }
}
function calmer(w) { return scenario === 'calm' ? 0.4 : w }
for (const m of machines) {
  m.isUpToDate = rnd() > (scenario === 'calm' ? 0.01 : 0.085)
  m.agentVersion = m.isUpToDate ? '24.2.3.471' : pick(['23.4.6.347', '24.1.5.277', '23.3.3.264'])
}

// --- Threats -----------------------------------------------------------------------

const kinds = [
  ['PUA', 34, ['OneLaunch.exe', 'WaveBrowser.exe', 'PDFPower.exe', 'ShiftSetup.exe', 'DriverSupport.exe']],
  ['Malware', 26, ['invoice_2291.pdf.exe', 'setup_x64.exe', 'update-installer.exe', '9f2c1a7be0d84c6fa1b3e5d79c02468bace13579']],
  ['Trojan', 14, ['chrome_update.js', 'AdobeReaderPatch.exe', 'b3e5d79c02468bace13579f2c1a7be0d84c6fa10.exe']],
  ['Hacktool', 8, ['KMSAuto Net.exe', 'keygen.exe']],
  ['Infostealer', 6, ['captcha-verify.hta', 'browser-data.dll']],
  ['Ransomware', 2, ['readme_restore.exe']],
  ['Phishing', 8, ['Payment Remittance.html', 'voicemail_0412.html']],
]
const engines = ['On-Write Static AI', 'SentinelOne Cloud', 'Behavioral AI', 'On-Write Static AI - Suspicious', 'Application Control']
const repeaters = Array.from({ length: 6 }, () => pick(machines))
const threats = []
const threat = (m, when, over = {}) => {
  const [kind, , names] = weighted(kinds.map((k) => [k, k[1]]))
  const t = {
    id: id(),
    threatInfo: {
      threatName: pick(names), classification: kind, analystVerdict: 'undefined', incidentStatus: 'resolved', mitigationStatus: 'mitigated',
      confidenceLevel: 'malicious', engines: [pick(engines)], createdAt: iso(when), identifiedAt: iso(when - 2000), rebootRequired: false, ...over,
    },
    mitigationStatus: [{ action: 'kill', status: 'success' }, { action: 'quarantine', status: over.failed ? 'failed' : 'success' }],
    agentRealtimeInfo: { agentId: m.id, agentComputerName: m.computerName, agentOsName: m.osName, agentInfected: !!over.infected },
  }
  delete t.threatInfo.failed
  delete t.threatInfo.infected
  if (over.infected) { m.infected = true; m.activeThreats++ }
  threats.push(t)
  return t
}
const perDay = scenario === 'calm' ? 1.2 : 4.3
for (let d = 29; d >= 0; d--) {
  const burst = d === 11 && scenario !== 'calm' ? 9 : 0
  const n = Math.round(perDay * (0.3 + rnd() * 1.4)) + burst
  for (let i = 0; i < n; i++) {
    const open = d < 12 && rnd() < 0.55
    threat(rnd() < 0.25 ? pick(repeaters) : pick(machines), now - d * DAY - int(1, 20) * HOUR, {
      incidentStatus: open ? 'unresolved' : 'resolved',
      ...(rnd() < 0.18 ? { analystVerdict: 'false_positive', mitigationStatus: 'marked_as_benign' } : {}),
    })
  }
}
if (scenario !== 'calm') {
  const a = machines.find((m) => m.site === 'Hoover' && m.computerName.includes('SLS')) || machines[0]
  const b = machines.find((m) => m.site === 'Muscle Shoals' && m.computerName.includes('SVC')) || machines[1]
  const c = machines.find((m) => m.site === 'Prattville' && m.computerName.includes('FIN')) || machines[2]
  threat(a, now - 52 * MIN, { threatName: 'chrome_update.js', classification: 'Trojan', incidentStatus: 'unresolved', mitigationStatus: 'not_mitigated', infected: true })
  threat(a, now - 49 * MIN, { threatName: 'browser-data.dll', classification: 'Infostealer', incidentStatus: 'unresolved', mitigationStatus: 'not_mitigated', infected: true })
  threat(b, now - 19 * HOUR, { threatName: 'KMSAuto Net.exe', classification: 'Hacktool', incidentStatus: 'unresolved', mitigationStatus: 'not_mitigated', failed: true })
  threat(c, now - 3 * DAY, { threatName: 'captcha-verify.hta', classification: 'Infostealer', incidentStatus: 'in_progress', mitigationStatus: 'not_mitigated' })
}
threats.sort((x, y) => Date.parse(y.threatInfo.createdAt) - Date.parse(x.threatInfo.createdAt))

const benign = (t) => t.threatInfo.mitigationStatus === 'marked_as_benign'
const open = threats.filter((t) => t.threatInfo.incidentStatus !== 'resolved')
const act = open.filter((t) => !benign(t) && t.threatInfo.mitigationStatus !== 'mitigated')
const activity = threats.slice(0, 24).flatMap((t) => {
  const when = Date.parse(t.threatInfo.createdAt), m = t.agentRealtimeInfo.agentComputerName
  const found = { id: id(), kind: 'detected', tone: 'bad', primary: 'Threat detected', createdAt: iso(when), threatId: t.id, endpoint: m }
  const done = { id: id(), kind: 'mitigated', tone: 'good', primary: 'Threat mitigated', createdAt: iso(when + 9000), threatId: t.id, endpoint: m }
  return t.threatInfo.mitigationStatus === 'not_mitigated' ? [found] : [done, found]
}).sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt))

const s1 = () => ({
  configured: true, ok: true, ready: true, baseUrl: 'https://console.example.net', console: 'console.example.net', updatedAt: iso(Date.now()),
  threats: { total: 812, notResolved: open.length, newToday: threats.filter((t) => Date.parse(t.threatInfo.createdAt) > now - DAY).length, newThisWeek: threats.filter((t) => Date.parse(t.threatInfo.createdAt) > now - 7 * DAY).length },
  queue: { needsAction: act.length, awaitingClose: open.length - act.length, inProgress: 1, failedMitigation: 1 },
  agents: {
    total: machines.length, online: machines.filter((m) => m.isActive).length, offline: machines.filter((m) => !m.isActive).length,
    infected: machines.filter((m) => m.infected).length, outOfDate: machines.filter((m) => !m.isUpToDate).length,
    activeLicenses: machines.length, totalLicenses: 1000,
  },
  trend: [], activity: { available: true, items: activity },
  open: open.map((t) => ({
    id: t.id, name: t.threatInfo.threatName, classification: t.threatInfo.classification, verdict: t.threatInfo.analystVerdict, status: t.threatInfo.incidentStatus,
    mitigation: t.threatInfo.mitigationStatus, engines: t.threatInfo.engines, endpoint: t.agentRealtimeInfo.agentComputerName, os: t.agentRealtimeInfo.agentOsName,
    agentInfected: t.agentRealtimeInfo.agentInfected, createdAt: t.threatInfo.createdAt, rebootRequired: false,
    failedActions: t.mitigationStatus.some((a) => a.status === 'failed'), failedMitigations: t.mitigationStatus.filter((a) => a.status === 'failed').map((a) => `${a.action}/failed`),
  })),
})

// --- Vulnerabilities ------------------------------------------------------------------

const software = [
  ['Google Chrome', 'Google', 11, 0.34], ['Adobe Acrobat Reader DC', 'Adobe', 9, 0.41], ['Mozilla Firefox', 'Mozilla', 8, 0.08], ['7-Zip', 'Igor Pavlov', 3, 0.22],
  ['Microsoft Edge', 'Microsoft', 9, 0.16], ['Zoom Workplace', 'Zoom', 5, 0.12], ['Java 8 Update 381', 'Oracle', 7, 0.1], ['Notepad++', 'Don Ho', 3, 0.06],
  ['Microsoft 365 Apps', 'Microsoft', 8, 0.05], ['VLC media player', 'VideoLAN', 3, 0.05], ['Dell SupportAssist', 'Dell', 3, 0.19], ['WinRAR', 'win.rar GmbH', 2, 0.04],
  ['TeamViewer', 'TeamViewer', 3, 0.03], ['PuTTY', 'Simon Tatham', 1, 0.02], ['.NET Runtime 6', 'Microsoft', 4, 0.13], ['FileZilla', 'Tim Kosse', 1, 0.01],
]
const vulnRows = []
for (const [name, vendor, count, share] of software) {
  const affected = machines.filter(() => rnd() < share * (scenario === 'calm' ? 0.2 : 1))
  for (let i = 0; i < count; i++) {
    const severity = weighted([['CRITICAL', 2], ['HIGH', 5], ['MEDIUM', 4], ['LOW', 1]])
    const score = { CRITICAL: 9 + rnd(), HIGH: 7 + rnd() * 1.9, MEDIUM: 4 + rnd() * 2.9, LOW: 2 + rnd() }[severity].toFixed(1)
    const cve = `CVE-${pick([2025, 2026, 2026])}-${int(1000, 59999)}`
    const published = iso(now - int(6, 300) * DAY)
    const exploit = severity !== 'LOW' && rnd() < 0.14 ? 'High' : 'Unproven'
    for (const m of affected.filter(() => rnd() < 0.8)) vulnRows.push({ cveId: cve, severity, nvdBaseScore: score, applicationName: name, applicationVendor: vendor, endpointName: m.computerName, publishedDate: published, exploitCodeMaturity: exploit, status: 'Detected' })
  }
}

// --- Service desk ---------------------------------------------------------------------

const techs = ['Avery Nash', 'Blake Rhodes', 'Casey Hale', 'Devin Tate', 'Ellis Crane', 'Finley Boone', 'Gray Sutton', 'Harper Vance']
const asks = ['Printer in parts will not print', 'New hire setup, service advisor', 'Cannot sign in to DMS', 'Phone has no dial tone', 'Shared mailbox access', 'Monitor flickering at F&I desk', 'VPN drops every few minutes', 'Scanner not saving to S drive', 'Password reset', 'Wi-Fi slow in showroom', 'Replace dock at BDC desk 4', 'Outlook keeps asking for password', 'Terminated user, disable accounts', 'Add user to sales group', 'Key machine offline', 'Camera at lot entrance is black', 'Label printer jammed', 'Teams calls have no sound', 'Laptop will not charge', 'Software install request: PDF editor']
const count = (list, f) => Object.entries(list.reduce((m, x) => ((m[f(x)] = (m[f(x)] || 0) + 1), m), {})).map(([name, n]) => ({ name, count: n })).sort((a, b) => b.count - a.count)
const makeIssues = (key, n, sla) => Array.from({ length: n }, (_, i) => {
  const created = now - int(0, sla ? 14 : 90) * DAY - int(1, 600) * MIN
  const breached = sla && scenario !== 'calm' && rnd() < 0.09
  const paused = sla && !breached && rnd() < 0.35
  const due = breached ? now - int(1, 50) * HOUR : now + (rnd() < 0.07 ? int(8, 110) * MIN : int(3, 60) * HOUR)
  return {
    key: `${key}-${(sla ? 8412 : 604) - i}`, summary: sla ? pick(asks) : pick(['Replace core switch stack', 'Camera refresh', 'Move DMS reports to new server', 'Phone tree rewrite', 'Badge system upgrade', 'Document the backup plan', 'Retire old file server', 'Showroom display rollout']),
    type: sla ? pick(['Incident', 'Service request', 'Service request']) : 'Task', status: paused ? 'Waiting for customer' : weighted([['Waiting for support', 7], ['In Progress', 2], ['Pending', 1]]),
    category: 'indeterminate', priority: weighted([['Medium', 12], ['High', 4], ['Low', 3], ['Highest', 1]]), assignee: rnd() < 0.12 ? '' : pick(techs),
    created: iso(created), updated: iso(created + rnd() * (now - created)), slaBreached: breached, slaName: sla ? 'Time to resolution' : '', slaBreachEpoch: sla ? due : 0, slaActive: sla && !paused, slaPaused: paused,
  }
})
const day = (t) => new Date(t).toLocaleDateString('en-CA', { timeZone: 'America/Chicago' })
const trend = (base) => Array.from({ length: 30 }, (_, i) => {
  const t = now - (29 - i) * DAY, weekend = [0, 6].includes(new Date(t).getDay())
  const created = Math.round(base * (weekend ? 0.12 : 0.75 + rnd() * 0.5))
  return { date: day(t), created, resolved: Math.max(0, Math.round(created * (0.85 + rnd() * 0.3))) }
})
const project = (key, name, n, sla, base) => {
  const issues = makeIssues(key, n, sla), t = trend(base)
  return {
    key, name, totalOpen: n, unassigned: issues.filter((i) => !i.assignee).length, createdToday: Math.round(base * 0.6), resolvedToday: Math.round(base * 0.55),
    createdLast7d: t.slice(-7).reduce((s, d) => s + d.created, 0), resolvedLast7d: t.slice(-7).reduce((s, d) => s + d.resolved, 0),
    slaBreached: sla ? issues.filter((i) => i.slaBreached).length : -1, byPriority: count(issues, (i) => i.priority), byStatus: count(issues, (i) => i.status), trend: t, issues,
  }
}
const jira = { configured: true, ok: true, updatedAt: iso(now), baseUrl: 'https://jira.example.net', projects: [project('LLSM', 'Service Desk', scenario === 'calm' ? 41 : 96, true, 46), project('LLIP', 'IT Projects', 22, false, 1.6)] }

const bucket = (closed, slow = 1) => {
  const breach = Math.round(closed * 0.07 * slow)
  return { closed, opened: Math.round(closed * (0.9 + rnd() * 0.2)), frtMedianMs: Math.round((6 + rnd() * 20) * slow) * MIN, frtAvgMs: 0, resMedianMs: Math.round((70 + rnd() * 140) * slow) * MIN, resAvgMs: 0, slaMet: closed - breach, slaBreach: breach, measured: closed }
}
const rows = (names, total) => names.map((name, i) => { const b = bucket(Math.max(1, Math.round((total / names.length) * (1.7 - (1.4 * i) / names.length))), 0.5 + rnd() * 1.6); return { name, bucket: b, slaPct: Math.round((100 * b.slaMet) / (b.slaMet + b.slaBreach)) } })
const period = (pid, label, n) => { const b = bucket(n); return { id: pid, label, bucket: b, slaPct: Math.round((100 * b.slaMet) / (b.slaMet + b.slaBreach)), byLocation: rows(fillSites.slice(0, 11), n), byTech: rows(techs, n) } }
const daily = {
  configured: true, ok: true, monthDay: 19, monthDays: 31,
  projects: [
    { key: 'LLSM', name: 'Service Desk', periods: [period('today', 'Today', 25), period('yesterday', 'Yesterday', 44), period('mtd', 'Month to date', 598)], targets: { closedPerDay: 45, closedMonth: 950, frtMs: 15 * MIN, resMs: 240 * MIN, slaPct: 90, source: 'baseline' }, baseline: bucket(930) },
    { key: 'LLIP', name: 'IT Projects', periods: [period('today', 'Today', 1), period('yesterday', 'Yesterday', 2), period('mtd', 'Month to date', 19)], targets: {}, baseline: bucket(22) },
  ],
}

// --- Server ------------------------------------------------------------------------------

const json = (res, body, status = 200) => { res.writeHead(status, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(body)) }
const statuses = () => checks.map(({ name, group, key, results }) => ({ name, group, key, results }))
const stream = (res, body, status, interval) => {
  res.writeHead(status, { 'Content-Type': 'text/event-stream' })
  const send = () => res.write(`data: ${JSON.stringify(body())}\n\n`)
  send()
  const t = setInterval(send, interval), beat = setInterval(() => res.write(': heartbeat\n\n'), 20_000)
  res.on('close', () => { clearInterval(t); clearInterval(beat) })
}
// A new round of results each minute, like the real thing.
const tick = setInterval(() => {
  for (const c of checks) {
    const f = faults.get(c.key)
    if (f?.errors[0] === 'stale' || Date.now() - Date.parse(c.results.at(-1).timestamp) < c.step) continue
    c.results = [...c.results.slice(1), { hostname: c.host, duration: Math.round(c.base * (0.9 + rnd() * 0.25) * 1e6), success: f ? f.success : true, errors: f?.errors, timestamp: iso(Date.now()) }]
  }
}, 5000)
tick.unref()

const page = (list, url) => {
  const from = Number(url.searchParams.get('cursor') || 0), size = Number(url.searchParams.get('limit'))
  const next = from + size < list.length ? String(from + size) : null
  return { data: list.slice(from, from + size), pagination: { nextCursor: next, totalItems: list.length } }
}
const allowed = { agents: ['limit', 'cursor'], risks: ['limit', 'cursor'], threats: ['limit', 'cursor', 'sortBy', 'sortOrder', 'createdAt__gte'] }

http.createServer((req, res) => {
  const url = new URL(req.url, 'http://x'), p = decodeURIComponent(url.pathname)
  if (req.method !== 'GET') return json(res, { error: 'read only' }, 405)
  if (p.startsWith('/web/api/v2.1/')) {
    if (!/^ApiToken .+/.test(req.headers.authorization || '')) return json(res, { errors: [{ code: 4010010 }] }, 401)
    const list = p.split('/').at(-1)
    for (const k of url.searchParams.keys()) if (!allowed[list]?.includes(k)) return json(res, { errors: [{ detail: `unknown ${k}` }] }, 400)
    if (list === 'agents') return json(res, page(machines, url))
    if (list === 'threats') return json(res, page(threats, url))
    if (list === 'risks') return json(res, page(vulnRows, url))
    return json(res, {}, 404)
  }
  const api = p.replace(/^\/api\/v1/, '')
  if (api === '/live') return stream(res, () => ({ endpoints: statuses(), suites: [] }), 404, 5000)
  if (api === '/s1/live') return stream(res, s1, 200, 15_000)
  if (api === '/jira/live') return stream(res, () => jira, 200, 30_000)
  if (api === '/endpoints/statuses') return json(res, statuses())
  if (api === '/s1/metrics') return json(res, s1())
  if (api === '/jira/metrics') return json(res, jira)
  if (api === '/jira/daily') return json(res, daily)
  if (api === '/monitoring') return json(res, { paused: [], disabled: [] })
  if (api === '/unifi') return json(res, unifi)
  if (api === '/smb') return json(res, smb)
  if (api === '/version') return json(res, { version: 'demo' })
  const phone = api.match(/^\/phones\/(.+)$/)
  if (phone) return phones[phone[1]] ? json(res, phones[phone[1]]) : json(res, {}, 404)
  const ep = api.match(/^\/endpoints\/([^/]+)\/(.+)$/)
  const c = ep && checks.find((x) => x.key === ep[1])
  if (c && ep[2] === 'statuses') return json(res, { name: c.name, group: c.group, key: c.key, results: c.results.slice(-1), events: eventsOf(c) })
  if (c && ep[2] === 'uptime-series') return json(res, uptimeSeries(c))
  if (c && ep[2].startsWith('response-times/')) return json(res, latency(c))
  json(res, { error: 'not found' }, 404)
}).listen(port, '127.0.0.1', () => console.log(`demo data (${scenario}) on http://127.0.0.1:${port}: ${checks.length} checks, ${machines.length} computers, ${threats.length} threats, ${vulnRows.length} vulnerability rows`))
