<template>
  <!-- What needs a person, and nothing else. Each tile is coloured only when
       its number is not zero, so a quiet estate is a quiet row. -->
  <section class="grid grid-cols-2 gap-3 xl:grid-cols-4" aria-label="Needs a person">
    <button v-for="tile in tiles" :key="tile.id" type="button"
      class="group flex min-w-0 flex-col rounded-xl border px-4 text-left transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500 dark:focus-visible:ring-sky-400"
      :class="[
        wall ? 'py-4' : 'py-3',
        tile.hot ? [tone(tile.tone).border, tone(tile.tone).bg] : 'border-slate-200 bg-white hover:bg-slate-50 dark:border-slate-700/80 dark:bg-slate-900/60 dark:hover:bg-slate-800/60',
        tile.filter && active === tile.filter ? 'ring-2 ring-slate-400 dark:ring-slate-500' : '',
      ]"
      :disabled="!tile.filter"
      @click="tile.filter && $emit('filter', active === tile.filter ? 'all' : tile.filter)">
      <span class="flex items-center gap-2" :class="LABEL">
        <span class="h-2 w-2 flex-none rounded-full"
          :class="[tile.hot ? tone(tile.tone).fill : 'bg-teal-500 dark:bg-teal-400', tile.hot && tile.pulse ? 's1-pulse' : '']"></span>
        {{ tile.label }}
      </span>
      <span class="mt-1 font-mono font-extrabold leading-none tracking-tight tabular-nums"
        :class="[wall ? 'text-6xl 2xl:text-7xl' : 'text-5xl', tile.hot ? tone(tile.tone).text : 'text-slate-900 dark:text-slate-100']">
        {{ fmt(tile.value) }}
      </span>
      <span class="s1-clamp mt-2 text-slate-600 dark:text-slate-300" :class="wall ? 'text-base' : 'text-sm'">
        {{ tile.hot ? tile.hotText : tile.calmText }}
      </span>
    </button>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { tone, fmt, LABEL } from './s1'

const props = defineProps({
  queue: { type: Object, default: () => ({}) },
  agents: { type: Object, default: () => ({}) },
  threats: { type: Object, default: () => ({}) },
  newCount: { type: Number, default: 0 },
  newWindowMin: { type: Number, default: 10 },
  active: { type: String, default: 'all' },
  wall: { type: Boolean, default: false },
})
defineEmits(['filter'])

const names = (list, n) => {
  const xs = list || []
  if (!xs.length) return ''
  return xs.slice(0, n).join(', ') + (xs.length > n ? ` and ${xs.length - n} more` : '')
}

const tiles = computed(() => {
  const q = props.queue || {}, ag = props.agents || {}, th = props.threats || {}
  const reboot = q.rebootRequired || 0
  return [
    {
      id: 'needs', filter: 'needs', label: 'Needs action', tone: 'crit', pulse: true,
      value: q.needsAction || 0, hot: (q.needsAction || 0) > 0,
      hotText: 'Not mitigated and not marked benign. Something may still be on the machine.',
      calmText: 'Every open threat is mitigated or written off.',
    },
    {
      id: 'failed', filter: 'failed', label: 'Failed mitigations', tone: 'crit',
      value: q.failedMitigation || 0, hot: (q.failedMitigation || 0) > 0,
      hotText: 'A kill, quarantine or remediation did not succeed.' + (reboot ? ` ${fmt(reboot)} waiting on a reboot.` : ''),
      calmText: reboot ? `No failed actions. ${fmt(reboot)} waiting on a reboot.` : 'Every agent action succeeded.',
    },
    {
      id: 'infected', filter: 'infected', label: 'Infected agents', tone: 'crit',
      value: ag.infected || 0, hot: (ag.infected || 0) > 0,
      hotText: names(q.infectedEndpoints, 3) || 'Agents reporting themselves infected right now.',
      calmText: 'No agent reports itself infected.',
    },
    {
      id: 'new', filter: 'new', label: `New, last ${props.newWindowMin} min`, tone: 'warn', pulse: true,
      value: props.newCount, hot: props.newCount > 0,
      hotText: `Just landed. ${fmt(th.newToday)} detected today, ${fmt(th.newThisWeek)} this week.`,
      calmText: `${fmt(th.newToday)} detected today, ${fmt(th.newThisWeek)} this week.`,
    },
  ]
})
</script>

<style scoped>
.s1-clamp { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.s1-pulse { animation: s1-pulse 1.6s ease-in-out infinite; }
@keyframes s1-pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.25; } }
@media (prefers-reduced-motion: reduce) { .s1-pulse { animation: none; } }
</style>
