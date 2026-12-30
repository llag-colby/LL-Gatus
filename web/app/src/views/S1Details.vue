<template>
  <div :class="[T.ground, 'font-[Roboto,\'Segoe_UI\',system-ui,sans-serif]', wall ? 'h-screen overflow-hidden' : 'min-h-screen']">
    <div :class="['flex flex-col gap-4', wall ? 'h-full p-6' : 'px-6 pt-4 pb-8']">

      <!-- Header. A div, not <header>: wall mode hides every header element. -->
      <div class="flex flex-none flex-wrap items-center gap-3">
        <router-link v-if="!wall" to="/" :class="[T.iconBtn, T.focus]" aria-label="Back to dashboard" data-tooltip="Back to dashboard">
          <ArrowLeft class="h-4 w-4" />
        </router-link>
        <span class="h-7 w-7 flex-none bg-contain bg-center bg-no-repeat" :style="{ backgroundImage: `url(${s1Icon})` }" aria-hidden="true"></span>
        <div class="min-w-0">
          <h1 :class="[T.ink, wall ? 'text-[26px]' : 'text-[20px]', 'font-semibold leading-tight']">SentinelOne</h1>
          <p :class="[T.ink3, 'truncate text-[12px]']">{{ subtitle }}</p>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <span :class="[TONE[feedState.tone].soft, TONE[feedState.tone].text, 'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 font-medium', wall ? 'text-[15px]' : 'text-[12px]']"
            :data-tooltip="feedState.title">
            <span :class="[TONE[feedState.tone].fill, 'h-1.5 w-1.5 rounded-full']"></span>{{ feedState.label }}
          </span>
          <button v-if="!wall" type="button" :class="[T.iconBtn, T.focus]" aria-label="Refresh" data-tooltip="Refresh now" @click="fetchMetrics">
            <RefreshCw class="h-4 w-4" :class="loading ? 'animate-spin' : ''" />
          </button>
          <a v-if="!wall && snap.baseUrl" :href="snap.baseUrl" target="_blank" rel="noopener" :class="[T.btn, T.focus]">
            <ExternalLink class="h-4 w-4" />Console
          </a>
        </div>
      </div>

      <!-- Not connected -->
      <div v-if="loaded && !snap.configured" :class="[T.surface, 'flex flex-col items-center gap-2 px-6 py-14 text-center']">
        <ShieldOff :class="[T.ink3, 'h-7 w-7']" />
        <p :class="[T.ink, 'text-[14px] font-semibold']">SentinelOne is not connected</p>
        <p :class="[T.ink3, 'text-[12px]']">Set S1_BASE_URL and S1_API_TOKEN on the server.</p>
      </div>

      <template v-else>
        <!-- Console unreachable: said where the content is, with the age of what is shown. -->
        <div v-if="ready && !snap.ok" :class="[TONE.err.soft, 'flex flex-none items-center gap-3 rounded-[14px] px-4 py-2.5']">
          <AlertTriangle :class="[TONE.err.text, 'h-4 w-4 flex-none']" />
          <span :class="[TONE.err.text, 'text-[13px] font-medium']">Can't reach SentinelOne. Showing data from {{ dataAgeLabel }}.</span>
          <span :class="[T.ink3, 'min-w-0 flex-1 truncate text-[12px]']" :data-tooltip="snap.error">{{ snap.error }}</span>
          <button v-if="!wall" type="button" :class="[T.btn, T.focus]" @click="fetchMetrics">Try again</button>
        </div>

        <!-- Stats: one strip, hairline dividers. -->
        <div v-if="ready" :class="[T.surface, 'grid flex-none grid-cols-2 overflow-hidden md:grid-cols-3 xl:grid-cols-5']">
          <component :is="s.filter && !wall ? 'button' : 'div'" v-for="(s, i) in stats" :key="s.id"
            type="button" @click="s.filter && !wall && setFilter(filter === s.filter ? 'all' : s.filter)"
            :data-tooltip="s.tip || null"
            :class="['flex min-w-0 flex-col items-start px-4 py-3 text-left', T.focus,
              i > 0 ? ['border-l', T.line] : '',
              s.filter && !wall ? T.hover : '',
              filter === s.filter && !wall ? 'bg-[#f3f7ff] dark:bg-[#1c2f53]/50' : '']">
            <span :class="[T.ink2, wall ? 'text-[15px]' : 'text-[12px]']">{{ s.label }}</span>
            <span :class="[s.tone ? TONE[s.tone].text : T.ink, wall ? 'text-[40px]' : 'text-[22px]', 'font-semibold leading-tight tabular-nums']">{{ s.value }}</span>
            <div v-if="s.split" :class="[T.track, 'my-1 flex h-1.5 w-full max-w-[12rem] overflow-hidden rounded-full']">
              <div v-for="seg in s.split" :key="seg.label" :class="TONE[seg.tone].fill" :style="{ width: seg.pct + '%' }"></div>
            </div>
            <span :class="[T.ink3, wall ? 'text-[14px]' : 'text-[12px]', 'max-w-full truncate']">{{ s.sub }}</span>
          </component>
        </div>
        <div v-else :class="[T.surface, 'grid h-[92px] flex-none grid-cols-5 gap-4 p-4']" aria-label="Loading">
          <div v-for="n in 5" :key="n" :class="[T.track, 'animate-pulse rounded-lg']"></div>
        </div>

        <!-- Work area -->
        <div :class="['grid gap-4 xl:grid-cols-[minmax(0,1fr)_400px]', wall ? 'min-h-0 flex-1' : 'xl:h-[calc(100vh-15rem)] xl:min-h-[34rem]']">
          <S1Machines :class="wall || isXl ? 'min-h-0' : 'h-[32rem]'" :machines="machines" :active="filter" :now="now" :wall="wall"
            @filter="setFilter" @open="m => openMachineName = m.name" />
          <div class="flex min-h-0 min-w-0 flex-col gap-4">
            <S1Activity :class="wall || isXl ? 'min-h-0 flex-1' : 'h-[24rem]'" :feed="snap.activity || {}" :now="now" :wall="wall"
              @open="openFromActivity" />
            <S1Fleet :agents="agents" :trend="snap.trend || []" :wall="wall" />
          </div>
        </div>
      </template>
    </div>

    <div v-if="openMachine" class="fixed inset-0 z-30" aria-hidden="true" @click="openMachineName = ''"></div>
    <S1MachinePanel v-if="openMachine" :machine="openMachine" :base-url="snap.baseUrl || ''" :now="now"
      @close="openMachineName = ''" />

    <Settings v-if="!wall" @refreshData="fetchMetrics" />
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { ArrowLeft, RefreshCw, AlertTriangle, ExternalLink, ShieldOff } from 'lucide-vue-next'
import Settings from '@/components/Settings.vue'
import S1Machines from '@/components/s1/S1Machines.vue'
import S1Activity from '@/components/s1/S1Activity.vue'
import S1Fleet from '@/components/s1/S1Fleet.vue'
import S1MachinePanel from '@/components/s1/S1MachinePanel.vue'
import { T, TONE, fmt, isNew, machinesFrom } from '@/components/s1/s1'
import { isFullscreen, now as serverNow } from '@/store'
import s1Icon from '@/assets/sentinelone.png'

