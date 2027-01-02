import { brief, bytes, carrier, num, sinceText } from './format'
import { state } from './live'
import type { Check, CheckState, Group, Site, State } from './types'

// One box on the board: one thing that can break, filled with its state.
export interface Box {
  key: string
  label: string
  value: string
  host?: string
  state: CheckState | 'unset'
  /** The whole story, for the pointer. */
  note: string
  /** Where to add the missing address. */
  add?: string
}

export const isBad = (c?: { state: string }) => !!c && (c.state === 'down' || c.state === 'warn' || c.state === 'stale')
const rank: Record<string, number> = { unset: 0, none: 0, off: 0, ok: 1, stale: 2, warn: 3, down: 4 }
export const worst = (list: { state: string }[]) => list.reduce<CheckState>((w, c) => (rank[c.state] > rank[w] ? (c.state as CheckState) : w), 'none')

/** The current dashboard, where checks are added and changed. */
export const oldUrl = (path = '') => (state.value?.engine.url || `http://${location.hostname}:8080`) + path

/** What to say for the states that read the same on everything. */
function common(c: Check, now: number): string {
  const since = c.since ? ` ${brief(now - c.since)}` : ''
  return ({ down: `Down${since}`, stale: 'No news', off: 'Paused', none: 'Waiting' } as Record<string, string>)[c.state] ?? ''
}
function note(name: string, c: Check, now: number): string {
  const since = sinceText(c, now)
  if (c.state === 'stale' && !c.reason?.startsWith('Cannot')) return `${name}: nothing reported for ${since}`
  return `${name}: ${c.reason ? `${c.reason}${since ? `, for ${since}` : ''}` : c.state === 'off' ? 'paused' : 'working'}`
}
const box = (label: string, c: Check, now: number, fine: string): Box =>
  ({ key: c.key, label, value: common(c, now) || fine, host: c.host, state: c.state, note: note(label, c, now) })

const ms = (c: Check) => (c.ms >= 0 ? `${c.ms} ms` : 'Up')
/** Access points are judged without the ones set to be ignored. */
export const apCounts = (c?: Check) => {
  const n = c?.counts ?? {}, total = n.apsCountedTotal ?? n.apsTotal ?? 0
  return { total, off: total - (n.apsCountedOnline ?? n.apsOnline ?? total) }
}
export const counted = (c?: Check) => ({ total: c?.counts?.total ?? 0, off: c?.counts?.offline ?? 0 })
const tally = (n: { total: number; off: number }, c: Check) => (n.off > 0 ? `${n.off} off` : n.total ? `${num(n.total)} up` : ms(c))

export function linkBox(l: Check, now: number): Box {
  const b = box(carrier(l), l, now, ms(l))
  if (l.state === 'warn') b.value = l.reason?.startsWith('Online') ? 'No ping' : 'Missed 1'
  return b
}
export function firewallBox(s: Site, now: number): Box {
  const c = s.firewall
  if (!c) return { key: `${s.slug}-fw`, label: 'Firewall', value: 'Add IP', state: 'unset', note: `Add the address of the firewall at ${s.name}`, add: 'Gateway' }
  const n = c.counts ?? {}, b = box('Firewall', c, now, ms(c))
  if (c.state === 'warn') b.value = n.wansUp < n.wansExpected ? `${n.wansUp} of ${n.wansExpected} up` : c.reason === 'Missed one check' ? 'Missed 1' : 'Look'
  return b
}
export const switchBox = (c: Check, now: number) => box('Switches', c, now, tally(counted(c), c))
export const wifiBox = (c: Check, now: number) => box('Wi-Fi', c, now, tally(apCounts(c), c))
export const phoneBox = (c: Check, now: number) => box('Phones', c, now, tally(counted(c), c))

/** Switches and Wi-Fi as one box, where there is no room for two. */
export function networkBox(s: Site, now: number): Box {
  const a = s.switches && switchBox(s.switches, now), b = s.wifi && wifiBox(s.wifi, now)
  if (!a && !b) return { key: `${s.slug}-net`, label: 'Network', value: 'Add IP', state: 'unset', note: `Add the address of a switch at ${s.name}`, add: 'Core Switch' }
  const both = [a, b].filter((x): x is Box => !!x), state = worst(both), bad = both.filter(isBad)
  const total = counted(s.switches).total + apCounts(s.wifi).total
  const off = counted(s.switches).off + apCounts(s.wifi).off
  const value = !bad.length ? (total ? `${num(total)} up` : both[0].value) : bad.every((x) => x.value.endsWith(' off')) ? `${off} off` : both.find((x) => x.state === state)!.value
  return { key: `${s.slug}-net`, label: 'Network', value, state, note: (bad.length ? bad : both).map((x) => x.note).join('. ') }
}

