<template>
  <section :class="PANEL" aria-label="Fleet and detections">
    <div :class="PANEL_HEAD">
      <span :class="LABEL">Fleet</span>
      <span class="font-mono text-xs tabular-nums text-slate-500 dark:text-slate-400">{{ fmt(agents.total) }} agents</span>
    </div>
    <div class="flex flex-col gap-3 px-4 py-3">
      <div class="flex items-end justify-between gap-4">
        <div>
          <span class="font-mono font-extrabold leading-none tabular-nums" :class="[wall ? 'text-5xl' : 'text-4xl', onlineTone]">
            {{ onlinePct }}<span class="text-xl text-slate-400 dark:text-slate-500">%</span>
          </span>
          <span class="ml-2 text-sm text-slate-600 dark:text-slate-300">online</span>
        </div>
        <dl class="grid grid-cols-3 gap-x-4 text-right">
          <div v-for="s in stats" :key="s.l">
            <dt class="text-[11px] uppercase tracking-wider text-slate-500 dark:text-slate-400">{{ s.l }}</dt>
            <dd class="font-mono text-base font-bold tabular-nums" :class="s.hot ? 'text-violet-600 dark:text-violet-300' : 'text-slate-900 dark:text-slate-100'">{{ s.v }}</dd>
          </div>
        </dl>
      </div>
      <div class="h-2 w-full overflow-hidden rounded bg-slate-100 dark:bg-slate-800" role="img"
        :aria-label="`${agents.online || 0} of ${agents.total || 0} agents online`">
        <div class="h-full rounded transition-[width] duration-500" :class="onlineFill" :style="{ width: onlinePct + '%' }"></div>
      </div>

      <div v-if="bars.length">
        <div class="mb-1 flex items-baseline justify-between text-xs text-slate-500 dark:text-slate-400">
          <span :class="LABEL">Detections, {{ bars.length }} days</span>
          <span class="font-mono tabular-nums">avg {{ avg }} / day</span>
        </div>
        <div class="flex items-end gap-[3px]" :class="wall ? 'h-20' : 'h-16'" role="img"
          :aria-label="`${fmt(threats.newThisWeek)} detections this week`">
          <div v-for="d in bars" :key="d.date" class="flex h-full min-w-0 flex-1 flex-col justify-end"
            :data-tooltip="`${d.date}: ${d.n} detected`">
            <div class="w-full rounded-t-sm"
              :class="d.today ? 'bg-slate-900 dark:bg-slate-100' : d.spike ? 'bg-violet-500 dark:bg-violet-400' : 'bg-slate-300 dark:bg-slate-600'"
              :style="{ height: Math.max(d.pct, d.n ? 6 : 2) + '%' }"></div>
          </div>
        </div>
        <div class="mt-1 flex justify-between font-mono text-xs tabular-nums text-slate-500 dark:text-slate-400">
          <span>{{ fmt(threats.newToday) }} today</span>
          <span>{{ fmt(threats.newThisWeek) }} this week</span>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { fmt, PANEL, PANEL_HEAD, LABEL } from './s1'

const props = defineProps({
  agents: { type: Object, default: () => ({}) },
  threats: { type: Object, default: () => ({}) },
  trend: { type: Array, default: () => [] },
  wall: { type: Boolean, default: false },
})

const onlinePct = computed(() => {
  const a = props.agents
  return a.total > 0 ? Math.round((a.online / a.total) * 100) : 0
})
const onlineTone = computed(() => (onlinePct.value >= 75 ? 'text-slate-900 dark:text-slate-100' : 'text-violet-600 dark:text-violet-300'))
const onlineFill = computed(() => (onlinePct.value >= 75 ? 'bg-teal-500 dark:bg-teal-400' : 'bg-violet-500 dark:bg-violet-400'))

const stats = computed(() => {
  const a = props.agents
  return [
    { l: 'Offline', v: fmt(a.offline), hot: false },
    { l: 'Out of date', v: fmt(a.outOfDate), hot: false },
    { l: 'Licences', v: a.totalLicenses ? `${fmt(a.activeLicenses)}/${fmt(a.totalLicenses)}` : 'n/a', hot: a.totalLicenses > 0 && a.activeLicenses / a.totalLicenses >= 0.95 },
  ]
})

const avg = computed(() => {
  const s = props.trend.map(p => p.created || 0)
  return s.length ? (s.reduce((x, y) => x + y, 0) / s.length).toFixed(1) : '0'
})
const bars = computed(() => {
  const s = props.trend
  const peak = Math.max(1, ...s.map(p => p.created || 0))
  const mean = s.length ? s.reduce((x, p) => x + (p.created || 0), 0) / s.length : 0
  return s.map((p, i) => ({
    date: p.date, n: p.created || 0, today: i === s.length - 1,
    pct: ((p.created || 0) / peak) * 100,
    // Only a day well over the period's norm earns a colour.
    spike: mean > 0 && (p.created || 0) >= mean * 2 && (p.created || 0) >= 5,
  }))
})
</script>