const snap = ref({ configured: false, ok: false, ready: false, status: 'unknown', threats: {}, agents: {}, queue: {} })
const loaded = ref(false)
const loading = ref(false)
const live = ref(false)
const lastFrame = ref(0)
const openMachineName = ref('')

// The work area holds its own height only at xl, where the two columns sit
// side by side; below that, each section takes a fixed height and the page
// scrolls.
const isXl = ref(typeof window !== 'undefined' && window.matchMedia('(min-width: 1280px)').matches)
let xlQuery = null
const onXl = (e) => { isXl.value = e.matches }

const wall = computed(() => isFullscreen.value)
const now = computed(() => serverNow.value)
const ready = computed(() => !!(snap.value.configured && snap.value.ready))
const threats = computed(() => snap.value.threats || {})
const agents = computed(() => snap.value.agents || {})
const queue = computed(() => snap.value.queue || {})
const open = computed(() => snap.value.open || [])
const newWindowMs = computed(() => (snap.value.newWindowSeconds || 600) * 1000)
const newCount = computed(() => open.value.filter(th => isNew(th, now.value, newWindowMs.value)).length)
const machines = computed(() => machinesFrom(open.value, now.value, newWindowMs.value))
const openMachine = computed(() => machines.value.find(m => m.name === openMachineName.value) || null)

