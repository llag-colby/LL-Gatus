<script setup lang="ts">
import { computed, ref } from 'vue'
import { date, dayName, num, plainDay } from '../lib/format'
import { useWidth } from '../lib/size'

// One bar per day, stacked. The newest day is at the right.
const props = withDefaults(defineProps<{
  days: { date: string; [key: string]: number | string }[]
  series: { key: string; name: string; color: string }[]
  height?: number
  /** Without axes, for small panels. */
  bare?: boolean
  /** Draws the series side by side on one scale, not stacked. */
  beside?: boolean
  /** Larger text, for the TV wall. */
  scale?: number
}>(), { height: 180, scale: 1 })

const box = ref<HTMLElement | null>(null)
const width = useWidth(box)
const pad = computed(() => (props.bare ? { l: 0, r: 0, t: 2, b: 0 } : { l: 26 * props.scale, r: 2, t: 8, b: 22 * props.scale }))
const plotW = computed(() => width.value - pad.value.l - pad.value.r)
const plotH = computed(() => props.height - pad.value.t - pad.value.b)

const top = computed(() => {
  const most = Math.max(1, ...props.days.map((d) => {
    const v = props.series.map((s) => Number(d[s.key]))
    return props.beside ? Math.max(...v) : v.reduce((a, b) => a + b, 0)
  }))
  if (props.bare) return most
  const step = [1, 2, 5, 10, 20, 50, 100, 200, 500, 1000].find((s) => most / s <= 4) ?? 2000
  return Math.ceil(most / step) * step
})
const ticks = computed(() => {
  const n = top.value <= 4 ? top.value : 4
  const step = [1, 2, 5, 10, 20, 50, 100, 200, 500, 1000].find((s) => top.value / s <= n) ?? 2000
  return Array.from({ length: Math.floor(top.value / step) + 1 }, (_, i) => i * step)
})
const slot = computed(() => plotW.value / Math.max(1, props.days.length))
const barW = computed(() => Math.min(24 * props.scale, Math.max(2, slot.value - (slot.value > 12 ? 4 : 2))))
const y = (v: number) => pad.value.t + plotH.value * (1 - v / top.value)

/** A bar with a rounded top and a flat foot. */
function bar(x: number, w: number, from: number, to: number, round: boolean) {
  const y1 = y(to), y0 = y(from), r = round ? Math.min(3, w / 2, y0 - y1) : 0
  return `M${x} ${y0}V${y1 + r}Q${x} ${y1} ${x + r} ${y1}H${x + w - r}Q${x + w} ${y1} ${x + w} ${y1 + r}V${y0}Z`
}
const shapes = computed(() => props.days.map((d, i) => {
  const x = pad.value.l + i * slot.value + (slot.value - barW.value) / 2
  const parts = props.series.map((s) => ({ s, v: Number(d[s.key]) })).filter((p) => p.v > 0)
  if (props.beside) {
    const w = Math.max(1.5, (barW.value - 2) / props.series.length)
    return parts.map((p) => ({ color: p.s.color, d: bar(x + props.series.indexOf(p.s) * (w + 2), w, 0, p.v, true) }))
  }
  let sum = 0
  return parts.map((p, n) => {
    const from = sum
    sum += p.v
    // A 2 px gap between stacked parts, when the part is tall enough to lose it.
    const gap = n > 0 && y(from) - y(sum) > 4 ? (2 * top.value) / plotH.value : 0
    return { color: p.s.color, d: bar(x, barW.value, from + gap, sum, n === parts.length - 1) }
  })
}))
const marks = computed(() => {
  const every = Math.max(1, Math.ceil((64 * props.scale) / slot.value)), last = props.days.length - 1
  return props.days.map((d, i) => ({ i, text: i === last ? 'Today' : date(plainDay(d.date)) })).filter(({ i }) => (last - i) % every === 0)
})

const at = ref(-1)
function point(e: PointerEvent) {
  const x = e.clientX - box.value!.getBoundingClientRect().left - pad.value.l
  at.value = Math.min(props.days.length - 1, Math.max(0, Math.floor(x / slot.value)))
}
const tipLeft = computed(() => pad.value.l + (at.value + 0.5) * slot.value)
const summary = computed(() => props.series.map((s) => `${s.name}: ${num(props.days.reduce((n, d) => n + Number(d[s.key]), 0))}`).join(', '))
</script>

<template>
  <div ref="box" class="chart" :style="{ height: `${height}px`, '--t': `${11 * scale}px` }" @pointermove="point" @pointerleave="at = -1">
    <svg :width="width" :height="height" :viewBox="`0 0 ${width} ${height}`" role="img" :aria-label="`By day, last ${days.length} days. ${summary}`">
      <g v-if="!bare">
        <template v-for="t in ticks" :key="t">
          <line :x1="pad.l" :x2="width - pad.r" :y1="Math.round(y(t)) + 0.5" :y2="Math.round(y(t)) + 0.5" stroke="var(--line)" />
          <text :x="pad.l - 8" :y="y(t) + 4 * scale" text-anchor="end">{{ t }}</text>
        </template>
        <text v-for="m in marks" :key="m.i" :x="pad.l + (m.i + 0.5) * slot" :y="height - 5" :text-anchor="m.i === days.length - 1 ? 'end' : 'middle'" :dx="m.i === days.length - 1 ? slot / 2 : 0">{{ m.text }}</text>
      </g>
      <rect v-if="at >= 0" :x="pad.l + at * slot" :y="pad.t" :width="slot" :height="plotH" fill="var(--panel-3)" />
      <template v-for="(parts, i) in shapes" :key="i"><path v-for="(p, n) in parts" :key="n" :d="p.d" :fill="p.color" /></template>
    </svg>
    <div v-if="at >= 0" class="tip" :style="{ left: `${tipLeft}px`, bottom: `${height - pad.t}px`, transform: `translate(${tipLeft < 90 ? '-20%' : tipLeft > width - 90 ? '-85%' : '-50%'}, -2px)` }">
      <b>{{ dayName(plainDay(days[at].date)) }}</b>
      <div v-for="s in series" :key="s.key" class="row"><i class="key" :style="{ background: s.color }" /><span>{{ s.name }}</span><span>{{ num(Number(days[at][s.key])) }}</span></div>
    </div>
  </div>
</template>

<style scoped>
.chart { position: relative; }
@media print { .chart { height: auto !important; } }
text { font-size: var(--t); fill: var(--ink-3); font-variant-numeric: tabular-nums; }
</style>
