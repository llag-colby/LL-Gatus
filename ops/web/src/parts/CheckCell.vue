<script setup lang="ts">
import { computed } from 'vue'
import { PhClockCountdown, PhPauseCircle, PhWarning, PhWarningOctagon } from '@phosphor-icons/vue'
import { now } from '../lib/live'
import { brief, sinceText } from '../lib/format'
import type { Check } from '../lib/types'

// One thing being watched, in a table cell. Fine is quiet. Trouble fills its
// cell, has an icon, and says what and for how long.
const props = defineProps<{ check?: Check; kind: 'link' | 'phones'; short?: boolean }>()

const c = computed(() => props.check)
const bad = computed(() => c.value && ['down', 'warn', 'stale'].includes(c.value.state))
const icon = computed(() => ({ down: PhWarningOctagon, warn: PhWarning, stale: PhClockCountdown })[c.value?.state as string])
const text = computed(() => {
  const k = c.value
  if (!k) return ''
  const n = k.counts ?? {}, since = k.since && !props.short ? ` ${brief(now.value - k.since)}` : ''
  if (k.state === 'off') return 'Paused'
  if (k.state === 'none') return 'Waiting'
  if (k.state === 'stale') return `No news${since}`
  if (k.state === 'down') return `Down${since}`
  if (props.kind === 'phones') return n.offline ? `${n.offline} off` : n.total ? String(n.total) : k.state === 'warn' ? 'Some off' : 'On'
  return k.ms >= 0 ? `${k.ms} ms` : 'No answer'
})
const note = computed(() => {
  const k = c.value
  if (!k) return ''
  const since = sinceText(k, now.value)
  if (k.state === 'stale') return `Nothing has been reported for ${since}`
  if (bad.value) return `${k.reason || 'In trouble'}${since ? `, for ${since}` : ''}`
  return k.host ?? ''
})
</script>

<template>
  <span v-if="!c" class="none" aria-label="Not monitored" />
  <span v-else v-note="note" class="cell" :class="[c.state, kind]">
    <component :is="icon" v-if="bad" :size="14" weight="bold" /><PhPauseCircle v-else-if="c.state === 'off'" :size="14" /><i v-else class="dot" :class="c.state" />
    <span v-if="kind === 'link'" class="isp cut">{{ c.isp || c.label }}</span>
    <span class="v">{{ text }}</span>
  </span>
</template>

<style scoped>
.cell { display: flex; align-items: center; gap: 7px; height: 26px; padding: 0 8px; margin: 0 -8px; border-radius: 7px; white-space: nowrap; min-width: 0; font-variant-numeric: tabular-nums; }
.v { color: var(--ink); }
.isp { color: var(--ink-2); }
.link .v { margin-left: auto; }
.down { background: var(--err-soft); color: var(--err); font-weight: 500; }
.warn { background: var(--warn-soft); color: var(--warn); font-weight: 500; }
.stale { background: var(--info-soft); color: var(--ink-2); font-weight: 500; }
.down .v, .down .isp { color: var(--err); }
.warn .v, .warn .isp { color: var(--warn); }
.stale .v, .off .v, .none .v { color: var(--ink-2); }
.none[aria-label] { display: block; width: 10px; height: 1.5px; border-radius: 1px; background: var(--line-strong); }
</style>