// --- stats --------------------------------------------------------------------
const stats = computed(() => {
  const q = queue.value
  const th = threats.value
  const infected = (q.infectedEndpoints && q.infectedEndpoints.length) || agents.value.infected || 0
  const unresolved = th.notResolved || q.consoleUnresolved || q.held || 0
  const parts = [
    { label: 'not stopped', n: q.notMitigated || 0, tone: 'err' },
    { label: 'in progress', n: q.inProgress || 0, tone: 'blue' },
    { label: 'contained', n: q.mitigated || 0, tone: 'ok' },
    { label: 'benign', n: q.writtenOff || 0, tone: 'muted' },
  ]
  const held = parts.reduce((n, x) => n + x.n, 0) || 1
  return [
    { id: 'action', filter: 'action', label: 'Needs action', value: fmt(q.needsAction),
      tone: q.needsAction ? 'err' : 'ok', sub: q.needsAction ? 'Not stopped yet' : 'All clear' },
    { id: 'failed', filter: 'failed', label: 'Failed actions', value: fmt(q.failedMitigation),
      tone: q.failedMitigation ? 'err' : '', sub: q.failedMitigation ? 'Kill or quarantine failed' : 'None' },
    { id: 'infected', filter: 'infected', label: 'Infected', value: fmt(infected),
      tone: infected ? 'err' : '', sub: infected ? (q.infectedEndpoints || []).slice(0, 2).join(', ') || 'machines' : 'None' },
    { id: 'new', filter: 'new', label: 'New today', value: fmt(th.newToday),
      tone: newCount.value ? 'blue' : '', sub: `${fmt(th.newThisWeek)} this week` },
    { id: 'open', label: 'Unresolved', value: fmt(unresolved), sub: `${fmt(q.awaitingClose)} only need closing`,
      split: parts.filter(x => x.n).map(x => ({ ...x, pct: (x.n / held) * 100 })),
      tip: parts.map(x => `${x.n} ${x.label}`).join(', ') + '. SentinelOne keeps a threat open until someone closes it, even after it is stopped.' },
  ]
})

// --- list filter, shared by the tiles and the list ------------------------
const FILTER_KEY = 'gatus.s1.filter'
const readFilter = () => {
  try { return localStorage.getItem(FILTER_KEY) || 'all' } catch (e) { return 'all' }
}
const filter = ref(readFilter())
const setFilter = (f) => {
  filter.value = f || 'all'
  try { localStorage.setItem(FILTER_KEY, filter.value) } catch (e) { /* private mode: not remembered */ }
}

// --- freshness --------------------------------------------------------------
const fastEverySec = computed(() => (snap.value.tiers && snap.value.tiers.fast && snap.value.tiers.fast.intervalSeconds) || 15)
// Four missed fast ticks, and never less than a minute, before the page calls
// itself stale. One slow console response (up to 24s) is not staleness.
const staleAfterMs = computed(() => Math.max(60000, fastEverySec.value * 4000))
const dataAt = computed(() => {
  const iso = (snap.value.tiers && snap.value.tiers.fast && snap.value.tiers.fast.updatedAt) || snap.value.updatedAt
  const ms = iso ? new Date(iso).getTime() : 0
  return Number.isFinite(ms) ? ms : 0
})
const dataAgeLabel = computed(() => {
  if (!dataAt.value) return 'never'
  const s = Math.max(0, Math.round((now.value - dataAt.value) / 1000))
  return s < 60 ? `${s}s ago` : s < 3600 ? `${Math.floor(s / 60)}m ago` : `${Math.floor(s / 3600)}h ago`
})
const stale = computed(() => ready.value && dataAt.value > 0 && now.value - dataAt.value > staleAfterMs.value)

