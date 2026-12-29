<template>
  <section :class="PANEL" aria-label="Open threats">
    <div :class="PANEL_HEAD">
      <span class="flex items-baseline gap-2">
        <span :class="LABEL">Open threats</span>
        <b class="font-mono text-base tabular-nums text-slate-900 dark:text-slate-100">{{ fmt(threats.length) }}</b>
      </span>
      <span class="truncate text-xs text-slate-500 dark:text-slate-400">
        Needs action first, then new, then newest
      </span>
    </div>

    <div v-if="!wall" class="flex flex-none flex-wrap items-center gap-2 border-b border-slate-200 px-3 py-2 dark:border-slate-700/80">
      <button v-for="f in FILTERS" :key="f.id" type="button"
        class="inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-sm font-medium transition-colors"
        :class="filter === f.id
          ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
          : 'text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800'"
        @click="$emit('update:filter', f.id)">
        {{ f.label }}
        <span class="font-mono text-xs tabular-nums opacity-70">{{ fmt(counts[f.id]) }}</span>
      </button>
      <input v-model="search" type="search" placeholder="Search endpoint, file, hash"
        class="ml-auto w-full min-w-[12rem] rounded-md border border-slate-200 bg-white px-2.5 py-1 text-sm text-slate-900 placeholder-slate-400 focus:border-sky-400 focus:outline-none dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100 dark:placeholder-slate-500 dark:focus:border-sky-500 sm:w-64" />
    </div>

    <ol ref="listEl" class="min-h-0 flex-1" :class="wall ? 'overflow-hidden' : 'overflow-y-auto'">
      <li v-for="th in rows" :key="th.id">
        <button type="button"
          class="s1-row relative grid w-full items-center gap-x-3 border-b border-slate-100 px-3 text-left transition-colors hover:bg-slate-50 focus:outline-none focus-visible:bg-slate-100 dark:border-slate-800 dark:hover:bg-slate-800/60 dark:focus-visible:bg-slate-800"
          :class="[
            wall ? 'h-16 overflow-hidden' : 'py-2',
            th._new ? 's1-new bg-violet-50 dark:bg-violet-900/20' : '',
          ]"
          @click="$emit('select', th)">
          <span class="absolute inset-y-0 left-0 w-1" :class="tone(th._state.tone).fill" aria-hidden="true"></span>
          <span class="flex min-w-0 flex-col gap-1">
            <span class="inline-flex w-max max-w-full items-center truncate rounded px-1.5 py-0.5 text-[11px] font-semibold ring-1 ring-inset"
              :class="tone(th._state.tone).chip">{{ th._state.short }}</span>
            <span v-if="th._new" class="inline-flex w-max items-center gap-1 rounded bg-violet-600 px-1.5 py-0.5 font-mono text-[10px] font-bold uppercase tracking-wider text-white dark:bg-violet-400 dark:text-slate-900">
              New {{ elapsed(th._seen, now) }}
            </span>
          </span>
          <span class="font-mono font-bold tabular-nums" :class="[ageTone(th), wall ? 'text-lg' : 'text-sm']"
            :title="`Detected ${stamp(th.createdAt)}`">{{ elapsed(toMs(th.createdAt), now) }}</span>
          <span class="min-w-0">
            <span class="block truncate font-mono font-semibold text-slate-900 dark:text-slate-100" :class="wall ? 'text-lg' : 'text-sm'">
              {{ th.endpoint || 'unknown host' }}
            </span>
            <span v-if="th.agentInfected" class="text-xs font-semibold text-rose-600 dark:text-rose-400">agent infected</span>
            <span v-else-if="th.os" class="block truncate text-xs text-slate-500 dark:text-slate-400">{{ th.os }}</span>
          </span>
          <span class="min-w-0">
            <span class="block truncate text-slate-800 dark:text-slate-200" :class="wall ? 'text-lg' : 'text-sm'" :title="th.name">{{ th.name }}</span>
            <span v-if="!wall && th.path" class="block truncate font-mono text-xs text-slate-500 dark:text-slate-400" :title="th.path">{{ shortPath(th.path) }}</span>
            <span v-if="(th.failedMitigations || []).length" class="block truncate text-xs font-semibold text-rose-600 dark:text-rose-400">
              {{ th.failedMitigations.join(', ') }}
            </span>
          </span>
          <span class="s1-hide-sm flex flex-col items-end text-right text-xs">
            <span class="font-semibold" :class="verdictTone(th)">{{ verdictText(th) }}</span>
            <span class="text-slate-500 dark:text-slate-400">{{ th.confidence || 'unrated' }}</span>
          </span>
        </button>
      </li>
      <li v-if="!rows.length" class="px-4 py-10 text-center text-sm text-slate-500 dark:text-slate-400">
        {{ threats.length ? 'Nothing matches this filter.' : 'Nothing is unresolved.' }}
      </li>
    </ol>

    <div class="flex flex-none items-center justify-between gap-3 border-t border-slate-200 px-4 py-2 text-xs text-slate-500 dark:border-slate-700/80 dark:text-slate-400">
      <span>
        <template v-if="wall && threats.length > rows.length">Top {{ fmt(rows.length) }} of {{ fmt(threats.length) }}. </template>
        <template v-else-if="!wall">Showing {{ fmt(rows.length) }} of {{ fmt(threats.length) }}. </template>
        <template v-if="truncated">The console has more than the dashboard holds.</template>
      </span>
      <a v-if="baseUrl && !wall" :href="`${baseUrl}/incidents/threats`" target="_blank" rel="noopener"
        class="inline-flex items-center gap-1 hover:text-slate-900 dark:hover:text-slate-100">
        Open in SentinelOne <ExternalLink class="h-3.5 w-3.5" />
      </a>
    </div>
  </section>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { ExternalLink } from 'lucide-vue-next'
