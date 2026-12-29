<template>
  <aside v-if="threat" class="fixed inset-0 z-[60] flex justify-end bg-black/50 dark:bg-black/60" @click.self="$emit('close')">
    <div class="flex h-full w-full max-w-xl flex-col gap-4 overflow-y-auto border-l border-slate-200 bg-white px-5 pb-8 pt-4 text-slate-900 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100"
      role="dialog" aria-modal="true" :aria-label="t.name || 'Threat detail'">
      <div class="flex items-start gap-3">
        <div class="flex min-w-0 flex-1 flex-col items-start gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <span class="rounded px-2 py-0.5 text-xs font-semibold ring-1 ring-inset" :class="tone(state.tone).chip">{{ state.label }}</span>
            <span v-if="newNow" class="rounded bg-violet-600 px-2 py-0.5 font-mono text-[11px] font-bold uppercase tracking-wider text-white dark:bg-violet-400 dark:text-slate-900">New</span>
          </div>
          <h2 class="break-all text-lg font-bold">{{ t.name || 'Threat ' + t.id }}</h2>
          <p class="font-mono text-sm text-slate-500 dark:text-slate-400">{{ t.endpoint || 'unknown host' }}</p>
        </div>
        <button type="button" class="rounded-md p-2 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100"
          aria-label="Close" @click="$emit('close')">
          <X class="h-5 w-5" />
        </button>
      </div>

      <div v-if="(t.failedMitigations || []).length"
        class="flex items-center gap-2 rounded-lg border border-rose-300 bg-rose-50 px-3 py-2 text-sm text-rose-700 dark:border-rose-800 dark:bg-rose-900/30 dark:text-rose-300">
        <AlertTriangle class="h-4 w-4 flex-none" />
        <span>Action failed: <b>{{ t.failedMitigations.join(', ') }}</b></span>
      </div>
      <div v-else-if="t.needsAction"
        class="flex items-center gap-2 rounded-lg border border-rose-300 bg-rose-50 px-3 py-2 text-sm text-rose-700 dark:border-rose-800 dark:bg-rose-900/30 dark:text-rose-300">
        <AlertTriangle class="h-4 w-4 flex-none" />
        <span>Not mitigated and not marked benign. Check the machine.</span>
      </div>
      <div v-else-if="t.state === 'mitigated' || t.state === 'written_off'"
        class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-600 dark:border-slate-700 dark:bg-slate-800/60 dark:text-slate-300">
        Nothing left to do on the machine. This only needs resolving in SentinelOne.
      </div>

      <dl class="grid grid-cols-2 gap-x-5 gap-y-3 sm:grid-cols-3">
        <div v-for="f in facts" :key="f.l" class="min-w-0">
          <dt class="font-mono text-[10px] font-bold uppercase tracking-[0.12em] text-slate-500 dark:text-slate-400">{{ f.l }}</dt>
          <dd class="mt-0.5 truncate text-sm" :title="f.v">{{ f.v }}</dd>
        </div>
      </dl>

      <div v-if="t.path" class="flex flex-col gap-1">
        <h4 class="font-mono text-[10px] font-bold uppercase tracking-[0.14em] text-slate-500 dark:text-slate-400">Path</h4>
        <code class="break-all rounded-md bg-slate-100 px-2 py-1.5 font-mono text-xs dark:bg-slate-800">{{ t.path }}</code>
      </div>
      <div v-if="t.sha1" class="flex flex-col gap-1">
        <h4 class="font-mono text-[10px] font-bold uppercase tracking-[0.14em] text-slate-500 dark:text-slate-400">SHA1</h4>
        <code class="break-all rounded-md bg-slate-100 px-2 py-1.5 font-mono text-xs dark:bg-slate-800">{{ t.sha1 }}</code>
      </div>

      <div class="flex flex-col gap-2">
        <h4 class="font-mono text-[10px] font-bold uppercase tracking-[0.14em] text-slate-500 dark:text-slate-400">Timeline</h4>
        <p v-if="loading" class="text-sm text-slate-500 dark:text-slate-400">Loading...</p>
        <pre v-else-if="error" class="whitespace-pre-wrap break-words rounded-md bg-rose-50 px-3 py-2 font-mono text-xs text-rose-700 dark:bg-rose-900/30 dark:text-rose-300">{{ error }}</pre>
        <ol v-else-if="timeline.length" class="flex flex-col gap-2">
          <li v-for="(e, i) in timeline" :key="i" class="border-l-2 border-sky-400 pl-3 dark:border-sky-500">
            <span class="block font-mono text-xs tabular-nums text-slate-500 dark:text-slate-400">{{ stamp(e.at) }}</span>
            <span class="block text-sm">{{ e.primary }}</span>
            <span v-if="e.secondary" class="block break-all text-xs text-slate-500 dark:text-slate-400">{{ e.secondary }}</span>
          </li>
        </ol>
        <p v-else class="text-sm text-slate-500 dark:text-slate-400">No timeline recorded.</p>
      </div>

      <a v-if="baseUrl && t.id" :href="`${baseUrl}/incidents/threats/${encodeURIComponent(t.id)}/overview`" target="_blank" rel="noopener"
        class="mt-auto inline-flex items-center gap-1.5 text-sm text-slate-600 hover:text-slate-900 dark:text-slate-300 dark:hover:text-slate-100">
        Open in SentinelOne <ExternalLink class="h-3.5 w-3.5" />
      </a>
    </div>
  </aside>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import { X, AlertTriangle, ExternalLink } from 'lucide-vue-next'
