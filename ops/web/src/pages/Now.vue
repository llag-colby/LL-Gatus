<script setup lang="ts">
import { computed } from 'vue'
import { PhArrowRight } from '@phosphor-icons/vue'
import { now, state } from '../lib/live'
import { brief, bytes, num, pct, plural } from '../lib/format'
import { deskSilence, securitySilence } from '../lib/sources'
import type { Check, Group } from '../lib/types'
import StatStrip from '../parts/StatStrip.vue'
import Stat from '../parts/Stat.vue'
import IssueList from '../parts/IssueList.vue'
import Feed from '../parts/Feed.vue'
import SiteBoard from '../parts/SiteBoard.vue'
import Meter from '../parts/Meter.vue'
import Silent from '../parts/Silent.vue'
import Waiting from '../parts/Waiting.vue'
import DayBars from '../charts/DayBars.vue'

const s = state
const urgent = computed(() => s.value!.issues.filter((i) => i.severity === 'crit').length)
const title = computed(() => {
  const n = s.value!.issues.length
  if (!n) return 'Everything is working'
  return n === 1 ? '1 thing needs attention' : `${n} things need attention`
})
const line = computed(() => {
  const n = s.value!.issues.length
  if (!n) return `${plural(s.value!.sites.length, 'site')}, all connected.`
  const rest = n - urgent.value
  if (!urgent.value) return 'None of it is urgent.'
  return `${urgent.value} urgent${rest ? `, ${rest} to look at when there is time` : ''}.`
})

const links = computed(() => s.value!.sites.flatMap((x) => x.links).filter((l) => l.state !== 'off' && l.state !== 'none'))
const up = computed(() => links.value.filter((l) => l.state === 'ok' || l.state === 'warn').length)
const stale = computed(() => links.value.filter((l) => l.state === 'stale').length)
const offline = computed(() => s.value!.sites.filter((x) => x.state === 'down').length)
const quiet = computed(() => s.value!.sites.filter((x) => x.state === 'stale').length)
const phones = computed(() => s.value!.sites.reduce((a, x) => ({ total: a.total + (x.phones?.counts?.total ?? 0), online: a.online + (x.phones?.counts?.online ?? 0) }), { total: 0, online: 0 }))
const checks = computed(() => s.value!.groups.flatMap((g) => g.checks).filter((c) => c.state !== 'off' && c.state !== 'none'))
const fine = computed(() => checks.value.filter((c) => c.state === 'ok').length)
const act = computed(() => s.value!.security.act.filter((a) => a.state !== 'working'))
const sec = computed(() => s.value!.security)
const desk = computed(() => s.value!.desk)
const noSec = computed(() => securitySilence(s.value?.security))
const noDesk = computed(() => deskSilence(s.value?.desk))
const due = (at?: number) => (at ? (at < now.value ? `${brief(now.value - at)} over` : `${brief(at - now.value)} left`) : '')

// A controller and its DNS are one line; the worse of the two speaks.
const lines = (g: Group) => {
  if (g.kind !== 'domain') return g.checks.map((c) => ({ name: c.label, c }))
  return g.checks.filter((c) => !c.label.startsWith('DNS ')).map((c) => {
    const dns = g.checks.find((d) => d.label === `DNS ${c.label}`)
    return { name: c.label, c: c.state === 'ok' && dns && dns.state !== 'ok' ? dns : c }
  })
}
const value = (c: Check) => {
  if (c.counts?.totalBytes) return `${bytes(c.counts.freeBytes)} free`
  if (c.state === 'down') return 'Down'
  if (c.state === 'stale') return 'No news'
  return c.ms >= 0 ? `${c.ms} ms` : ''
}
</script>

