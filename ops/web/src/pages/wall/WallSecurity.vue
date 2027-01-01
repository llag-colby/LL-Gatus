<script setup lang="ts">
import './wall.css'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PhShieldCheck } from '@phosphor-icons/vue'
import { now } from '../../lib/live'
import { useLoad } from '../../lib/load'
import { brief, num, pct, threatName, threatTone, threatWord } from '../../lib/format'
import { actNames, fleetOrder, fleetState, fleetWord } from '../../lib/fleet'
import { securitySilence } from '../../lib/sources'
import type { Machine, State } from '../../lib/types'
import DayBars from '../../charts/DayBars.vue'
import FleetMap from '../../charts/FleetMap.vue'
import Silent from '../../parts/Silent.vue'

const props = defineProps<{ state: State; em: number }>()
const { data: machines } = useLoad<Machine[]>('/api/security/machines', 60_000)
const s = computed(() => props.state.security)
const silence = computed(() => securitySilence(s.value))
const act = computed(() => actNames(s.value.act))
const names = computed(() => Object.fromEntries(props.state.sites.map((x) => [x.slug, x.name])))
const counts = computed(() => fleetOrder.map((f) => ({ f, n: (machines.value ?? []).filter((m) => fleetState(m, act.value, now.value) === f).length })))

const room = ref<HTMLElement | null>(null), size = ref({ w: 1200, h: 400 })
const plot = ref<HTMLElement | null>(null), plotH = ref(200)
const watcher = new ResizeObserver((all) => {
  for (const e of all) {
    if (e.target === plot.value) plotH.value = Math.floor(e.contentRect.height)
    else size.value = { w: e.contentRect.width, h: e.contentRect.height }
  }
})
onMounted(() => { if (room.value) watcher.observe(room.value); if (plot.value) watcher.observe(plot.value) })
onBeforeUnmount(() => watcher.disconnect())
// The largest square that still lets every computer fit.
const cell = computed(() => {
  const n = machines.value?.length || 1, blocks = props.state.sites.length + 1
  for (let c = Math.ceil(props.em * 2.4); c > 5; c--) {
    const rows = Math.floor((size.value.h / 2 - 2.6 * props.em) / c)
    if (rows >= 2 && (Math.ceil(n / rows) + blocks * 0.5) * c + blocks * 1.7 * props.em <= size.value.w * 1.72) return { c, rows }
  }
  return { c: 6, rows: 10 }
})
</script>

