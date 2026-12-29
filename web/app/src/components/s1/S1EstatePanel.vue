<template>
  <!-- Reference detail, below the fold and off the wall. All-time estate
       facets from the slow tier, plus where the open queue sits. -->
  <section class="flex flex-col gap-3" aria-label="Estate detail">
    <div class="flex items-baseline justify-between gap-3">
      <h3 :class="LABEL">Estate detail</h3>
      <span class="text-xs text-slate-500 dark:text-slate-400">
        All-time counts, refreshed every {{ slowEvery }}<template v-if="slowAt">, last {{ slowAt }}</template>
      </span>
    </div>
    <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <S1Donut v-for="d in donuts" :key="d.title" :title="d.title" sub="all time" centre-label="threats"
        :rows="d.rows" :palette="d.rows.map(r => colourFor(r.name))" />
    </div>
    <div class="grid gap-3 lg:grid-cols-2">
      <div v-for="list in lists" :key="list.title" :class="PANEL">
        <div :class="PANEL_HEAD">
          <span :class="LABEL">{{ list.title }}</span>
          <span class="text-xs text-slate-500 dark:text-slate-400">{{ list.sub }}</span>
        </div>
        <ul class="flex flex-col gap-1.5 px-4 py-3">
          <li v-for="r in list.rows" :key="r.name" class="grid grid-cols-[minmax(0,12rem)_minmax(0,1fr)_3rem] items-center gap-3 text-sm">
            <span class="truncate font-mono text-slate-800 dark:text-slate-200" :title="r.name">{{ r.name }}</span>
            <span class="h-2 rounded bg-slate-100 dark:bg-slate-800">
              <span class="block h-full rounded bg-slate-500 dark:bg-slate-400" :style="{ width: r.pct + '%' }"></span>
            </span>
            <b class="text-right font-mono tabular-nums text-slate-900 dark:text-slate-100">{{ fmt(r.count) }}</b>
          </li>
          <li v-if="!list.rows.length" class="text-sm text-slate-500 dark:text-slate-400">Nothing open.</li>
        </ul>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import S1Donut from '@/components/S1Donut.vue'
import { fmt, ago, PANEL, PANEL_HEAD, LABEL } from './s1'

const props = defineProps({
  snap: { type: Object, default: () => ({}) },
  dark: { type: Boolean, default: false },
  now: { type: Number, required: true },
})

// A state keeps one colour on every chart: "not mitigated" is rose
// everywhere, or the page teaches the wrong reflex.
const LIGHT = { rose: '#e11d48', violet: '#7c3aed', sky: '#0284c7', teal: '#0d9488', slate: '#94a3b8', ink: '#475569' }
const DARK = { rose: '#fb7185', violet: '#a78bfa', sky: '#38bdf8', teal: '#2dd4bf', slate: '#64748b', ink: '#cbd5e1' }
const BY_NAME = {
  'not mitigated': 'rose', mitigated: 'teal', 'marked as benign': 'slate',
  'true positive': 'rose', 'false positive': 'slate', suspicious: 'violet', undefined: 'ink',
  ransomware: 'rose', malware: 'violet', general: 'sky',
  malicious: 'rose',
}
const colourFor = (name) => {
  const pal = props.dark ? DARK : LIGHT
  return pal[BY_NAME[String(name || '').toLowerCase()] || 'slate']
}

const donuts = computed(() => [
  { title: 'Mitigation', rows: props.snap.allMitigation || [] },
  { title: 'Analyst verdict', rows: props.snap.allVerdict || [] },
  { title: 'Classification', rows: props.snap.allClassification || [] },
  { title: 'Confidence', rows: props.snap.allConfidence || [] },
])

const bars = (rows) => {
  const list = rows || []
  const peak = Math.max(1, ...list.map(r => r.count || 0))
  return list.map(r => ({ ...r, pct: ((r.count || 0) / peak) * 100 }))
}
const lists = computed(() => [
  { title: 'Most affected endpoints', sub: 'open threats per machine', rows: bars(props.snap.byEndpoint) },
  { title: 'Open by OS', sub: 'open queue', rows: bars(props.snap.byOs) },
])

const slowEvery = computed(() => {
  const s = (props.snap.tiers && props.snap.tiers.slow && props.snap.tiers.slow.intervalSeconds) || 300
  return s % 60 === 0 ? `${s / 60} min` : `${s}s`
})
const slowAt = computed(() => {
  const at = props.snap.tiers && props.snap.tiers.slow && props.snap.tiers.slow.updatedAt
  return at ? ago(at, props.now) : ''
})
</script>