import {
  tone, fmt, elapsed, toMs, stamp, stateOf, rankOf, isNew, shortPath,
  PANEL, PANEL_HEAD, LABEL,
} from './s1'

const props = defineProps({
  threats: { type: Array, default: () => [] },
  now: { type: Number, required: true },
  newWindowMs: { type: Number, default: 600000 },
  filter: { type: String, default: 'all' },
  truncated: { type: Boolean, default: false },
  baseUrl: { type: String, default: '' },
  wall: { type: Boolean, default: false },
})
defineEmits(['select', 'update:filter'])

const search = ref('')

const FILTERS = [
  { id: 'all', label: 'All' },
  { id: 'needs', label: 'Needs action' },
  { id: 'failed', label: 'Failed' },
  { id: 'new', label: 'New' },
  { id: 'in_progress', label: 'In progress' },
  { id: 'closeout', label: 'Awaiting close-out' },
  { id: 'infected', label: 'Infected' },
]

const matches = (th, id) => {
  switch (id) {
    case 'needs': return !!th.needsAction
    case 'failed': return (th.failedMitigations || []).length > 0
    case 'new': return th._new
    case 'in_progress': return th.state === 'in_progress'
    case 'closeout': return th.state === 'mitigated' || th.state === 'written_off'
    case 'infected': return !!th.agentInfected
    default: return true
  }
}

// Decorated once per tick so every row reads the same clock.
const decorated = computed(() => props.threats.map((th) => ({
  ...th,
  _state: stateOf(th),
  _new: isNew(th, props.now, props.newWindowMs),
  _seen: toMs(th.firstSeenAt),
  _rank: rankOf(th, props.now, props.newWindowMs),
})))

const counts = computed(() => {
  const out = {}
  for (const f of FILTERS) out[f.id] = decorated.value.filter(th => matches(th, f.id)).length
  return out
})

const rows = computed(() => {
  const q = search.value.trim().toLowerCase()
  // A wall cannot be clicked, so it ignores the filter and shows priority order.
  const filter = props.wall ? 'all' : props.filter
  const list = decorated.value.filter((th) => {
    if (!matches(th, filter)) return false
    if (!q || props.wall) return true
    return [th.name, th.endpoint, th.path, th.sha1, th.publisher, th.classification]
      .some(v => String(v || '').toLowerCase().includes(q))
  })
  list.sort((a, b) => a._rank - b._rank || toMs(b.createdAt) - toMs(a.createdAt))
  return props.wall ? list.slice(0, capacity.value) : list
})

// On the wall nothing scrolls, so the list shows as many fixed-height (h-16)
// rows as fit and the footer can say exactly how many are below.
const listEl = ref(null)
const capacity = ref(12)
let resizer = null
onMounted(() => {
  if (typeof ResizeObserver === 'undefined' || !listEl.value) return
  resizer = new ResizeObserver((entries) => {
    const h = entries[0] ? entries[0].contentRect.height : 0
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
    if (h > 0) capacity.value = Math.max(3, Math.floor(h / (4 * rem)))
  })
  resizer.observe(listEl.value)
})
onUnmounted(() => { if (resizer) resizer.disconnect() })

const DAY = 86400000
const ageTone = (th) => {
  const d = (props.now - toMs(th.createdAt)) / DAY
  if (th.needsAction && d >= 1) return 'text-rose-600 dark:text-rose-400'
  if (d >= 7) return 'text-slate-400 dark:text-slate-500'
  return 'text-slate-700 dark:text-slate-200'
}
// The console's own label when it sends one, else the code made readable.
// "No verdict" only when there really is none: the code alone is still a
// verdict, and hiding it made every true positive read as unreviewed.
const verdictText = (th) => {
  if (th.verdictLabel) return th.verdictLabel
  if (!th.verdict || th.verdict === 'undefined') return 'No verdict'
  const words = th.verdict.replace(/_/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}
const verdictTone = (th) => {
  if (th.verdict === 'true_positive') return 'text-rose-600 dark:text-rose-400'
  if (th.verdict === 'suspicious') return 'text-violet-600 dark:text-violet-300'
  return 'text-slate-600 dark:text-slate-300'
}
</script>

<style scoped>
.s1-row { grid-template-columns: 8.5rem 5.5rem minmax(0, 1fr) minmax(0, 1.4fr) 7rem; }
@media (max-width: 900px) {
  .s1-row { grid-template-columns: 7rem 4.5rem minmax(0, 1fr) minmax(0, 1fr); }
  .s1-hide-sm { display: none; }
}
/* A new row flashes on arrival, then holds a quiet tint for the rest of
   the new window. */
.s1-new { animation: s1-arrive 2.4s ease-out 3; }
@keyframes s1-arrive {
  0% { background-color: rgba(139, 92, 246, 0.45); }
  100% { background-color: rgba(139, 92, 246, 0.08); }
}
@media (prefers-reduced-motion: reduce) { .s1-new { animation: none; } }
</style>
