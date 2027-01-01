<script setup lang="ts">
import './wall.css'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PhCheckCircle } from '@phosphor-icons/vue'
import { now } from '../../lib/live'
import { useLoad } from '../../lib/load'
import { brief, num, pct } from '../../lib/format'
import { deskSilence } from '../../lib/sources'
import type { Desk, State, Ticket } from '../../lib/types'
import DayBars from '../../charts/DayBars.vue'
import Meter from '../../parts/Meter.vue'
import Silent from '../../parts/Silent.vue'

const props = defineProps<{ state: State; em: number }>()
const { data: desk } = useLoad<Desk>('/api/desk')
const d = computed(() => props.state.desk)
const silence = computed(() => deskSilence(d.value))
const p = computed(() => desk.value?.projects[0])
const techs = computed(() => (p.value?.periods.find((x) => x.id === 'today')?.byTech ?? []).filter((r) => r.bucket.closed).sort((a, b) => b.bucket.closed - a.bucket.closed))
const most = computed(() => Math.max(1, ...techs.value.map((r) => r.bucket.closed)))
const clock = (t: Ticket) => (t.slaBreachEpoch ? (t.slaBreachEpoch < now.value ? `${brief(now.value - t.slaBreachEpoch)} over` : `${brief(t.slaBreachEpoch - now.value)} left`) : '')

const box = ref<HTMLElement | null>(null), plot = ref<HTMLElement | null>(null), rows = ref(8), plotH = ref(240)
const ROW = 3.7
const watcher = new ResizeObserver((all) => {
  for (const e of all) {
    if (e.target === plot.value) plotH.value = Math.floor(e.contentRect.height)
    else rows.value = Math.max(1, Math.floor(e.contentRect.height / (ROW * props.em)))
  }
})
onMounted(() => { if (box.value) watcher.observe(box.value); if (plot.value) watcher.observe(plot.value) })
onBeforeUnmount(() => watcher.disconnect())
</script>

<template>
  <section v-if="silence" class="w-sec alone"><Silent :why="silence" wall /></section>
  <div v-show="!silence" class="desk-wall">
    <dl class="w-nums">
      <div><dt>Open</dt><dd>{{ num(d.open) }}</dd></div>
      <div><dt>Nobody assigned</dt><dd :class="{ 't-warn': d.unassigned }">{{ d.unassigned }}</dd></div>
      <div><dt>Past SLA</dt><dd :class="{ 't-err': d.breached }">{{ d.breached }}</dd></div>
      <div><dt>Out within two hours</dt><dd :class="{ 't-warn': d.dueSoon }">{{ d.dueSoon }}</dd></div>
      <div><dt>Closed today</dt><dd>{{ d.closedToday }}<i v-if="d.targetDay">of {{ Math.round(d.targetDay) }}</i></dd></div>
      <div v-if="d.slaPct >= 0"><dt>SLA kept this month</dt><dd>{{ Math.round(d.slaPct) }}%</dd></div>
    </dl>
    <div class="cols">
      <section class="w-sec">
        <h2>Do these first</h2>
        <div ref="box" class="list">
          <ul v-if="d.urgent.length"><li v-for="t in d.urgent.slice(0, rows)" :key="t.key" :style="{ height: `${ROW}em` }"><span class="w"><b class="cut">{{ t.summary }}</b><span class="cut">{{ t.key }}, {{ t.assignee || 'nobody assigned' }}</span></span><span class="pill" :class="t.slaBreached ? 'err' : 'warn'">{{ clock(t) }}</span></li></ul>
          <div v-else class="calm"><PhCheckCircle size="4em" /><b>No ticket is close to its SLA</b></div>
        </div>
      </section>
      <div class="right">
        <section class="w-sec">
          <h2>Opened and closed<span class="keys"><span><i style="background: var(--c2)" />Opened</span><span><i style="background: var(--c1)" />Closed</span></span></h2>
          <div class="pad"><div ref="plot" class="plot"><DayBars v-if="p" :days="p.trend as never" beside :height="plotH" :scale="em / 11" :series="[{ key: 'created', name: 'Opened', color: 'var(--c2)' }, { key: 'resolved', name: 'Closed', color: 'var(--c1)' }]" /></div></div>
        </section>
        <section class="w-sec">
          <h2>Closed today<span v-if="d.targetMonth">{{ num(d.closedMonth) }} this month</span></h2>
          <ul v-if="techs.length" class="techs"><li v-for="r in techs.slice(0, 8)" :key="r.name"><span class="cut">{{ r.name }}</span><Meter :value="pct(r.bucket.closed, most)" /><b>{{ r.bucket.closed }}</b></li></ul>
          <p v-else class="none">Nobody has closed a ticket yet today.</p>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.alone { flex: 1; }
.desk-wall { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 1.1em; }
.cols { flex: 1; min-height: 0; display: grid; grid-template-columns: 1fr 1.15fr; gap: 1.1em; }
.right { display: grid; grid-template-rows: minmax(0, 1.15fr) minmax(0, 1fr); gap: 1.1em; min-height: 0; }
.list { flex: 1; min-height: 0; overflow: hidden; padding: 0 1.25em; }
.list li { display: flex; align-items: center; gap: 1em; border-top: 1px solid var(--line); }
.w { min-width: 0; flex: 1; }
.w b { display: block; font-size: 1.2em; font-weight: 500; }
.w span { display: block; color: var(--ink-3); }
.pill { font-size: 1.1em; height: 1.9em; border-radius: 1em; padding: 0 0.8em; }
.calm { height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 0.5em; color: var(--ok); }
.calm b { font-size: 1.3em; font-weight: 500; color: var(--ink); }
.keys { display: flex; gap: 1.5em; }
.keys span { display: inline-flex; align-items: center; gap: 0.5em; font-size: 1em !important; color: var(--ink-2) !important; }
.keys i { width: 0.85em; height: 0.85em; border-radius: 0.2em; }
.pad { flex: 1; min-height: 0; padding: 0.2em 1.25em 0.9em; }
.plot { height: 100%; position: relative; }
.plot > * { position: absolute; inset: 0; }
.techs { flex: 1; min-height: 0; padding: 0 1.25em 0.8em; display: flex; flex-direction: column; justify-content: space-evenly; }
.techs li { display: grid; grid-template-columns: 11em minmax(0, 1fr) 2.4em; align-items: center; gap: 1em; font-size: 1.15em; }
.techs b { text-align: right; font-weight: 600; font-variant-numeric: tabular-nums; }
.techs :deep(.meter) { height: 0.6em; border-radius: 0.3em; }
.none { padding: 0 1.25em; font-size: 1.15em; color: var(--ink-3); }
</style>
