<script setup lang="ts">
import { computed } from 'vue'
import { PhPrinter } from '@phosphor-icons/vue'
import { useLoad } from '../lib/load'
import { useQuery } from '../lib/query'
import { date, num, pct, plainDay, plural, span, uptime } from '../lib/format'
import type { Report } from '../lib/types'
import Problem from '../parts/Problem.vue'
import Waiting from '../parts/Waiting.vue'
import DayBars from '../charts/DayBars.vue'

const days = useQuery('days', '30')
const { data: r, error, reload } = useLoad<Report>(() => `/api/report?days=${days.value}`, 60_000)

const sites = computed(() => {
  const by = new Map<string, Report['links']>()
  for (const l of r.value?.links ?? []) by.set(l.site, [...(by.get(l.site) ?? []), l])
  return [...by].map(([name, links]) => ({ name, slug: links[0].slug, links, down: links.reduce((n, l) => n + l.downMs, 0), worst: Math.min(...links.map((l) => (l.up < 0 ? 1 : l.up))) })).sort((a, b) => a.worst - b.worst)
})
const outages = computed(() => (r.value?.links ?? []).reduce((n, l) => n + l.outages, 0))
const month = computed(() => r.value?.desk?.periods.find((p) => p.id === 'mtd'))
const opened = computed(() => (r.value?.desk?.trend ?? []).slice(-Number(days.value)).reduce((n, d) => n + d.created, 0))
const closed = computed(() => (r.value?.desk?.trend ?? []).slice(-Number(days.value)).reduce((n, d) => n + d.resolved, 0))
const worstLink = computed(() => [...(r.value?.links ?? [])].filter((l) => l.up >= 0).sort((a, b) => a.up - b.up)[0])
// A bar from 95 to 100 percent: on a full scale every link looks the same.
const width = (v: number) => (v < 0 ? 0 : Math.max(2, ((v - 0.95) / 0.05) * 100))
const print = () => window.print()
</script>

