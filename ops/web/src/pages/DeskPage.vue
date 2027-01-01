<script setup lang="ts">
import { computed } from 'vue'
import { PhArrowSquareOut, PhCheckCircle, PhMagnifyingGlass } from '@phosphor-icons/vue'
import { now } from '../lib/live'
import { useLoad } from '../lib/load'
import { useQuery } from '../lib/query'
import { ago, brief, num, pct, plural, span } from '../lib/format'
import { deskSilence } from '../lib/sources'
import type { Desk, DeskRow, Ticket } from '../lib/types'
import Stat from '../parts/Stat.vue'
import StatStrip from '../parts/StatStrip.vue'
import Meter from '../parts/Meter.vue'
import Problem from '../parts/Problem.vue'
import Silent from '../parts/Silent.vue'
import Waiting from '../parts/Waiting.vue'
import DayBars from '../charts/DayBars.vue'
import VTable, { type Col } from '../parts/VTable.vue'

const { data: desk, error, reload } = useLoad<Desk>('/api/desk')
const board = useQuery('board'), period = useQuery('period', 'mtd'), who = useQuery('by', 'tech'), show = useQuery('show', 'all'), find = useQuery('q')
const p = computed(() => desk.value?.projects.find((x) => x.key === board.value) ?? desk.value?.projects[0])
const isDesk = computed(() => p.value === desk.value?.projects[0])
const sum = computed(() => desk.value?.summary)
const silence = computed(() => deskSilence(sum.value))
const today = computed(() => p.value?.periods.find((x) => x.id === 'today'))
const month = computed(() => p.value?.periods.find((x) => x.id === 'mtd'))
const chosen = computed(() => p.value?.periods.find((x) => x.id === period.value))

const soon = (t: Ticket) => !t.slaBreached && !t.slaPaused && !!t.slaBreachEpoch && t.slaBreachEpoch - now.value < 2 * 3_600_000
const over = computed(() => (p.value?.tickets ?? []).filter((t) => t.slaBreached).length)
const close = computed(() => (p.value?.tickets ?? []).filter(soon).length)
const title = computed(() => {
  if (!p.value) return 'Service desk'
  if (!isDesk.value) return `${plural(p.value.open, 'open item')} in ${p.value.name}`
  if (over.value) return `${plural(over.value, 'ticket is', 'tickets are')} past ${over.value === 1 ? 'its' : 'their'} SLA`
  return close.value ? `${plural(close.value, 'ticket runs', 'tickets run')} out within two hours` : 'No ticket is close to its SLA'
})
const line = computed(() => (p.value ? `${num(p.value.opened7)} opened and ${num(p.value.closed7)} closed in the last seven days.` : ''))
// Where the month should stand by tonight, if every day were a normal day.
const pace = computed(() => pct(desk.value?.monthDay ?? 0, desk.value?.monthDays ?? 1))
const urgent = computed(() => (sum.value?.urgent ?? []).slice(0, 7))
const clockText = (t: Ticket) => (t.slaBreachEpoch ? (t.slaBreachEpoch < now.value ? `${brief(now.value - t.slaBreachEpoch)} over` : `${span(t.slaBreachEpoch - now.value)} left`) : '')

const rows = computed<DeskRow[]>(() => ((who.value === 'site' ? chosen.value?.byLocation : chosen.value?.byTech) ?? []).filter((r) => r.bucket.closed > 0).sort((a, b) => b.bucket.closed - a.bucket.closed))
const most = computed(() => Math.max(1, ...rows.value.map((r) => r.bucket.closed)))

