<template>
  <!-- The unresolved queue, split by what it actually needs. The console's
       "unresolved" figure is mostly contained threats nobody has closed, so it
       is never shown on its own: it always comes with this breakdown and a
       plain sentence saying what it means. -->
  <section :class="PANEL" aria-label="Unresolved queue">
    <div class="flex flex-col gap-3 px-4 py-3 lg:flex-row lg:items-center lg:gap-6">
      <div class="flex flex-none items-baseline gap-3">
        <span class="font-mono font-extrabold tabular-nums leading-none text-slate-900 dark:text-slate-100"
          :class="wall ? 'text-5xl' : 'text-4xl'">{{ fmt(total) }}</span>
        <span class="flex flex-col">
          <span class="text-sm font-semibold text-slate-800 dark:text-slate-200">unresolved in SentinelOne</span>
          <span class="text-xs text-slate-500 dark:text-slate-400">not the same as active</span>
        </span>
      </div>

      <div class="min-w-0 flex-1">
        <div class="flex h-4 w-full overflow-hidden rounded-md bg-slate-100 dark:bg-slate-800" role="img"
          :aria-label="segments.map(s => `${s.count} ${s.label}`).join(', ')">
          <span v-for="s in segments" :key="s.id" class="h-full transition-[width] duration-500"
            :class="tone(s.tone).fill" :style="{ width: pct(s.count) + '%' }"
            :data-tooltip="`${fmt(s.count)} ${s.label}`"></span>
        </div>
        <ul class="mt-2 flex flex-wrap gap-x-5 gap-y-1">
          <li v-for="s in segments" :key="s.id" class="flex items-center gap-1.5 text-sm"
            :class="wall ? 'text-base' : ''">
            <span class="h-2.5 w-2.5 flex-none rounded-sm" :class="tone(s.tone).fill"></span>
            <b class="font-mono tabular-nums" :class="s.count && s.hot ? tone(s.tone).text : 'text-slate-900 dark:text-slate-100'">{{ fmt(s.count) }}</b>
            <span class="text-slate-600 dark:text-slate-300">{{ s.label }}</span>
          </li>
        </ul>
      </div>
    </div>
    <p class="border-t border-slate-200 px-4 py-2 text-sm text-slate-600 dark:border-slate-700/80 dark:text-slate-300"
      :class="wall ? 'text-base' : ''">
      {{ sentence }}
      <span v-if="note" class="text-slate-500 dark:text-slate-400"> {{ note }}</span>
    </p>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { tone, fmt, PANEL } from './s1'

const props = defineProps({
  queue: { type: Object, default: () => ({}) },
  wall: { type: Boolean, default: false },
})

const held = computed(() => props.queue.held || 0)
// The console's own figure when it has one, so the number matches what an
// analyst sees when they log in; the rows held otherwise.
const total = computed(() => props.queue.consoleUnresolved || held.value)

const segments = computed(() => {
  const q = props.queue || {}
  return [
    { id: 'nm', label: 'not mitigated', count: q.notMitigated || 0, tone: 'crit', hot: true },
    { id: 'ip', label: 'in progress', count: q.inProgress || 0, tone: 'info' },
    { id: 'mi', label: 'mitigated, awaiting close-out', count: q.mitigated || 0, tone: 'ok' },
    { id: 'wo', label: 'marked benign or false positive, awaiting close-out', count: q.writtenOff || 0, tone: 'muted' },
  ]
})
const pct = (n) => (held.value > 0 ? (n / held.value) * 100 : 0)

const sentence = computed(() => {
  const q = props.queue || {}
  const base = 'SentinelOne keeps a threat unresolved until someone closes it, even after the agent has killed or quarantined it.'
  if (!held.value) return `${base} Nothing is unresolved right now.`
  const closeOut = q.awaitingClose || 0
  const live = q.notMitigated || 0
  const parts = [`${fmt(closeOut)} of these ${fmt(held.value)} are already contained or judged harmless and only need closing out`]
  parts.push(live ? `${fmt(live)} ${live === 1 ? 'is' : 'are'} not mitigated` : 'none is unmitigated')
  return `${base} ${parts.join('; ')}.`
})

const note = computed(() => {
  const q = props.queue || {}
  if (q.truncated) return `The split covers the newest ${fmt(held.value)} held by the dashboard.`
  if (q.consoleUnresolved && q.consoleUnresolved !== held.value) {
    return `The console summary says ${fmt(q.consoleUnresolved)}; the queue read holds ${fmt(held.value)}. They converge on the next refresh.`
  }
  return ''
})
</script>
