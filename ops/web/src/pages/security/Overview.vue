<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { PhArrowRight, PhArrowSquareOut, PhShieldCheck } from '@phosphor-icons/vue'
import { now, state } from '../../lib/live'
import { usePanel } from '../../lib/panel'
import { ago, brief, kindWord, num, pct, plural, threatName, threatTone, threatWord, userName } from '../../lib/format'
import { actNames, fleetOrder, fleetState, fleetWord, riskLevel, riskWords, type FleetState } from '../../lib/fleet'
import type { Machine, Security, SiteRisk } from '../../lib/types'
import Stat from '../../parts/Stat.vue'
import StatStrip from '../../parts/StatStrip.vue'
import FleetMap from '../../charts/FleetMap.vue'
import DayBars from '../../charts/DayBars.vue'
import Bars from '../../charts/Bars.vue'

const props = defineProps<{ sec: Security; machines: Machine[] }>()
const panel = usePanel(), router = useRouter()
const sum = computed(() => props.sec.summary)
const names = computed(() => Object.fromEntries((state.value?.sites ?? []).map((s) => [s.slug, s.name])))
const act = computed(() => actNames(sum.value.act))

// --- The fleet
const mode = ref<'state' | 'risk'>('state')
const only = ref<FleetState | null>(null)
const states = computed(() => {
  const n: Record<FleetState, number> = { act: 0, away: 0, old: 0, fine: 0 }
  for (const m of props.machines) n[fleetState(m, act.value, now.value)]++
  return n
})
const risks = computed(() => {
  const n = [0, 0, 0, 0, 0]
  for (const m of props.machines) n[riskLevel(m)]++
  return n
})
const openList = (s: FleetState) => router.push({ path: '/security/computers', query: s === 'fine' ? {} : { show: s } })

// --- By site
const share = (n: number, r: SiteRisk) => pct(n, r.total)
const heat = (v: number, most: number) => (v <= 0 ? {} : { background: `color-mix(in oklab, var(--c1) ${Math.round(6 + 32 * Math.min(1, v / most))}%, transparent)` })
const cols: { key: 'outdated' | 'away' | 'critical'; label: string; most: number; show: string }[] = [
  { key: 'outdated', label: 'Out of date', most: 25, show: 'old' },
  { key: 'away', label: 'Not seen', most: 20, show: 'away' },
  { key: 'critical', label: 'Critical CVEs', most: 100, show: 'critical' },
]
const protectedShare = (r: SiteRisk) => pct(r.total - r.outdated - r.away - r.act, r.total)
const sites = computed(() => [...props.sec.bySite].sort((a, b) => Number(!a.slug) - Number(!b.slug) || b.act - a.act || b.total - a.total))

// --- Patching
const patch = computed(() => (props.sec.vulns?.apps ?? []).filter((a) => a.critical + a.high > 0).slice(0, 7))
const gain = computed(() => {
  const apps = patch.value.filter((a) => a.critical > 0), last = apps[Math.min(2, apps.length - 1)]
  const exposed = props.sec.vulns?.severity.find((s) => s.name === 'critical')?.machines ?? 0
  return last?.clears ? { n: Math.min(3, apps.length), clears: last.clears, exposed } : null
})
const most = computed(() => Math.max(1, ...patch.value.map((a) => a.machines)))

const kinds = computed(() => {
  const k = new Map<string, number>()
  for (const x of props.sec.kinds) k.set(kindWord(x.name), (k.get(kindWord(x.name)) ?? 0) + x.count)
  const rows = [...k].map(([name, value]) => ({ name, value })).sort((a, b) => b.value - a.value)
  return rows.slice(0, 6)
})