const feedState = computed(() => {
  if (!loaded.value || (snap.value.configured && !ready.value)) return { label: 'Connecting', tone: 'muted', title: 'Waiting for the first read' }
  if (ready.value && !snap.value.ok) return { label: 'Unreachable', tone: 'err', title: snap.value.error || '' }
  if (stale.value) return { label: 'Stale', tone: 'err', title: `No fresh data since ${dataAgeLabel.value}` }
  if (!live.value) return { label: 'Polling', tone: 'warn', title: 'Live stream down, polling every 15s' }
  return { label: 'Live', tone: 'ok', title: `Read every ${fastEverySec.value}s` }
})
const subtitle = computed(() => {
  const parts = []
  if (snap.value.console) parts.push(snap.value.console)
  parts.push(dataAt.value ? `updated ${dataAgeLabel.value}` : 'waiting for data')
  return parts.join(' · ')
})

// A new threat puts a count in the tab title, so it shows even when the page
// is in a background tab.
watch(newCount, (n) => {
  document.title = n > 0 ? `(${n}) New threat | SentinelOne` : 'SentinelOne'
}, { immediate: true })

// --- drill-in ---------------------------------------------------------------
const openFromActivity = (a) => {
  if (!a || !a.threatId) return
  const row = open.value.find(th => th.id === a.threatId)
  if (row) { openMachineName.value = row.endpoint || 'Unknown machine'; return }
  // Already closed, so not in the open queue: the console has it.
  if (snap.value.baseUrl) window.open(`${snap.value.baseUrl}/incidents/threats/${encodeURIComponent(a.threatId)}/overview`, '_blank', 'noopener')
}
const onKey = (e) => { if (e.key === 'Escape' && openMachineName.value) openMachineName.value = '' }

// --- data -------------------------------------------------------------------
const accept = (body) => {
  if (!body || typeof body !== 'object') return
  snap.value = body
  loaded.value = true
  lastFrame.value = Date.now()
}

const fetchMetrics = async () => {
  loading.value = true
  try {
    const res = await fetch('/api/v1/s1/metrics', { cache: 'no-store' })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    accept(await res.json())
  } catch (e) {
    // Keep the last good snapshot; the freshness label carries the staleness.
    loaded.value = true
  } finally {
    loading.value = false
  }
}

// The stream heals itself: EventSource retries a dropped connection but stays
// closed after a proxy restart or 5xx, which would freeze a wall on old data.
let es = null
let reconnect = null
let backoff = 2000
const closeLive = () => { if (es) { es.close(); es = null } }
const scheduleReconnect = () => {
  clearTimeout(reconnect)
  reconnect = setTimeout(connectLive, backoff)
  backoff = Math.min(backoff * 2, 60000)
}
const connectLive = () => {
  closeLive()
  clearTimeout(reconnect)
  try {
    es = new EventSource('/api/v1/s1/live')
    es.onmessage = (e) => {
      try {
        accept(JSON.parse(e.data))
        live.value = true
        backoff = 2000
      } catch (err) {
        // A malformed frame is skipped; the next one replaces it.
      }
    }
    es.onerror = () => {
      live.value = false
      if (es && es.readyState === 2) scheduleReconnect()
    }
  } catch (e) {
    live.value = false
    scheduleReconnect()
  }
}

let watchdog = null
onMounted(() => {
  fetchMetrics()
  connectLive()
  window.addEventListener('keydown', onKey)
  xlQuery = window.matchMedia('(min-width: 1280px)')
  xlQuery.addEventListener('change', onXl)
  watchdog = setInterval(() => {
    if (!live.value) { fetchMetrics(); return }
    // An open but silent socket is dead: the server pushes every fast tick.
    if (lastFrame.value && Date.now() - lastFrame.value > staleAfterMs.value + 30000) {
      fetchMetrics()
      connectLive()
    }
  }, 15000)
})
onUnmounted(() => {
  if (xlQuery) xlQuery.removeEventListener('change', onXl)
  closeLive()
  clearTimeout(reconnect)
  if (watchdog) clearInterval(watchdog)
  window.removeEventListener('keydown', onKey)
  document.title = 'SentinelOne'
})
</script>

<style scoped>
@media (prefers-reduced-motion: reduce) {
  .animate-spin, .animate-pulse { animation: none; }
}
</style>