<template>
  <section v-if="silence" class="w-sec alone"><Silent :why="silence" wall /></section>
  <div v-show="!silence" class="sec-wall">
    <dl class="w-nums">
      <div><dt>Protected</dt><dd>{{ machines?.length ? `${pct(counts[3].n, machines.length)}%` : num(s.total) }}</dd></div>
      <div><dt>Online</dt><dd>{{ num(s.online) }}<i>of {{ num(s.total) }}</i></dd></div>
      <div><dt>Threats, 30 days</dt><dd>{{ num(s.found) }}</dd></div>
      <div><dt>Stopped without help</dt><dd>{{ pct(s.stopped, s.found) }}%</dd></div>
      <div><dt>Agent out of date</dt><dd>{{ num(s.outdated) }}</dd></div>
      <div v-if="s.critical >= 0"><dt>Critical CVEs</dt><dd>{{ num(s.critical) }}<i>on {{ num(s.criticalMachines) }}</i></dd></div>
    </dl>
    <section class="w-sec map">
      <h2>Every computer<span class="keys"><span v-for="c in counts" :key="c.f"><i :class="c.f" />{{ fleetWord[c.f] }} <b>{{ num(c.n) }}</b></span></span></h2>
      <div class="canvas"><div ref="room" class="room"><FleetMap v-if="machines?.length" :machines="machines" :names="names" :act="act" :now="now" :cell="cell.c" :rows="cell.rows" :scale="em / 11" /></div></div>
    </section>
    <div class="low">
      <section class="w-sec">
        <h2>Act on these</h2>
        <ul v-if="s.act.length" class="act-list">
          <li v-for="a in s.act.slice(0, 4)" :key="a.name"><span class="state"><span class="pill" :class="threatTone[a.state]">{{ threatWord[a.state] }}</span></span><span class="w"><b class="mono">{{ a.name }}</b><span class="cut">{{ [names[a.site ?? ''], ...new Set(a.threats.map(threatName))].filter(Boolean).slice(0, 2).join(', ') }}</span></span><time>{{ brief(now - a.newest) }}</time></li>
          <li v-if="s.act.length > 4" class="more">and {{ s.act.length - 4 }} more</li>
        </ul>
        <div v-else class="calm"><PhShieldCheck size="3.4em" /><b>Everything found was stopped</b></div>
      </section>
      <section class="w-sec">
        <h2>Threats found each day<span class="keys"><span><i style="background: var(--c1)" />Stopped</span><span><i class="act" />Needed a person</span></span></h2>
        <div class="pad"><div ref="plot" class="plot"><DayBars :days="s.days as never" :height="plotH" :scale="em / 11" :series="[{ key: 'stopped', name: 'Stopped', color: 'var(--c1)' }, { key: 'act', name: 'Needed a person', color: 'var(--err-fill)' }]" /></div></div>
      </section>
      <section class="w-sec">
        <h2>Patch first</h2>
        <ol v-if="s.patch.length" class="patch"><li v-for="(a, i) in s.patch.slice(0, 6)" :key="a.name"><span>{{ i + 1 }}</span><b class="cut">{{ a.name }}</b><span>{{ num(a.machines) }}</span></li></ol>
      </section>
    </div>
  </div>
</template>

<style scoped>
.alone { flex: 1; }
.sec-wall { flex: 1; min-height: 0; display: grid; grid-template-rows: auto minmax(0, 1.35fr) minmax(0, 1fr); gap: 1.1em; }
.keys { display: flex; gap: 1.5em; }
.keys span { display: inline-flex; align-items: center; gap: 0.5em; font-size: 1em !important; color: var(--ink-2) !important; }
.keys b { color: var(--ink); font-weight: 600; }
.keys i { width: 0.85em; height: 0.85em; border-radius: 0.2em; }
i.fine { background: var(--fleet-ok); } i.old { background: var(--warn-edge); } i.act { background: var(--err-fill); }
i.away { background: var(--panel); border: 1.5px solid var(--control-border); }
.canvas { flex: 1; min-height: 0; background: var(--canvas); border-top: 1px solid var(--line); padding: 1.1em 1.3em; }
.room { height: 100%; overflow: hidden; }
.low { display: grid; grid-template-columns: 1.15fr 1.35fr 0.95fr; gap: 1.1em; min-height: 0; }
.act-list { padding: 0 1.25em; }
.act-list li { display: flex; align-items: center; gap: 0.9em; height: 3.7em; border-top: 1px solid var(--line); }
.state { width: 9.2em; flex: none; }
.act-list .pill { font-size: 1em; height: 1.9em; border-radius: 1em; padding: 0 0.8em; }
.w { min-width: 0; flex: 1; }
.w b { display: block; font-size: 1.15em; font-weight: 600; }
.w span { display: block; color: var(--ink-3); }
.act-list time { font-size: 1.1em; color: var(--ink-2); }
.act-list .more { height: 2.4em; color: var(--ink-2); }
.calm { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 0.5em; color: var(--ok); }
.calm b { font-size: 1.25em; font-weight: 500; color: var(--ink); }
.pad { flex: 1; min-height: 0; padding: 0.2em 1.25em 0.9em; }
.plot { height: 100%; position: relative; }
.plot > * { position: absolute; inset: 0; }
.patch { padding: 0 1.25em; }
.patch li { display: flex; align-items: center; gap: 0.8em; height: 2.55em; border-top: 1px solid var(--line); font-size: 1.1em; font-variant-numeric: tabular-nums; }
.patch li > :first-child { color: var(--ink-3); }
.patch b { font-weight: 500; flex: 1; }
</style>