<template>
  <div v-if="!s" class="page"><Waiting :heights="[44, 76, 520]" /></div>
  <div v-else class="page">
    <header class="page-head"><div><h1>{{ title }}</h1><p>{{ line }}</p></div></header>

    <StatStrip>
      <Stat label="Sites online" :value="s.sites.length - offline - quiet" :of="s.sites.length" :sub="[offline ? `${offline} offline` : '', quiet ? `${quiet} not reporting` : ''].filter(Boolean).join(', ') || 'All connected'" :tone="offline ? 'err' : quiet ? 'warn' : ''" to="/sites" />
      <Stat label="Internet links" :value="up" :of="links.length" :sub="[links.length - up - stale ? `${links.length - up - stale} down` : '', stale ? `${stale} not reporting` : ''].filter(Boolean).join(', ') || 'All up'" :tone="links.length - up - stale ? 'warn' : ''" to="/sites" />
      <Stat v-if="phones.total" label="Desk phones" :value="num(phones.online)" :of="num(phones.total)" :sub="phones.total - phones.online ? `${phones.total - phones.online} offline` : 'All online'" :tone="phones.total - phones.online ? 'warn' : ''" to="/sites" />
      <Stat v-if="noSec" label="Threats to act on" value="No data" :sub="noSec.title" to="/security" />
      <Stat v-else label="Threats to act on" :value="act.length" :sub="act.length ? `on ${plural(act.length, 'computer')}` : `${num(sec.total)} computers protected`" :tone="act.length ? 'err' : ''" to="/security" />
      <Stat v-if="noDesk" label="Open tickets" value="No data" :sub="noDesk.title" to="/desk" />
      <Stat v-else label="Open tickets" :value="num(desk.open)" :sub="desk.breached ? `${desk.breached} past SLA` : 'None past SLA'" :tone="desk.breached ? 'warn' : ''" to="/desk" />
      <Stat v-if="checks.length" label="Servers and apps" :value="fine" :of="checks.length" :sub="checks.length - fine ? `${checks.length - fine} to look at` : 'All answering'" :tone="checks.length - fine ? 'warn' : ''" to="/servers" />
    </StatStrip>

    <div class="now">
      <div class="side">
        <section class="sec attention">
          <div class="sec-head"><h2>Needs attention</h2></div>
          <IssueList :issues="s.issues" />
        </section>
        <section class="sec feed">
          <div class="sec-head"><h2>Latest</h2></div>
          <div class="fill"><Feed :events="s.events" whole /></div>
        </section>
      </div>

      <section class="sec boards">
        <div class="sec-head"><h2>Sites</h2><RouterLink to="/sites" class="link end">All links<PhArrowRight :size="13" /></RouterLink></div>
        <SiteBoard :sites="s.sites" />
      </section>

      <div class="minis">
        <section class="sec">
          <div class="sec-head"><h2>Security</h2><RouterLink to="/security" class="link end">Open<PhArrowRight :size="13" /></RouterLink></div>
          <Silent v-if="noSec" :why="noSec" />
          <div v-else class="sec-body col">
            <p class="lead"><b>{{ sec.found }}</b> threats in 30 days, <b>{{ pct(sec.stopped, sec.found) }}%</b> stopped without help</p>
            <DayBars :days="sec.days as never" bare :height="76" :series="[{ key: 'stopped', name: 'Stopped', color: 'var(--c1)' }, { key: 'act', name: 'Needed a person', color: 'var(--err-fill)' }]" />
            <ul class="numbers">
              <li v-if="sec.critical >= 0"><span>Critical vulnerabilities</span><b>{{ sec.critical }}</b></li>
              <li><span>Agents out of date</span><b>{{ sec.outdated }}</b></li>
              <li v-if="sec.away >= 0"><span>Not seen for a week</span><b>{{ sec.away }}</b></li>
            </ul>
          </div>
        </section>

        <section class="sec">
          <div class="sec-head"><h2>Service desk</h2><RouterLink to="/desk" class="link end">Open<PhArrowRight :size="13" /></RouterLink></div>
          <Silent v-if="noDesk" :why="noDesk" />
          <div v-else class="sec-body col">
            <p class="lead"><b>{{ desk.closedToday }}</b> closed today<template v-if="desk.targetDay">, {{ Math.round(desk.targetDay) }} on a normal day</template></p>
            <Meter v-if="desk.targetDay" :value="pct(desk.closedToday, desk.targetDay)" :label="`${desk.closedToday} closed of ${desk.targetDay}`" />
            <ul v-if="desk.urgent.length" class="tickets">
              <li v-for="t in desk.urgent.slice(0, 3)" :key="t.key"><a :href="`${desk.baseUrl}/browse/${t.key}`" target="_blank" rel="noopener"><span class="cut">{{ t.summary }}</span><b :class="t.slaBreached ? 't-err' : 't-warn'">{{ due(t.slaBreachEpoch) }}</b></a></li>
            </ul>
            <p v-else class="ink3 none">No ticket is close to its SLA.</p>
            <ul class="numbers foot">
              <li><span>Nobody assigned</span><b :class="{ 't-warn': desk.unassigned }">{{ desk.unassigned }}</b></li>
              <li v-if="desk.slaPct >= 0"><span>SLA kept this month</span><b>{{ Math.round(desk.slaPct) }}%</b></li>
            </ul>
          </div>
        </section>

        <section v-if="s.groups.length" class="sec">
          <div class="sec-head"><h2>Servers and apps</h2><RouterLink to="/servers" class="link end">Open<PhArrowRight :size="13" /></RouterLink></div>
          <div class="sec-body col">
            <ul class="numbers tight">
              <template v-for="g in s.groups" :key="g.name"><li v-for="l in lines(g)" :key="l.c.key"><i class="dot" :class="l.c.state" /><span class="cut">{{ l.name }}</span><b :class="{ 't-err': l.c.state === 'down', 't-warn': l.c.state === 'warn' }">{{ value(l.c) }}</b></li></template>
            </ul>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.now { display: grid; gap: 16px; grid-template: 'side boards' auto 'side minis' 1fr / 324px minmax(0, 1fr); align-items: stretch; }
