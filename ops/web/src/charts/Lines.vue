<script setup lang="ts">
import { computed, ref } from 'vue'
import { time } from '../lib/format'
import { useWidth } from '../lib/size'
import type { Point } from '../lib/types'

// Response times over a day. Where a check failed the line stops, and the
// foot of the chart is marked, so an outage is visible and not a low value.
const props = withDefaults(defineProps<{ series: { name: string; points: Point[] }[]; height?: number; unit?: string }>(), { height: 200, unit: 'ms' })
const colors = ['var(--c1)', 'var(--c2)', 'var(--c3)', 'var(--c4)']

const box = ref<HTMLElement | null>(null)
const width = useWidth(box)
const pad = { l: 34, r: 10, t: 10, b: 22 }
const plotH = computed(() => props.height - pad.t - pad.b)
const all = computed(() => props.series.flatMap((s) => s.points))
const t0 = computed(() => Math.min(...all.value.map((p) => p.t)))
const t1 = computed(() => Math.max(...all.value.map((p) => p.t)))
const top = computed(() => {
  // One spike must not flatten the day: fit the 99th percentile, clip the rest.
  const v = all.value.filter((p) => p.v !== null).map((p) => p.v!).sort((a, b) => a - b)
  const most = Math.max(4, (v[Math.floor(v.length * 0.99)] ?? 10) * 1.15)
  const step = [1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000].find((s) => most / s <= 4) ?? 5000
  return { max: Math.ceil(most / step) * step, step }
})
const ticks = computed(() => Array.from({ length: Math.round(top.value.max / top.value.step) + 1 }, (_, i) => i * top.value.step))
const x = (t: number) => pad.l + ((width.value - pad.l - pad.r) * (t - t0.value)) / Math.max(1, t1.value - t0.value)
const y = (v: number) => pad.t + plotH.value * (1 - Math.min(v, top.value.max) / top.value.max)

const lines = computed(() => props.series.map((s, i) => {
  let d = '', pen = false
  const gaps: [number, number][] = []
  s.points.forEach((p, n) => {
    if (p.v === null) {
      pen = false
      const last = gaps.at(-1), end = s.points[n + 1]?.t ?? p.t
      if (last && last[1] >= p.t) last[1] = end
      else gaps.push([p.t, end])
      return
    }
    d += `${pen ? 'L' : 'M'}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`
    pen = true
  })
  return { name: s.name, color: colors[i % 4], d, gaps }
}))
const hours = computed(() => {
  const step = (width.value > 620 ? 3 : 6) * 3_600_000
  const first = new Date(t0.value)
  first.setMinutes(0, 0, 0)
  const out: number[] = []
  for (let t = first.getTime(); t <= t1.value; t += 3_600_000) if (t >= t0.value && new Date(t).getHours() % (step / 3_600_000) === 0) out.push(t)
  return out.filter((t) => x(t) > pad.l + 14 && x(t) < width.value - 24)
})

const at = ref<number | null>(null)
function point(e: PointerEvent) {
  const px = e.clientX - box.value!.getBoundingClientRect().left
  const t = t0.value + ((px - pad.l) / (width.value - pad.l - pad.r)) * (t1.value - t0.value)
  at.value = Math.min(t1.value, Math.max(t0.value, t))
}
const near = computed(() => at.value === null ? [] : props.series.map((s, i) => {
  let best = s.points[0]
  for (const p of s.points) if (Math.abs(p.t - at.value!) < Math.abs(best.t - at.value!)) best = p
  return { name: s.name, color: colors[i % 4], p: best }
}).filter((n) => n.p))
</script>

<template>
  <div ref="box" class="chart" :style="{ height: `${height}px` }" @pointermove="point" @pointerleave="at = null">
    <div v-if="!all.length" class="empty plain" :style="{ height: '100%' }">Response times show here after the first checks.</div>
    <svg v-else :width="width" :height="height" role="img" :aria-label="`Response times over the last 24 hours for ${series.map((s) => s.name).join(' and ')}`">
      <template v-for="t in ticks" :key="t">
        <line :x1="pad.l" :x2="width - pad.r" :y1="Math.round(y(t)) + 0.5" :y2="Math.round(y(t)) + 0.5" stroke="var(--line)" />
        <text :x="pad.l - 8" :y="y(t) + 4" text-anchor="end">{{ t }}</text>
      </template>
      <text v-for="h in hours" :key="h" :x="x(h)" :y="height - 5" text-anchor="middle">{{ time(h).replace(':00', '') }}</text>
      <!-- Every band first, so one carrier's outage never hides the other's line. -->
      <template v-for="l in lines" :key="l.name">
        <g v-for="(g, n) in l.gaps" :key="n">
          <rect :x="x(g[0])" :y="pad.t" :width="Math.max(2, x(g[1]) - x(g[0]))" :height="plotH" fill="var(--err-soft)" />
          <text v-if="x(g[1]) - x(g[0]) > 90" class="gone" :x="(x(g[0]) + x(g[1])) / 2" :y="pad.t + 14" text-anchor="middle">{{ l.name }} down</text>
        </g>
      </template>
      <path v-for="l in lines" :key="l.name" :d="l.d" fill="none" :stroke="l.color" stroke-width="1.75" stroke-linejoin="round" stroke-linecap="round" />
      <template v-if="at !== null">
        <line :x1="x(near[0]?.p.t ?? at)" :x2="x(near[0]?.p.t ?? at)" :y1="pad.t" :y2="pad.t + plotH" stroke="var(--line-strong)" />
        <template v-for="n in near" :key="n.name"><circle v-if="n.p.v !== null" :cx="x(n.p.t)" :cy="y(n.p.v)" r="4" :fill="n.color" stroke="var(--panel)" stroke-width="2" /></template>
      </template>
    </svg>
    <div v-if="at !== null && near.length" class="tip" :style="{ left: `${x(near[0].p.t)}px`, top: '6px', transform: x(near[0].p.t) > width / 2 ? 'translateX(calc(-100% - 12px))' : 'translateX(12px)' }">
      <b>{{ time(near[0].p.t) }}</b>
      <div v-for="n in near" :key="n.name" class="row"><i class="key line" :style="{ background: n.color }" /><span>{{ n.name }}</span><span :class="{ 't-err': n.p.v === null }">{{ n.p.v === null ? 'No answer' : `${n.p.v} ${unit}` }}</span></div>
    </div>
  </div>
</template>

<style scoped>
.chart { position: relative; }
text { font-size: 11px; fill: var(--ink-3); font-variant-numeric: tabular-nums; }
text.gone { fill: var(--err); font-weight: 500; }
</style>
