// SentinelOne page: design tokens and helpers.
//
// The look follows the "instrument panel" rules: cool gray ground, white
// sections with a hairline, one blue, small text, colour only where it says
// something. Every token is a light value plus its dark twin, written as
// Tailwind classes so each component carries its own dark: variant.

export const T = {
  ground: 'bg-[#f3f5f9] dark:bg-[#101318]',
  surface: 'bg-white dark:bg-[#181c22] border border-[#e1e5ee] dark:border-[#2c3038] rounded-[14px] shadow-[0_1px_2px_rgba(20,30,55,.06)] dark:shadow-none',
  head: 'bg-[#f6f8fb] dark:bg-[#1e2229]',
  hover: 'hover:bg-[#f6f8fb] dark:hover:bg-[#1e2229]',
  line: 'border-[#e1e5ee] dark:border-[#2c3038]',
  divide: 'divide-[#e1e5ee] dark:divide-[#2c3038]',
  track: 'bg-[#eceff5] dark:bg-[#262a32]',
  ink: 'text-[#1a2133] dark:text-[#eceef3]',
  ink2: 'text-[#525c70] dark:text-[#c0c4cc]',
  ink3: 'text-[#5f697d] dark:text-[#9ca2ac]',
  blueText: 'text-[#2459e0] dark:text-[#8ab4ff]',
  btn: 'inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#c9d0de] bg-white px-3 text-[13px] font-medium text-[#1a2133] hover:bg-[#f6f8fb] active:scale-[.97] transition-transform duration-75 dark:border-[#454b54] dark:bg-[#181c22] dark:text-[#eceef3] dark:hover:bg-[#1e2229]',
  iconBtn: 'inline-flex h-8 w-8 items-center justify-center rounded-lg text-[#525c70] hover:bg-[#eceff5] active:scale-[.97] transition-transform duration-75 dark:text-[#c0c4cc] dark:hover:bg-[#262a32]',
  focus: 'focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-[#2f6bff]/30',
}

// State tones: text, soft background, and a solid fill for bars and dots.
export const TONE = {
  err: { text: 'text-[#c9343b] dark:text-[#ff8482]', soft: 'bg-[#fdecec] dark:bg-[#4e2020]', fill: 'bg-[#cf3940] dark:bg-[#cc3336]' },
  warn: { text: 'text-[#a35a09] dark:text-[#f5b75b]', soft: 'bg-[#fff4de] dark:bg-[#402c12]', fill: 'bg-[#f2a024] dark:bg-[#ed9e2f]' },
  ok: { text: 'text-[#137550] dark:text-[#5bd295]', soft: 'bg-[#e3f5ed] dark:bg-[#153524]', fill: 'bg-[#1f9467] dark:bg-[#5bd295]' },
  blue: { text: 'text-[#2459e0] dark:text-[#8ab4ff]', soft: 'bg-[#e9f0ff] dark:bg-[#1c2f53]', fill: 'bg-[#2f6bff] dark:bg-[#2c6be7]' },
  muted: { text: 'text-[#525c70] dark:text-[#c0c4cc]', soft: 'bg-[#eef1f6] dark:bg-[#262a32]', fill: 'bg-[#9aa3b4] dark:bg-[#5d6470]' },
}

// What a threat is, in two words, worst first. Mirrors the server's state.
export const STATES = {
  failed: { label: 'Failed', tone: 'err', rank: 0 },
  not_mitigated: { label: 'Not stopped', tone: 'err', rank: 1 },
  in_progress: { label: 'In progress', tone: 'blue', rank: 2 },
  mitigated: { label: 'Contained', tone: 'ok', rank: 3 },
  written_off: { label: 'Benign', tone: 'muted', rank: 4 },
}

export const stateOf = (th) => {
  if (th.failedActions || (th.failedMitigations && th.failedMitigations.length)) return 'failed'
  return STATES[th.state] ? th.state : (th.needsAction ? 'not_mitigated' : 'mitigated')
}

export const fmt = (n) => (Number(n) || 0).toLocaleString()

export const toMs = (iso) => {
  if (!iso) return 0
  const ms = new Date(iso).getTime()
  return Number.isFinite(ms) ? ms : 0
}

// One unit, rounded down: "now", "12m", "5h", "117d". At a glance, the
// second unit is noise.
export const age = (iso, nowMs) => {
  const ms = toMs(iso)
  if (!ms) return ''
  const s = Math.max(0, Math.floor((nowMs - ms) / 1000))
  if (s < 60) return 'now'
  if (s < 3600) return `${Math.floor(s / 60)}m`
  if (s < 86400) return `${Math.floor(s / 3600)}h`
  return `${Math.floor(s / 86400)}d`
}

export const isNew = (th, nowMs, windowMs) => {
  if (th.new) return true
  const seen = toMs(th.firstSeenAt)
  return !!seen && nowMs - seen < windowMs
}

// Open threats rolled up per machine: the wall cares which machines have a
// problem, not which hash was found in which backup folder.
export const machinesFrom = (threats, nowMs, windowMs) => {
  const by = new Map()
  for (const th of threats) {
    const key = th.endpoint || 'Unknown machine'
    let m = by.get(key)
    if (!m) {
      m = { name: key, os: th.os || '', threats: [], worst: 'written_off', newest: '', infected: false, fresh: false }
      by.set(key, m)
    }
    m.threats.push(th)
    const st = stateOf(th)
    if (STATES[st].rank < STATES[m.worst].rank) m.worst = st
    if (toMs(th.createdAt) > toMs(m.newest)) m.newest = th.createdAt
    if (th.agentInfected) m.infected = true
    if (isNew(th, nowMs, windowMs)) m.fresh = true
  }
  for (const m of by.values()) {
    m.threats.sort((a, b) => STATES[stateOf(a)].rank - STATES[stateOf(b)].rank || toMs(b.createdAt) - toMs(a.createdAt))
    m.needsAction = m.threats.some(th => th.needsAction)
    m.failed = m.threats.some(th => stateOf(th) === 'failed')
  }
  return [...by.values()].sort((a, b) =>
    STATES[a.worst].rank - STATES[b.worst].rank ||
    Number(b.fresh) - Number(a.fresh) ||
    toMs(b.newest) - toMs(a.newest))
}
