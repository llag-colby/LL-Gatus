// Shared helpers for the SentinelOne page and its components.
//
// Colour is signal only: rose = needs a person, violet = elevated, sky =
// someone is on it / informational, teal = contained or healthy, slate =
// everything else. No yellow or amber anywhere. Class strings are written out
// in full so Tailwind's scanner finds them.

export const TONES = {
  crit: {
    text: 'text-rose-600 dark:text-rose-400',
    bg: 'bg-rose-50 dark:bg-rose-900/30',
    border: 'border-rose-300 dark:border-rose-800',
    fill: 'bg-rose-500 dark:bg-rose-400',
    chip: 'bg-rose-100 text-rose-700 ring-rose-300 dark:bg-rose-900/50 dark:text-rose-300 dark:ring-rose-800',
  },
  warn: {
    text: 'text-violet-600 dark:text-violet-300',
    bg: 'bg-violet-50 dark:bg-violet-900/30',
    border: 'border-violet-300 dark:border-violet-800',
    fill: 'bg-violet-500 dark:bg-violet-400',
    chip: 'bg-violet-100 text-violet-700 ring-violet-300 dark:bg-violet-900/50 dark:text-violet-300 dark:ring-violet-800',
  },
  info: {
    text: 'text-sky-600 dark:text-sky-400',
    bg: 'bg-sky-50 dark:bg-sky-900/30',
    border: 'border-sky-300 dark:border-sky-800',
    fill: 'bg-sky-500 dark:bg-sky-400',
    chip: 'bg-sky-100 text-sky-700 ring-sky-300 dark:bg-sky-900/50 dark:text-sky-300 dark:ring-sky-800',
  },
  ok: {
    text: 'text-teal-600 dark:text-teal-400',
    bg: 'bg-teal-50 dark:bg-teal-900/30',
    border: 'border-teal-300 dark:border-teal-800',
    fill: 'bg-teal-500 dark:bg-teal-400',
    chip: 'bg-teal-100 text-teal-700 ring-teal-300 dark:bg-teal-900/50 dark:text-teal-300 dark:ring-teal-800',
  },
  muted: {
    text: 'text-slate-500 dark:text-slate-400',
    bg: 'bg-slate-50 dark:bg-slate-900/40',
    border: 'border-slate-200 dark:border-slate-700',
    fill: 'bg-slate-400 dark:bg-slate-500',
    chip: 'bg-slate-100 text-slate-600 ring-slate-300 dark:bg-slate-800 dark:text-slate-300 dark:ring-slate-600',
  },
}
export const tone = (k) => TONES[k] || TONES.muted

// Panel chrome shared by every card on the page.
export const PANEL = 'flex min-h-0 min-w-0 flex-col overflow-hidden rounded-xl border border-slate-200 bg-white dark:border-slate-700/80 dark:bg-slate-900/60'
export const PANEL_HEAD = 'flex flex-none items-center justify-between gap-3 border-b border-slate-200 bg-slate-50/80 px-4 py-2.5 dark:border-slate-700/80 dark:bg-slate-800/40'
export const LABEL = 'font-mono text-[11px] font-bold uppercase tracking-[0.14em] text-slate-500 dark:text-slate-400'

// Queue states, matching the State* constants in sentinelone.go.
export const STATES = {
  not_mitigated: { label: 'Not mitigated', short: 'Not mitigated', tone: 'crit' },
  in_progress: { label: 'In progress', short: 'In progress', tone: 'info' },
  mitigated: { label: 'Mitigated, awaiting close-out', short: 'Mitigated', tone: 'ok' },
  written_off: { label: 'Marked benign, awaiting close-out', short: 'Benign / FP', tone: 'muted' },
}
export const stateOf = (th) => {
  if (th && (th.failedMitigations || []).length) return { label: 'Mitigation failed', short: 'Action failed', tone: 'crit' }
  return STATES[th && th.state] || STATES.mitigated
}

export const fmt = (n) => (Number(n) || 0).toLocaleString()

export const toMs = (iso) => {
  if (!iso) return 0
  const ms = new Date(iso).getTime()
  return Number.isFinite(ms) ? ms : 0
}

// Elapsed time, compact, with seconds while it is under an hour so a fresh
// row visibly ticks.
export const elapsed = (fromMs, nowMs) => {
  if (!fromMs) return ''
  let s = Math.max(0, Math.floor((nowMs - fromMs) / 1000))
  if (s < 60) return `${s}s`
  const d = Math.floor(s / 86400); s -= d * 86400
  const h = Math.floor(s / 3600); s -= h * 3600
  const m = Math.floor(s / 60); s -= m * 60
  if (d > 0) return h ? `${d}d ${h}h` : `${d}d`
  if (h > 0) return `${h}h ${String(m).padStart(2, '0')}m`
  return `${m}m ${String(s).padStart(2, '0')}s`
}
export const ago = (iso, nowMs) => {
  const ms = toMs(iso)
  return ms ? `${elapsed(ms, nowMs)} ago` : 'never'
}
export const until = (iso, nowMs) => {
  const ms = toMs(iso)
  if (!ms) return ''
  return ms <= nowMs ? 'now' : `in ${elapsed(nowMs, ms)}`
}

export const stamp = (iso) => {
  const ms = toMs(iso)
  return ms ? new Date(ms).toLocaleString([], { hourCycle: 'h23' }) : 'unknown'
}

export const isNew = (th, nowMs, windowMs) => {
  const seen = toMs(th && th.firstSeenAt)
  return seen > 0 && nowMs - seen < windowMs
}

// Priority for the threat list: the things that need a person first, then
// what just arrived, then whatever someone is already working, then the
// close-out backlog, newest first within each band.
export const rankOf = (th, nowMs, windowMs) => {
  if ((th.failedMitigations || []).length) return 0
  if (th.needsAction) return 1
  if (isNew(th, nowMs, windowMs)) return 2
  if (th.state === 'in_progress') return 3
  return 4
}

export const shortPath = (p) => {
  if (!p) return ''
  const parts = String(p).split('\\').filter(Boolean)
  return parts.length > 3 ? '...\\' + parts.slice(-3).join('\\') : p
}