// --- Just now
const feed = computed(() => {
  const done = new Set(props.sec.activity.filter((a) => a.kind === 'mitigated').map((a) => a.threatId))
  const word: Record<string, [string, string]> = { mitigated: ['ok', 'Stopped'], detected: ['err', 'Found'], failed: ['err', 'Clean-up failed'], closed: ['', 'Closed'], verdict: ['', 'Reviewed'], threat: ['warn', 'Threat changed'] }
  return props.sec.activity
    .filter((a) => !(a.kind === 'detected' && done.has(a.threatId)))
    // Scans, check-ins and console housekeeping would bury the threats.
    .filter((a) => word[a.kind] || a.tone === 'warn')
    .map((a) => ({ ...a, tone: word[a.kind]?.[0] ?? 'info', word: word[a.kind]?.[1] ?? a.primary, t: Date.parse(a.createdAt), threat: props.sec.threats.find((t) => t.id === a.threatId) }))
    .slice(0, 30)
})
</script>

<template>
  <StatStrip>
    <Stat label="Protected" :value="machines.length ? `${pct(states.fine, machines.length)}%` : num(sum.total)" :sub="machines.length ? `${num(states.fine)} of ${num(machines.length)} computers` : 'computers'" to="/security/computers" />
    <Stat label="Online now" :value="num(sum.online)" :of="num(sum.total)" :sub="`${num(sum.total - sum.online)} switched off or away`" />
    <Stat label="Agent out of date" :value="num(sum.outdated)" :sub="`${pct(sum.outdated, sum.total)}% of computers`" :to="{ path: '/security/computers', query: { show: 'old' } }" />
    <Stat v-if="sum.away >= 0" label="Not seen for a week" :value="num(sum.away)" sub="Lost, retired or broken" :to="{ path: '/security/computers', query: { show: 'away' } }" />
    <Stat v-if="sum.critical >= 0" label="Critical vulnerabilities" :value="num(sum.critical)" :sub="`on ${plural(sum.criticalMachines, 'computer')}`" :to="{ path: '/security/vulnerabilities', query: { level: 'critical' } }" />
    <Stat label="Waiting to be closed" :value="num(sum.toClose)" sub="Already stopped" :to="{ path: '/security/threats', query: { show: 'close' } }" />
    <Stat v-if="sum.licTotal" label="Licences" :value="num(sum.licUsed)" :of="num(sum.licTotal)" :sub="sum.licUsed > sum.licTotal ? `${sum.licUsed - sum.licTotal} over` : `${num(sum.licTotal - sum.licUsed)} left`" :tone="sum.licUsed > sum.licTotal ? 'err' : ''" />
  </StatStrip>

  <section class="sec">
    <div class="sec-head"><h2>Act on these</h2><span v-if="sum.act.length" class="facts">SentinelOne could not finish these by itself</span></div>
    <ul v-if="sum.act.length" class="todo-list">
      <li v-for="a in sum.act" :key="a.name">
        <RouterLink :to="panel.to('machine', a.name)" class="row">
          <span class="pill" :class="threatTone[a.state]">{{ threatWord[a.state] }}</span>
          <span class="who"><b class="mono">{{ a.name }}</b><span>{{ [userName(a.user), names[a.site ?? '']].filter(Boolean).join(', ') }}</span></span>
          <span class="what"><b>{{ a.threats.map(threatName).slice(0, 2).join(', ') }}<template v-if="a.threats.length > 2"> and {{ a.threats.length - 2 }} more</template></b><span>{{ [...new Set(a.threats.map((t) => kindWord(t.kind)))].join(', ') }}</span></span>
          <time>{{ ago(a.newest, now) }}</time>
        </RouterLink>
        <a class="btn small" :href="`${sum.console}/incidents/threats/${a.threats[0].id}/overview`" target="_blank" rel="noopener">Open<PhArrowSquareOut :size="14" /></a>
      </li>
    </ul>
    <p v-else class="calm"><PhShieldCheck :size="20" />Everything found so far was stopped.</p>
  </section>

  <section v-if="machines.length" class="sec fleet-sec">
    <div class="sec-head">
      <h2>Every computer</h2><span class="facts">One square each, by site</span>
      <div class="end segments" role="group" aria-label="Color by">
        <button :aria-pressed="mode === 'state'" @click="mode = 'state'">Protection</button><button :aria-pressed="mode === 'risk'" @click="mode = 'risk'; only = null">Vulnerabilities</button>
      </div>
    </div>
    <div class="keys">
      <template v-if="mode === 'state'">
        <button v-for="s in fleetOrder" :key="s" @pointerenter="only = s" @pointerleave="only = null" @focus="only = s" @blur="only = null" @click="openList(s)"><i :class="s" />{{ fleetWord[s] }}<b>{{ num(states[s]) }}</b></button>
      </template>
      <template v-else><span class="ink3">Critical vulnerabilities on it</span><span v-for="(w, i) in riskWords" :key="w"><i :class="`r${i}`" />{{ w }}<b>{{ num(risks[i]) }}</b></span></template>
    </div>
    <div class="canvas"><FleetMap :machines="machines" :names="names" :act="act" :now="now" :mode="mode" :only="only" @pick="panel.open('machine', $event)" /></div>
  </section>
  <div v-else-if="!sec.errors.length && !sec.machinesAt" class="sec"><div class="empty plain"><b>Reading every computer from SentinelOne</b><span>The first read takes a minute or two.</span></div></div>

  <div class="grid stretch days">
    <section class="sec">
      <div class="sec-head"><h2>Threats found each day</h2>
        <div class="legend end"><span><i class="key" style="background: var(--c1)" />Stopped</span><span><i class="key" style="background: var(--err-fill)" />Needed a person</span></div>
      </div>
      <div class="sec-body"><DayBars :days="sum.days as never" :height="236" :series="[{ key: 'stopped', name: 'Stopped', color: 'var(--c1)' }, { key: 'act', name: 'Needed a person', color: 'var(--err-fill)' }]" /></div>
    </section>
    <section class="sec">
      <div class="sec-head"><h2>What was found</h2><span class="facts">Last 30 days</span></div>
      <div class="sec-body"><Bars v-if="kinds.length" :rows="kinds" label="Threats by kind" /><div v-else class="empty">Nothing was found.</div></div>
    </section>
    <section class="sec">
      <div class="sec-head"><h2>Latest</h2></div>
      <div class="room">
        <ol v-if="feed.length" class="feed">
          <li v-for="f in feed" :key="f.id">
            <component :is="f.threat ? 'router-link' : 'div'" :to="f.threat && panel.to('threat', f.threat.id)">
              <i class="dot" :class="f.tone" /><span class="cut"><b>{{ f.word }}</b> <span class="mono">{{ f.endpoint }}</span></span><time>{{ brief(now - f.t) }}</time>
            </component>
          </li>
        </ol>
        <div v-else class="empty plain">{{ sec.activityOk ? 'Threats show here as SentinelOne finds and stops them.' : 'SentinelOne does not share its activity with this token.' }}</div>
      </div>
    </section>
  </div>

  <div class="grid stretch" :class="{ two: sites.length }">
    <section v-if="sites.length" class="sec">
      <div class="sec-head"><h2>By site</h2><span class="facts">Darker is a larger share of that site's computers</span></div>
      <table class="table heat">
        <thead><tr><th>Site</th><th class="r">Computers</th><th>Protected</th><th v-for="c in cols" :key="c.key" class="r">{{ c.label }}</th><th class="r">Threats</th></tr></thead>
        <tbody>
          <tr v-for="r in sites" :key="r.slug" class="click" @click="router.push({ path: '/security/computers', query: { site: r.slug || 'none' } })">
            <td><div class="cut">{{ r.name }}<b v-if="r.act" class="pill err mini">{{ r.act }} to act on</b></div></td>
            <td class="r">{{ r.total }}</td>
            <td><div class="split"><span><i class="fine" :style="{ flex: r.total - r.outdated - r.away - r.act }" /><i v-if="r.outdated" class="old" :style="{ flex: r.outdated }" /><i v-if="r.away" class="away" :style="{ flex: r.away }" /><i v-if="r.act" class="act" :style="{ flex: r.act }" /></span><u class="num">{{ protectedShare(r) }}%</u></div></td>
            <td v-for="c in cols" :key="c.key" class="r"><span class="heatcell" :style="heat(share(r[c.key], r), c.most)">{{ share(r[c.key], r) }}%</span></td>
            <td class="r">{{ r.threats }}</td>
          </tr>
        </tbody>
      </table>
    </section>

    <div class="grid stack">
      <section class="sec">
        <div class="sec-head"><h2>Patch these first</h2><RouterLink to="/security/vulnerabilities" class="link end">All software<PhArrowRight :size="13" /></RouterLink></div>
        <template v-if="patch.length">
          <p v-if="gain" class="gain">Updating the first {{ gain.n }} takes <b>{{ num(gain.clears) }}</b> of {{ num(gain.exposed) }} computers off the critical list.</p>
          <ol class="patch">
            <li v-for="(a, i) in patch" :key="a.name">
              <RouterLink :to="panel.to('app', a.name)">
                <span class="rank num">{{ i + 1 }}</span>
                <span class="app"><span class="cut">{{ a.name }}</span><i><u :style="{ width: `${(100 * a.machines) / most}%` }" /></i></span>
                <span class="known"><span v-if="a.exploit" v-note="'Working attack code is public'" class="pill err mini">Attacks exist</span></span>
                <span class="end"><b>{{ plural(a.machines, 'computer') }}</b><span>{{ a.critical ? `${a.critical} critical` : `${a.high} high` }}</span></span>
              </RouterLink>
            </li>
          </ol>
        </template>
        <div v-else class="empty plain">{{ sec.vulns ? 'No critical or high vulnerabilities.' : sec.vulnBusy ? 'Reading the list of vulnerabilities. This can take a few minutes.' : 'SentinelOne has not shared its vulnerability list.' }}</div>
      </section>
      <section v-if="sec.repeat.length" class="sec">
        <div class="sec-head"><h2>Most often hit</h2><span class="facts">Threats in 30 days</span></div>
        <div class="sec-body"><Bars :rows="sec.repeat.slice(0, 5).map((m) => ({ name: `${m.name}${m.user ? `  ${userName(m.user)}` : ''}`, value: m.recent ?? 0, to: panel.to('machine', m.name) }))" label="Computers with the most threats" /></div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.todo-list { padding: 0 8px 10px; }