const tests: Record<string, [string, (t: Ticket) => boolean]> = {
  all: ['All open', () => true],
  nobody: ['Nobody assigned', (t) => !t.assignee],
  over: ['Past SLA', (t) => t.slaBreached],
  soon: ['Out within two hours', soon],
  waiting: ['Waiting for the customer', (t) => /customer/i.test(t.status)],
  high: ['High priority', (t) => /^high/i.test(t.priority)],
}
const scoped = computed(() => (p.value?.tickets ?? []).filter((t) => !find.value || `${t.key} ${t.summary} ${t.assignee} ${t.status}`.toLowerCase().includes(find.value.toLowerCase())))
const chips = computed(() => Object.entries(tests).map(([id, [text, test]]) => ({ id, text, n: scoped.value.filter(test).length })).filter((c) => c.n || c.id === 'all' || c.id === show.value))
const tickets = computed(() => scoped.value.filter((tests[show.value] ?? tests.all)[1]))
const prio = (t: Ticket) => ['highest', 'high', 'medium', 'low', 'lowest'].indexOf(t.priority.toLowerCase())
const cols = computed<Col<Ticket>[]>(() => [
  { key: 'key', label: 'Ticket', width: '106px', sort: (t) => t.key },
  { key: 'summary', label: 'What', width: '240px', sort: (t) => t.summary },
  { key: 'assignee', label: 'Who', width: '150px', drop: 2, sort: (t) => t.assignee },
  { key: 'status', label: 'Status', width: '170px', drop: 3, sort: (t) => t.status },
  { key: 'priority', label: 'Priority', width: '92px', drop: 4, sort: prio },
  { key: 'age', label: 'Open for', width: '92px', right: true, drop: 1, sort: (t) => -Date.parse(t.created), desc: true },
  ...(isDesk.value ? [{ key: 'clock', label: 'SLA clock', width: '130px', right: true, sort: (t: Ticket) => (t.slaPaused ? 1e15 : t.slaBreachEpoch || 2e15) }] : []),
])
const openTicket = (t: Ticket) => window.open(`${sum.value?.baseUrl}/browse/${t.key}`, '_blank', 'noopener')
</script>

