<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { CheckState } from '../lib/types'

defineProps<{
  label: string
  value: string | number
  of?: string | number
  sub?: string
  tone?: 'ok' | 'warn' | 'err' | ''
  to?: RouteLocationRaw
  /** Marks the stat whose filter is in use. */
  on?: boolean
  /** Fills the whole box with this state. */
  fill?: CheckState
}>()
</script>

<template>
  <component :is="to ? 'router-link' : 'div'" :to="to" class="stat" :class="[{ on }, fill && ['fill', fill]]">
    <span class="label cut">{{ label }}</span>
    <span class="value" :class="{ 't-err': !fill && tone === 'err' }">
      <Transition name="roll" mode="out-in"><b :key="String(value)">{{ value }}</b></Transition><i v-if="of !== undefined">of {{ of }}</i>
    </span>
    <span class="sub cut" :class="!fill && tone && `t-${tone}`">{{ sub || '\u00a0' }}</span>
    <slot />
  </component>
</template>

<style scoped>
.stat { background: var(--panel); padding: 11px 16px 10px; display: flex; flex-direction: column; min-width: 0; }
a.stat:hover { background: var(--panel-2); }
a.stat.on { background: var(--accent-faint); }
a.stat:focus-visible { outline-offset: -3px; border-radius: 12px; }
.label { font-size: 12px; line-height: 16px; color: var(--ink-2); }
.value { font-size: 18px; line-height: 26px; display: flex; align-items: baseline; gap: 5px; font-variant-numeric: tabular-nums; white-space: nowrap; }
.value b { font-weight: 600; display: inline-block; }
.value i { font-style: normal; font-size: 12px; line-height: 1; color: var(--ink-3); }
.sub { font-size: 12px; line-height: 16px; }
.sub:not([class*="t-"]) { color: var(--ink-3); }
/* The color comes from .fill, which is global and would lose to .stat above. */
.stat.fill { background: var(--rest); color: var(--ink-2); }
.stat.fill.ok { background: var(--go); color: var(--fill-ink); }
.stat.fill.warn, .stat.fill.stale { background: var(--slow); color: var(--slow-ink); }
.stat.fill.down { background: var(--stop); color: var(--fill-ink); }
a.stat.fill:hover { filter: brightness(1.07); }
.stat.fill > *, .stat.fill i { color: inherit; }
.roll-enter-active { transition: transform 0.14s ease-out, opacity 0.14s; }
.roll-leave-active { transition: transform 0.1s ease-in, opacity 0.1s; }
.roll-enter-from { transform: translateY(5px); opacity: 0; }
.roll-leave-to { transform: translateY(-5px); opacity: 0; }
</style>
