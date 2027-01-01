import type { Check, CheckState, Threat, ThreatState } from './types'

const MIN = 60_000, HOUR = 60 * MIN, DAY = 24 * HOUR

/** A length of time in its largest sensible unit: "41 min", "2 h 14 min", "9 days". */
export function span(ms: number): string {
  if (ms < MIN) return 'under 1 min'
  if (ms < HOUR) return `${Math.floor(ms / MIN)} min`
  if (ms < 48 * HOUR) {
    const h = Math.floor(ms / HOUR), m = Math.floor((ms % HOUR) / MIN)
    return h >= 10 || m === 0 ? `${h} h` : `${h} h ${m} min`
  }
  return `${Math.floor(ms / DAY)} days`
}

/** The same in as few characters as possible, for table cells: "41m", "2h", "9d". */
export function brief(ms: number): string {
  if (ms < MIN) return 'now'
  if (ms < HOUR) return `${Math.floor(ms / MIN)}m`
  if (ms < 48 * HOUR) return `${Math.floor(ms / HOUR)}h`
  return `${Math.floor(ms / DAY)}d`
}

export const ago = (at: number, now: number) => (now - at < MIN ? 'just now' : `${span(now - at)} ago`)

const clock = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' })
const dayTime = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
const dayOnly = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' })
const weekday = new Intl.DateTimeFormat('en-US', { weekday: 'short', month: 'short', day: 'numeric' })

export const time = (t: number) => clock.format(t)
export const dateTime = (t: number) => dayTime.format(t)
export const date = (t: number) => dayOnly.format(t)
export const dayName = (t: number) => weekday.format(t)
/** "2027-01-09" read as a plain day, in no time zone. */
export const plainDay = (s: string) => new Date(`${s}T12:00:00`).getTime()

const int = new Intl.NumberFormat('en-US')
export const num = (n: number) => int.format(n)
export const plural = (n: number, one: string, many = `${one}s`) => `${num(n)} ${n === 1 ? one : many}`
export const pct = (part: number, whole: number) => (whole > 0 ? Math.round((100 * part) / whole) : 0)

/** An uptime as text. Never rounds a real outage up to 100%. */
export function uptime(v: number): string {
  if (v < 0) return 'No data'
  const p = v * 100
  if (p >= 100) return '100%'
  if (p >= 99.995) return '99.99%'
  return `${p.toFixed(p >= 90 ? 2 : 1)}%`
}

export function bytes(n: number): string {
  const tb = n / 1024 ** 4
  return tb >= 1 ? `${tb.toFixed(1)} TB` : `${Math.round(n / 1024 ** 3)} GB`
}

export const stateWord: Record<CheckState, string> = {
  ok: 'Working', warn: 'Needs a look', down: 'Down', stale: 'Not reporting', off: 'Paused', none: 'Waiting for a first result',
}

/** How long a check has been in trouble: "2 h 14 min", or "over 50 min" when it began before the oldest result held. */
export const sinceText = (c: { since?: number; sinceMin?: boolean }, now: number) =>
  c.since ? `${c.sinceMin ? 'over ' : ''}${span(now - c.since)}` : ''

export const carrier = (c: Check) => c.isp || c.label

export const threatWord: Record<ThreatState, string> = {
  failed: 'Clean-up failed', active: 'Not stopped', working: 'Being worked on', contained: 'Stopped', benign: 'Harmless',
}
export const threatTone: Record<ThreatState, string> = { failed: 'err', active: 'err', working: 'warn', contained: 'ok', benign: '' }

const looksLikeHash = /^[0-9a-f]{32,}(\.\w+)?$/i
/** A name that is only a file hash says nothing, so say what kind it is. */
export function threatName(t: Pick<Threat, 'name' | 'kind'>): string {
  if (t.name && !looksLikeHash.test(t.name)) return t.name
  return t.kind && t.kind.toLowerCase() !== 'general' ? `Unnamed ${t.kind.toLowerCase()}` : 'Unnamed file'
}

const kindWords: Record<string, string> = { PUA: 'Unwanted program', Infostealer: 'Password stealer', Hacktool: 'Hacking tool', General: 'Other' }
export const kindWord = (k?: string) => (k ? kindWords[k] ?? k : 'Other')

/** "avery.nash" or "CORP\\avery.nash" reads as it is typed, without the domain. */
export const userName = (u?: string) => (u ? u.replace(/^.*\\/, '') : '')
