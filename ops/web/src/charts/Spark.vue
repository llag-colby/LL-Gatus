<script setup lang="ts">
import { computed } from 'vue'

// The last 40 checks. A failed one is a red mark at the foot, not a low value.
const props = withDefaults(defineProps<{ values?: number[]; width?: number; height?: number }>(), { width: 120, height: 22 })
const shape = computed(() => {
  const v = props.values ?? [], good = v.filter((n) => n >= 0)
  const lo = Math.min(...good), hi = Math.max(...good), range = Math.max(hi - lo, lo * 0.5, 4)
  const step = props.width / Math.max(1, v.length - 1)
  let d = '', pen = false
  const bad: number[] = []
  v.forEach((n, i) => {
    if (n < 0) { pen = false; bad.push(i * step); return }
    d += `${pen ? 'L' : 'M'}${(i * step).toFixed(1)} ${(props.height - 3 - ((n - lo) / range) * (props.height - 6)).toFixed(1)}`
    pen = true
  })
  return { d, bad }
})
</script>

<template>
  <svg :width="width" :height="height" aria-hidden="true">
    <path :d="shape.d" fill="none" stroke="var(--ink-3)" stroke-width="1.25" stroke-linejoin="round" />
    <rect v-for="x in shape.bad" :key="x" :x="x - 1" :y="height - 8" width="2" height="6" rx="1" fill="var(--err-fill)" />
  </svg>
</template>