import { tone, stateOf, stamp, elapsed, toMs, isNew } from './s1'

const props = defineProps({
  // A queue row, or a stub ({ id, name, stub: true }) when opened from the activity feed
  // for a threat that is not in the open queue. The detail fetch fills in
  // the rest either way.
  threat: { type: Object, default: null },
  baseUrl: { type: String, default: '' },
  now: { type: Number, required: true },
  newWindowMs: { type: Number, default: 600000 },
})
defineEmits(['close'])

const detail = ref(null)
const timeline = ref([])
const loading = ref(false)
const error = ref('')
let seq = 0

watch(() => props.threat && props.threat.id, async (id) => {
  const mine = ++seq
  detail.value = null
  timeline.value = []
  error.value = ''
  if (!id) return
  loading.value = true
  try {
    const res = await fetch(`/api/v1/s1/threat/${encodeURIComponent(id)}`, { cache: 'no-store' })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const body = await res.json()
    if (mine !== seq) return
    if (body.ok) {
      detail.value = body.threat || null
      timeline.value = body.timeline || []
    } else {
      error.value = body.error || 'Could not read this threat.'
    }
  } catch (e) {
    if (mine === seq) error.value = `Could not reach the dashboard (${e.message || e}).`
  } finally {
    if (mine === seq) loading.value = false
  }
}, { immediate: true })

// The live row first, then anything the fresh detail read adds. The row keeps
// firstSeenAt, which only the poller knows.
// A stub from the feed only contributes its id and a placeholder name.
const t = computed(() => {
  const row = props.threat || {}
  const d = detail.value || {}
  if (row.stub) return { ...d, id: row.id, name: d.name || row.name }
  return { ...d, ...row, ...pickFresh(d) }
})
const pickFresh = (d) => {
  const out = {}
  for (const k of ['state', 'status', 'statusLabel', 'mitigation', 'mitigationLabel', 'verdict', 'verdictLabel', 'failedMitigations', 'needsAction', 'agentInfected']) {
    if (d[k] !== undefined) out[k] = d[k]
  }
  return out
}
const state = computed(() => stateOf(t.value))
const newNow = computed(() => isNew(t.value, props.now, props.newWindowMs))

const facts = computed(() => {
  const x = t.value
  const created = toMs(x.createdAt)
  return [
    { l: 'Open for', v: created ? elapsed(created, props.now) : 'unknown' },
    { l: 'Detected', v: stamp(x.createdAt) },
    { l: 'First seen here', v: x.firstSeenAt ? stamp(x.firstSeenAt) : 'before last restart' },
    { l: 'Status', v: x.statusLabel || x.status || 'unknown' },
    { l: 'Mitigation', v: x.mitigationLabel || x.mitigation || 'unknown' },
    { l: 'Verdict', v: x.verdictLabel || x.verdict || 'none' },
    { l: 'Confidence', v: x.confidence || 'unrated' },
    { l: 'Classification', v: x.classification || 'none' },
    { l: 'Detection', v: [x.detectionType, ...(x.engines || [])].filter(Boolean).join(', ') || 'unknown' },
    { l: 'OS', v: x.os || 'unknown' },
    { l: 'Agent', v: x.agentVersion || 'unknown' },
    { l: 'Publisher', v: x.publisher || 'none' },
  ]
})
</script>