<template>
  <div class="page">
    <header class="page-head">
      <div><h1>{{ title }}</h1><p>{{ line || '\u00a0' }}</p></div>
      <div v-if="desk && desk.projects.length > 1" class="page-actions">
        <div class="segments" role="group" aria-label="Board"><button v-for="(x, i) in desk.projects" :key="x.key" :aria-pressed="p === x" @click="board = i ? x.key : ''">{{ x.name }}</button></div>
      </div>
    </header>
    <Problem v-if="error" :text="error" :stale="!!desk" @again="reload" />
    <Waiting v-if="!desk && !error" :heights="[76, 260, 320]" />
    <div v-else-if="silence" class="sec"><Silent :why="silence" /></div>

    <template v-if="desk && p && sum && !silence">
      <StatStrip>
        <Stat label="Open" :value="num(p.open)" :sub="p.opened7 > p.closed7 ? `${p.opened7 - p.closed7} more than a week ago` : p.opened7 < p.closed7 ? `${p.closed7 - p.opened7} fewer than a week ago` : 'Same as a week ago'" />
        <Stat label="Nobody assigned" :value="num(p.unassigned)" :sub="p.unassigned ? 'Waiting for an owner' : 'Everything has an owner'" :tone="p.unassigned ? 'warn' : ''" :to="{ query: { ...$route.query, show: 'nobody' } }" />
        <template v-if="isDesk">
          <Stat label="Past SLA" :value="num(over)" :sub="close ? `${close} more within two hours` : 'No more within two hours'" :tone="over ? 'err' : close ? 'warn' : ''" :to="{ query: { ...$route.query, show: 'over' } }" />
          <Stat v-if="month" label="SLA kept this month" :value="month.slaPct >= 0 ? `${Math.round(month.slaPct)}%` : 'No data'" :sub="p.targetSla ? `The goal is ${Math.round(p.targetSla)}%` : ''" :tone="month.slaPct >= 0 && p.targetSla && month.slaPct < p.targetSla ? 'warn' : ''" />
          <Stat v-if="month" label="First answer" :value="month.bucket.frtMedianMs ? span(month.bucket.frtMedianMs) : 'No data'" sub="Typical ticket, this month" />
          <Stat v-if="month" label="Solved in" :value="month.bucket.resMedianMs ? span(month.bucket.resMedianMs) : 'No data'" sub="Typical time on the desk" />
        </template>
        <Stat v-if="today" label="Closed today" :value="num(today.bucket.closed)" :of="p.targetDay ? Math.round(p.targetDay) : undefined" :sub="p.targetDay ? 'on a normal day' : `${today.bucket.opened} opened`" />
      </StatStrip>

      <div class="grid stretch two">
        <section class="sec">
          <div class="sec-head"><h2>Opened and closed</h2><div class="legend end"><span><i class="key" style="background: var(--c2)" />Opened</span><span><i class="key" style="background: var(--c1)" />Closed</span></div></div>
          <div class="sec-body">
            <DayBars :days="p.trend as never" beside :height="196" :series="[{ key: 'created', name: 'Opened', color: 'var(--c2)' }, { key: 'resolved', name: 'Closed', color: 'var(--c1)' }]" />
            <div v-if="p.targetMonth && month" class="month">
              <p><b>{{ num(month.bucket.closed) }}</b> closed this month of about {{ num(Math.round(p.targetMonth)) }}<span>Day {{ desk.monthDay }} of {{ desk.monthDays }}</span></p>
              <Meter :value="pct(month.bucket.closed, p.targetMonth)" :mark="pace" :label="`${month.bucket.closed} of ${Math.round(p.targetMonth)} closed, the mark is where a normal month stands today`" />
              <p class="ink3">{{ pct(month.bucket.closed, p.targetMonth) >= pace ? 'Ahead of' : 'Behind' }} a normal month. The mark is where one stands today.</p>
            </div>
          </div>
        </section>
        <section v-if="isDesk" class="sec">
          <div class="sec-head"><h2>Do these first</h2><span class="facts">Soonest to run out on top</span></div>
          <ol v-if="urgent.length" class="urgent">
            <li v-for="t in urgent" :key="t.key"><a :href="`${sum.baseUrl}/browse/${t.key}`" target="_blank" rel="noopener">
              <span class="w"><b class="cut">{{ t.summary }}</b><span class="cut">{{ t.key }}, {{ t.assignee || 'nobody assigned' }}</span></span>
              <span class="pill" :class="t.slaBreached ? 'err' : 'warn'">{{ clockText(t) }}</span>
            </a></li>
          </ol>
          <div v-else class="empty"><PhCheckCircle :size="28" /><b>No ticket is close to its SLA</b><span>Tickets show here two hours before they run out.</span></div>
        </section>
        <section v-else class="sec">
          <div class="sec-head"><h2>By status</h2></div>
          <ul class="urgent"><li v-for="s in p.byStatus" :key="s.name"><div><span>{{ s.name }}</span><b class="num end">{{ s.count }}</b></div></li></ul>
        </section>
      </div>

      <section v-if="chosen" class="sec">
        <div class="sec-head">
          <h2>Who closed what</h2>
          <div class="segments" role="group" aria-label="Group by"><button :aria-pressed="who === 'tech'" @click="who = 'tech'">By person</button><button :aria-pressed="who === 'site'" @click="who = 'site'">By site</button></div>
          <div class="end segments" role="group" aria-label="Period"><button v-for="x in p.periods" :key="x.id" :aria-pressed="period === x.id" @click="period = x.id">{{ x.id === 'mtd' ? 'This month' : x.label }}</button></div>
        </div>
        <div v-if="rows.length" class="scroll-x">
          <table class="table">
            <thead><tr><th>{{ who === 'site' ? 'Site' : 'Person' }}</th><th style="width: 34%">Closed</th><th class="r">Opened</th><th class="r">First answer</th><th class="r">On the desk</th><th class="r">SLA kept</th></tr></thead>
            <tbody><tr v-for="r in rows" :key="r.name">
              <td style="font-weight: 500">{{ r.name }}</td>
              <td><span class="len"><s><i :style="{ width: `${(100 * r.bucket.closed) / most}%` }" /></s><b class="num">{{ r.bucket.closed }}</b></span></td>
              <td class="r ink2">{{ r.bucket.opened }}</td>
              <td class="r">{{ r.bucket.frtMedianMs ? span(r.bucket.frtMedianMs) : '' }}</td>
              <td class="r">{{ r.bucket.resMedianMs ? span(r.bucket.resMedianMs) : '' }}</td>
              <td class="r"><span v-if="r.bucket.slaMet + r.bucket.slaBreach" :class="{ 't-warn': p.targetSla && r.slaPct < p.targetSla }">{{ Math.round(r.slaPct) }}%</span></td>
            </tr></tbody>
          </table>
        </div>
        <div v-else class="empty plain">Nothing was closed in this period yet.</div>
        <p class="foot">Times are for a typical ticket (the median). Time on the desk is how long a ticket was the desk's to solve, during business hours. It is not hours worked.</p>
      </section>

      <section class="sec">
        <div class="sec-head">
          <button v-for="c in chips" :key="c.id" class="chip" :aria-pressed="show === c.id" @click="show = c.id">{{ c.text }}<span class="n">{{ num(c.n) }}</span></button>
          <div class="end"><label class="field"><PhMagnifyingGlass :size="15" /><input v-model="find" placeholder="Ticket, person, words" aria-label="Find a ticket" size="18"></label></div>
        </div>
        <VTable v-if="tickets.length" :key="p.key" :rows="tickets" :cols="cols" :id="(t) => t.key" :sort-by="isDesk ? 'clock' : 'age'" :sort-down="!isDesk" @pick="openTicket">
          <template #key="{ row }"><span class="link num">{{ row.key }}</span></template>
          <template #summary="{ row }">{{ row.summary }}</template>
          <template #assignee="{ row }"><span v-if="row.assignee">{{ row.assignee }}</span><span v-else class="t-warn">Nobody</span></template>
          <template #status="{ row }"><span class="ink2">{{ row.status }}</span></template>
          <template #priority="{ row }"><span :class="{ 't-err': /^highest/i.test(row.priority), 't-warn': /^high$/i.test(row.priority), ink2: !/^high/i.test(row.priority) }">{{ row.priority }}</span></template>
          <template #age="{ row }"><span v-note="`Opened ${ago(Date.parse(row.created), now)}`" class="ink2">{{ brief(now - Date.parse(row.created)) }}</span></template>
          <template #clock="{ row }"><span v-if="row.slaPaused" class="ink3">Paused</span><span v-else :class="{ 't-err': row.slaBreached, 't-warn': soon(row) }">{{ clockText(row) }}</span></template>
        </VTable>
        <div v-else class="empty plain"><b>Nothing matches</b></div>
        <p v-if="sum.baseUrl" class="foot"><a class="link" :href="sum.baseUrl" target="_blank" rel="noopener">Open Jira <PhArrowSquareOut :size="12" style="display: inline; vertical-align: -1px" /></a></p>
      </section>
    </template>
  </div>