export const modemBoxes = (s: Site, now: number) => (s.modems ?? []).map((m) => box(m.label, m, now, ms(m)))
export const noModem = (s: Site): Box => ({ key: `${s.slug}-modem`, label: 'Modem', value: 'Add IP', state: 'unset', note: `Add the address of a modem at ${s.name}`, add: 'Modem 1' })
export const otherBoxes = (s: Site, now: number) => (s.other ?? []).map((c) => box(c.label, c, now, ms(c)))

/** One server with its DNS answer, one share or one app: a line of boxes. */
export function groupLines(g: Group, now: number): Box[][] {
  const fine = (c: Check) => (c.counts?.totalBytes ? `${bytes(c.counts.freeBytes)} free` : ms(c))
  const one = (c: Check, label = c.label) => {
    const b = box(label, c, now, fine(c))
    if (c.state === 'warn') b.value = c.counts?.totalBytes ? fine(c) : c.reason === 'Missed one check' ? 'Missed 1' : 'Look'
    return b
  }
  if (g.kind !== 'domain') return g.checks.map((c) => [one(c)])
  return g.checks.filter((c) => !c.label.startsWith('DNS ')).map((c) => {
    const dns = g.checks.find((d) => d.label === `DNS ${c.label}`)
    return dns ? [one(c), one(dns, 'DNS')] : [one(c)]
  })
}

/** How many of each kind of thing work, across every site. */
export interface Total { id: string; label: string; up: number; of: number; state: CheckState; sub: string; to: string }
export function totals(s: State): Total[] {
  const live = (list: (Check | undefined)[]) => list.filter((c): c is Check => !!c && c.state !== 'off' && c.state !== 'none')
  const say = (off: number, stale: number, fine: string, word = 'down') => {
    if (off && stale) return `${num(off)} ${word === 'down' ? word : 'off'}, ${stale} silent`
    return off ? `${num(off)} ${word}` : stale ? `${stale} not reporting` : fine
  }
  const checks = (id: string, label: string, list: (Check | undefined)[], to: string): Total => {
    const c = live(list), down = c.filter((x) => x.state === 'down').length, stale = c.filter((x) => x.state === 'stale').length, look = c.filter((x) => x.state === 'warn').length
    return { id, label, up: c.length - down - stale, of: c.length, state: worst(c), sub: say(down, stale, look ? `${look} to look at` : 'All up'), to }
  }
  const things = (id: string, label: string, parts: { c?: Check; n: { total: number; off: number } }[], to: string): Total => {
    const c = live(parts.map((p) => p.c)), of = parts.reduce((n, p) => n + p.n.total, 0), off = parts.reduce((n, p) => n + p.n.off, 0)
    return { id, label, up: of - off, of, state: worst(c), sub: say(off, c.filter((x) => x.state === 'stale').length, c.some((x) => x.state === 'warn') ? 'Needs a look' : 'All online', 'offline'), to }
  }
  const group = (kind: string, label: string) => checks(kind, label, s.groups.filter((g) => g.kind === kind).flatMap((g) => g.checks), '/servers')
  return [
    checks('internet', 'Internet', s.sites.flatMap((x) => [...x.links, ...(x.modems ?? [])]), '/sites?show=internet'),
    checks('firewalls', 'Firewalls', s.sites.map((x) => x.firewall), '/sites?show=firewalls'),
    things('network', 'Network', s.sites.flatMap((x) => [{ c: x.switches, n: counted(x.switches) }, { c: x.wifi, n: apCounts(x.wifi) }]), '/sites?show=network'),
    things('phones', 'Phones', s.sites.map((x) => ({ c: x.phones, n: counted(x.phones) })), '/sites?show=phones'),
    group('domain', 'Servers'), group('shares', 'File shares'), group('apps', 'Hosted apps'), group('other', 'Other'),
  ].filter((t) => t.of > 0)
}