.side { grid-area: side; display: flex; flex-direction: column; gap: 16px; min-width: 0; }
.boards { grid-area: boards; }
.feed { flex: 1 0 190px; }
.fill { position: relative; flex: 1; min-height: 0; }
.minis { grid-area: minis; max-height: 380px; display: grid; gap: 16px; grid-template-columns: repeat(auto-fit, minmax(230px, 1fr)); }
.link { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; }
.lead { color: var(--ink-2); margin-bottom: 10px; line-height: 18px; }
.lead b { color: var(--ink); font-weight: 600; }
.numbers li { display: flex; align-items: center; gap: 8px; height: 25px; color: var(--ink-2); font-size: 12px; }
.numbers b { margin-left: auto; font-weight: 500; color: var(--ink); font-variant-numeric: tabular-nums; white-space: nowrap; }
.numbers b.t-err { color: var(--err); }
.numbers b.t-warn { color: var(--warn); }
.col { flex: 1; display: flex; flex-direction: column; }
.numbers { margin-top: auto; padding-top: 10px; }
.tight { margin: 0; padding: 0; flex: 1; display: flex; flex-direction: column; justify-content: space-between; }
.tight li { height: 23.5px; }
.tickets { margin: 10px -8px 0; }
.tickets a { display: flex; align-items: center; gap: 10px; height: 30px; padding: 0 8px; border-radius: 8px; font-size: 12px; }
.tickets a:hover { background: var(--panel-3); }
.tickets b { margin-left: auto; font-weight: 500; white-space: nowrap; font-variant-numeric: tabular-nums; }
.none { margin-top: 12px; }
@media (min-width: 1600px) { .now { grid-template-columns: 372px minmax(0, 1fr); } }
@media (min-width: 2000px) { .now { grid-template-columns: 440px minmax(0, 1fr); } }
@media (max-width: 1180px) {
  .now { display: flex; flex-direction: column; }
  .side { display: contents; }
  .attention { order: -1; }
  .feed { order: 1; flex: none; height: 330px; }
}
@media (max-width: 900px) { .minis { grid-template-columns: minmax(0, 1fr); max-height: none; } }
</style>