</template>

<style scoped>
.two { grid-template-columns: minmax(0, 1.7fr) minmax(0, 1fr); }
.month { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--line); display: grid; gap: 8px; }
.month p { display: flex; gap: 5px; color: var(--ink-2); }
.month p span { margin-left: auto; color: var(--ink-3); font-size: 12px; }
.month b { color: var(--ink); font-weight: 600; }
.month .ink3 { font-size: 12px; color: var(--ink-3); }
.urgent { padding: 0 8px 8px; }
.urgent li > * { display: flex; align-items: center; gap: 12px; padding: 6px 8px; border-radius: 8px; }
.urgent a:hover { background: var(--panel-3); }
.w { min-width: 0; flex: 1; }
.w > * { display: block; line-height: 17px; }
.w b { font-weight: 500; }
.w span { font-size: 12px; color: var(--ink-3); }
.end { margin-left: auto; }
.len { display: flex; align-items: center; gap: 8px; }
.len s { flex: 1; min-width: 0; }
.len i { display: block; height: 6px; border-radius: 0 3px 3px 0; background: var(--c1); min-width: 2px; }
.len b { font-weight: 500; width: 34px; }
.foot { padding: 10px 16px; font-size: 12px; color: var(--ink-3); border-top: 1px solid var(--line); }
td { white-space: nowrap; }
@media (max-width: 720px) { .len s { display: none; } }
@media (max-width: 1100px) { .two { grid-template-columns: minmax(0, 1fr); } }
</style>
