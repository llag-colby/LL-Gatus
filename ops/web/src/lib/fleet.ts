import type { ActMachine, Machine } from './types'

// The four ways a computer's protection can stand, worst first. Each computer
// is in exactly one, so the four always add up to the whole fleet.

export type FleetState = 'act' | 'away' | 'old' | 'fine'
export const fleetOrder: FleetState[] = ['act', 'away', 'old', 'fine']
export const fleetWord: Record<FleetState, string> = {
  act: 'Open threat', away: 'Not seen for a week', old: 'Agent out of date', fine: 'Protected',
}
const WEEK = 7 * 86_400_000

export const isAway = (m: Machine, now: number) => !m.online && !!m.lastSeen && now - m.lastSeen > WEEK
export const actNames = (act: ActMachine[]) => new Set(act.map((a) => a.name.toLowerCase()))

export function fleetState(m: Machine, act: Set<string>, now: number): FleetState {
  if (act.has(m.name.toLowerCase())) return 'act'
  if (isAway(m, now)) return 'away'
  return m.upToDate ? 'fine' : 'old'
}

/** 0 to 4: how exposed a computer is by its critical vulnerabilities. */
export const riskLevel = (m: Machine) => {
  const n = m.critical ?? 0
  return n === 0 ? 0 : n <= 2 ? 1 : n <= 4 ? 2 : n <= 7 ? 3 : 4
}
export const riskWords = ['None', '1 to 2', '3 to 4', '5 to 7', '8 or more']