.todo-list li { display: flex; align-items: center; gap: 8px; padding-right: 8px; border-radius: 10px; }
.todo-list li:hover { background: var(--panel-2); }
.row { flex: 1; min-width: 0; display: grid; grid-template-columns: 128px minmax(0, 1fr) minmax(0, 1.4fr) 92px; gap: 12px; align-items: center; padding: 7px 8px; }
.row .pill { justify-self: start; }
.row b { display: block; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; line-height: 18px; }
.who > span, .what > span { display: block; font-size: 12px; line-height: 16px; color: var(--ink-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.who, .what { min-width: 0; }
.row time { text-align: right; color: var(--ink-2); font-size: 12px; white-space: nowrap; }
.calm { display: flex; align-items: center; gap: 8px; padding: 0 16px 14px; color: var(--ink-2); }
.calm svg { color: var(--ok); }

.fleet-sec { overflow: hidden; }
.keys { display: flex; flex-wrap: wrap; gap: 4px 6px; padding: 0 10px 10px; font-size: 12px; color: var(--ink-2); }
.keys > * { display: inline-flex; align-items: center; gap: 7px; height: 26px; padding: 0 8px; border-radius: 7px; }
.keys button:hover { background: var(--panel-3); color: var(--ink); }
.keys b { font-weight: 600; color: var(--ink); font-variant-numeric: tabular-nums; }
.keys i { width: 11px; height: 11px; border-radius: 2.5px; flex: none; }
i.fine { background: var(--fleet-ok); }
i.old { background: var(--warn-edge); }
i.act { background: var(--err-fill); }
i.away { background: var(--panel); border: 1.25px solid var(--control-border); }
i.r0 { background: var(--panel); border: 1px solid var(--line-strong); }
i.r1 { background: var(--r1); } i.r2 { background: var(--r2); } i.r3 { background: var(--r3); } i.r4 { background: var(--r4); }
.canvas { background: var(--canvas); border-top: 1px solid var(--line); padding: 16px 18px 20px; }

.days { grid-template-columns: minmax(0, 2fr) minmax(0, 1fr) minmax(0, 1.1fr); }
.room { position: relative; flex: 1; min-height: 200px; }
.feed, .room .empty { position: absolute; inset: 0; }
/* Whole rows only: one that does not fit wraps out of sight. */
.feed { inset: 0 0 8px; padding: 0 6px; display: flex; flex-flow: column wrap; overflow: hidden; }
.feed li { width: 100%; }
.feed li > * { display: flex; align-items: center; gap: 10px; height: 29px; padding: 0 10px; border-radius: 8px; }
.feed a:hover { background: var(--panel-3); }
.feed b { font-weight: 500; }
.feed .mono { color: var(--ink-2); }
.feed time { margin-left: auto; font-size: 12px; color: var(--ink-3); }

.two { grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr); }
.stack { align-content: start; }
.heat { table-layout: auto; flex: 1; }
.heat td:not(:first-child):not(:last-child), .heat th:not(:first-child):not(:last-child) { padding: 0 8px; }
.heat td:first-child { font-weight: 500; }
.heatcell { display: inline-block; min-width: 46px; padding: 0 8px; line-height: 24px; border-radius: 6px; }
.mini { height: 18px; font-size: 11px; padding: 0 7px; margin-left: 8px; }
.split { display: flex; align-items: center; gap: 8px; }
.split span { display: flex; gap: 1.5px; height: 8px; width: 100%; min-width: 60px; border-radius: 2px; overflow: hidden; }
.split span i { min-width: 0; }
.split span i.away { border-width: 1px; border-radius: 1px; }
.split u { text-decoration: none; width: 34px; text-align: right; color: var(--ink-2); }
.link { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; }
.gain { padding: 0 16px 8px; color: var(--ink-2); line-height: 18px; }
.gain b { color: var(--ink); font-weight: 600; }
.patch { padding: 0 8px 10px; }
.patch a { display: flex; align-items: center; gap: 10px; padding: 6px 8px; border-radius: 8px; }
.patch a:hover { background: var(--panel-3); }
.rank { width: 14px; color: var(--ink-3); font-size: 12px; text-align: right; }
.app { flex: 1; min-width: 0; line-height: 18px; display: grid; gap: 4px; }
.app i { display: block; height: 5px; }
.app u { display: block; height: 100%; border-radius: 0 3px 3px 0; background: var(--c1); }
.known { width: 84px; flex: none; }
.known .mini { margin: 0; }
.patch .end { width: 92px; flex: none; text-align: right; line-height: 16px; font-size: 12px; white-space: nowrap; }
.patch .end b { display: block; font-weight: 500; }
.patch .end span { color: var(--ink-3); }
@media (max-width: 1180px) {
  .days { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .days > :first-child { grid-column: 1 / -1; }
  .two { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 720px) {
  .days { grid-template-columns: minmax(0, 1fr); }
  .row { grid-template-columns: minmax(0, 1fr) auto; }
  .row .what { grid-column: 1 / -1; grid-row: 3; }
  .row .who { grid-column: 1 / -1; grid-row: 2; }
  .sec:has(.heat) { overflow-x: auto; }
}
</style>