<template>
  <div class="page report">
    <header class="page-head">
      <div><h1>The last {{ days }} days</h1><p v-if="r">{{ date(plainDay(r.from)) }} to {{ date(plainDay(r.to)) }}. Long-Lewis IT: network, security and service desk.</p></div>
      <div class="page-actions no-print">
        <div class="segments" role="group" aria-label="Period"><button :aria-pressed="days === '7'" @click="days = '7'">7 days</button><button :aria-pressed="days === '30'" @click="days = '30'">30 days</button></div>
        <button class="btn main" @click="print"><PhPrinter :size="16" />Print or save as PDF</button>
      </div>
    </header>
    <Problem v-if="error" :text="error" :stale="!!r" @again="reload" />
    <Waiting v-if="!r && !error" :heights="[130, 420]" />
    <template v-if="r">
      <section class="sec sum">
        <div><h2>Network</h2><p>Sites were connected <b>{{ uptime(r.sitesUp) }}</b> of the time. Single links dropped <b>{{ plural(outages, 'time') }}</b><template v-if="worstLink && worstLink.up < 0.9995">, {{ worstLink.site }}'s {{ worstLink.isp || worstLink.label }} the most at {{ uptime(worstLink.up) }}</template>.</p></div>
        <div v-if="r.security.known"><h2>Security</h2><p><b>{{ num(r.threats) }}</b> threats were found and <b>{{ pct(r.stopped, r.threats) }}%</b> were stopped without help. {{ r.security.act.length ? `${plural(r.security.act.length, 'computer still needs', 'computers still need')} someone.` : 'Nothing is left to act on.' }}</p></div>
        <div v-if="r.desk && r.desk.trend.length"><h2>Service desk</h2><p><b>{{ num(opened) }}</b> tickets were opened and <b>{{ num(closed) }}</b> closed.<template v-if="month && month.slaPct >= 0"> This month the SLA was kept on <b>{{ Math.round(month.slaPct) }}%</b>.</template></p></div>
      </section>

      <div class="grid stretch two">
        <section class="sec">
          <div class="sec-head"><h2>Internet links</h2><span class="facts">Worst first. Bars run from 95 to 100 percent.</span></div>
          <div class="scroll-x"><table class="table">
            <thead><tr><th>Site</th><th>Carrier</th><th class="bar">Uptime</th><th class="r" /><th class="r">Outages</th><th class="r">Down</th><th class="r long">Longest</th></tr></thead>
            <tbody v-for="s in sites" :key="s.slug">
              <tr v-for="(l, i) in s.links" :key="l.label">
                <td style="font-weight: 500">{{ i ? '' : s.name }}</td><td class="ink2">{{ l.isp || l.label }}</td>
                <td class="bar"><i><u :class="{ low: l.up < 0.99 && l.up >= 0 }" :style="{ width: `${width(l.up)}%` }" /></i></td>
                <td class="r">{{ uptime(l.up) }}</td><td class="r">{{ l.outages || '' }}</td><td class="r">{{ l.downMs ? span(l.downMs) : '' }}</td><td class="r ink2 long">{{ l.longestMs ? span(l.longestMs) : '' }}</td>
              </tr>
            </tbody>
          </table></div>
        </section>

        <div class="grid stack">
          <section v-if="r.carriers.length" class="sec">
            <div class="sec-head"><h2>Carriers</h2></div>
            <table class="table"><thead><tr><th>Carrier</th><th class="r">Links</th><th class="r">Uptime</th><th class="r">Outages</th><th class="r">Down</th></tr></thead>
              <tbody><tr v-for="c in r.carriers" :key="c.name"><td style="font-weight: 500">{{ c.name }}</td><td class="r ink2">{{ c.links }}</td><td class="r">{{ uptime(c.up) }}</td><td class="r">{{ c.outages || '' }}</td><td class="r">{{ c.downMs ? span(c.downMs) : '' }}</td></tr></tbody></table>
          </section>
          <section v-if="r.security.known" class="sec">
            <div class="sec-head"><h2>Threats found each day</h2><div class="legend end"><span><i class="key" style="background: var(--c1)" />Stopped</span><span><i class="key" style="background: var(--err-fill)" />Needed a person</span></div></div>
            <div class="sec-body">
              <DayBars :days="r.daily as never" :height="150" :series="[{ key: 'stopped', name: 'Stopped', color: 'var(--c1)' }, { key: 'act', name: 'Needed a person', color: 'var(--err-fill)' }]" />
              <dl class="numbers">
                <div><dt>Computers watched</dt><dd>{{ num(r.security.total) }}</dd></div>
                <div><dt>Agents out of date</dt><dd>{{ num(r.security.outdated) }}</dd></div>
                <div v-if="r.security.critical >= 0"><dt>Computers with a critical vulnerability</dt><dd>{{ num(r.security.criticalMachines) }}</dd></div>
                <div v-if="r.security.licTotal"><dt>SentinelOne licences</dt><dd>{{ num(r.security.licUsed) }} of {{ num(r.security.licTotal) }}</dd></div>
              </dl>
            </div>
          </section>
          <section v-if="r.desk" class="sec">
            <div class="sec-head"><h2>Tickets opened and closed</h2><div class="legend end"><span><i class="key" style="background: var(--c2)" />Opened</span><span><i class="key" style="background: var(--c1)" />Closed</span></div></div>
            <div class="sec-body">
              <DayBars :days="r.desk.trend.slice(-Number(days)) as never" beside :height="150" :series="[{ key: 'created', name: 'Opened', color: 'var(--c2)' }, { key: 'resolved', name: 'Closed', color: 'var(--c1)' }]" />
              <dl v-if="month" class="numbers">
                <div><dt>Typical first answer this month</dt><dd>{{ month.bucket.frtMedianMs ? span(month.bucket.frtMedianMs) : 'No data' }}</dd></div>
                <div><dt>Typical time on the desk this month</dt><dd>{{ month.bucket.resMedianMs ? span(month.bucket.resMedianMs) : 'No data' }}</dd></div>
                <div><dt>Still open</dt><dd>{{ num(r.desk.open) }}</dd></div>
              </dl>
            </div>
          </section>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.sum { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); }
.sum > div { padding: 16px 18px; border-right: 1px solid var(--line); margin-right: -1px; }
.sum h2 { font-size: 12px; font-weight: 500; color: var(--ink-3); margin-bottom: 4px; }
.sum p { font-size: 15px; line-height: 23px; color: var(--ink-2); text-wrap: pretty; }
.sum b { color: var(--ink); font-weight: 600; }
.two { grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr); }
.stack { align-content: start; }
td { white-space: nowrap; }
.table tbody td { border-bottom: 0; height: 30px; }
.table tbody tr:last-child td { border-bottom: 1px solid var(--line); }
.table tbody:last-of-type tr:last-child td { border-bottom: 0; }
.bar { width: 22%; }
.bar i { display: block; height: 6px; border-radius: 3px; background: var(--panel-3); }
.bar u { display: block; height: 100%; border-radius: 3px; background: var(--ok-edge); }
.bar u.low { background: var(--warn-edge); }
.numbers { margin-top: 12px; }
.numbers div { display: flex; justify-content: space-between; min-height: 24px; align-items: center; }
.numbers dt { color: var(--ink-2); }
.numbers dd { font-weight: 500; font-variant-numeric: tabular-nums; }
@media (max-width: 1100px) { .two { grid-template-columns: minmax(0, 1fr); } .long { display: none; } }
@media (max-width: 720px) { .bar { display: none; } .sum > div { border-right: 0; margin: 0; padding-block: 12px; } .sum > div + div { border-top: 1px solid var(--line); } }
@media print {
  @page { margin: 12mm; }
  .two { grid-template-columns: minmax(0, 1fr); }
  .sum { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .sum > div { padding: 12px 14px; }
  .sum p { font-size: 13px; line-height: 19px; }
  .table tbody td { height: 25px; }
}
</style>
