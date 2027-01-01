<script setup lang="ts">
import { computed } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { num } from '../lib/format'

// Ranked bars, one color: the length is the message.
const props = defineProps<{ rows: { name: string; value: number; text?: string; to?: RouteLocationRaw; mono?: boolean }[]; label?: string }>()
const most = computed(() => Math.max(1, ...props.rows.map((r) => r.value)))
</script>

<template>
  <ul class="bars" :aria-label="label">
    <li v-for="r in rows" :key="r.name">
      <component :is="r.to ? 'router-link' : 'div'" :to="r.to">
        <span class="cut" :class="{ mono: r.mono }">{{ r.name }}</span><b>{{ r.text ?? num(r.value) }}</b>
        <i><u :style="{ width: `${(100 * r.value) / most}%` }" /></i>
      </component>
    </li>
  </ul>
</template>

<style scoped>
.bars { margin: 0 -8px; }
li > * { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 3px 10px; padding: 5px 8px 7px; border-radius: 8px; line-height: 17px; }
a:hover { background: var(--panel-3); }
b { font-weight: 500; font-variant-numeric: tabular-nums; }
i { grid-column: 1 / -1; height: 6px; border-radius: 3px; display: block; }
u { display: block; height: 100%; min-width: 3px; border-radius: 0 3px 3px 0; background: var(--c1); transition: width 0.24s ease-out; }
</style>
