<script setup lang="ts">
import { computed } from 'vue'
import { hideNote, showNote } from '../lib/note'
import { dayName, uptime } from '../lib/format'
import { now } from '../lib/live'

// Thirty days, today at the right. A good day is a short quiet tick. A day
// with trouble is full height, so it stands out without its color too.
const props = withDefaults(defineProps<{ strip?: number[]; step?: number; height?: number; days?: number; plain?: boolean }>(), { step: 5, height: 18, days: 30 })
const strip = computed(() => (props.strip ?? []).slice(-props.days))

const kind = (v: number) => (v < 0 ? 'none' : v >= 0.9995 ? 'good' : v >= 0.98 ? 'bump' : 'bad')
const ticks = computed(() => strip.value.map((v, i) => {
  const k = kind(v), h = k === 'good' || k === 'none' ? Math.round(props.height * 0.56) : props.height
  return { k, x: i * props.step, y: (props.height - h) / 2, h }
}))
const label = computed(() => {
  const bad = strip.value.filter((v) => v >= 0 && v < 0.9995).length
  return bad ? `${bad} of the last ${props.days} days had an outage` : `No outages in the last ${props.days} days`
})

function point(e: PointerEvent) {
  const box = (e.currentTarget as Element).getBoundingClientRect()
  const i = Math.min(props.days - 1, Math.max(0, Math.floor((e.clientX - box.left) / (box.width / props.days))))
  const v = strip.value[i] ?? -1
  const w = box.width / props.days
  const down = v >= 0 && v < 0.9995 ? `, down about ${Math.max(1, Math.round((1 - v) * 1440))} min` : ''
  showNote(`${dayName(now.value - (props.days - 1 - i) * 86_400_000)}: ${v < 0 ? 'no checks' : uptime(v)}${down}`, { left: box.left + i * w, width: w, top: box.top, bottom: box.bottom })
}
</script>

<template>
  <svg v-if="strip.length" class="days" :class="{ plain }" :width="days * step - 2" :height="height" role="img" :aria-label="label" @pointermove="point" @pointerleave="hideNote">
    <rect width="100%" height="100%" fill="transparent" />
    <rect v-for="t in ticks" :key="t.x" :class="t.k" :x="t.x" :y="t.y" :width="step - 2" :height="t.h" rx="1.5" />
  </svg>
  <span v-else :class="{ ink3: !plain }">No history yet</span>
</template>

<style scoped>
.good { fill: var(--fleet-ok); }
.bump { fill: var(--warn-edge); }
.bad { fill: var(--err-fill); }
.none { fill: var(--line); }
/* On a box that is already red, yellow or green: the text color, paler when fine. */
.plain rect[class] { fill: currentColor; }
.plain .good { opacity: 0.5; }
.plain .none { opacity: 0.2; }
</style>
