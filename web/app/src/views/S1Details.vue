<template>
  <div class="dashboard-container detail-page s1-view bg-background text-slate-900 dark:text-slate-100"
    :class="wall ? 'wall h-screen overflow-hidden' : 'min-h-screen'">
    <div class="mx-auto flex w-full max-w-[1900px] flex-col gap-3"
      :class="wall ? 'h-full p-5 2xl:p-8' : 'p-4 lg:p-6'">

      <!-- Top bar. A div, not <header>: wall mode hides every header element. -->
      <div class="flex flex-none flex-wrap items-center gap-3">
        <router-link v-if="!wall" to="/" aria-label="Back to dashboard"
          class="grid h-9 w-9 place-items-center rounded-lg text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100">
          <ArrowLeft class="h-5 w-5" />
        </router-link>
        <span class="h-8 w-8 flex-none bg-contain bg-center bg-no-repeat" :style="{ backgroundImage: `url(${s1Icon})` }"></span>
        <div class="flex min-w-0 flex-col">
          <span class="font-extrabold leading-tight tracking-tight" :class="wall ? 'text-2xl' : 'text-xl'">SentinelOne</span>
          <span class="truncate font-mono text-xs text-slate-500 dark:text-slate-400">{{ subtitle }}</span>
        </div>

        <div class="ml-auto flex items-center gap-3">
          <span class="inline-flex items-center gap-2 rounded-full px-3 py-1 text-sm font-semibold ring-1 ring-inset"
            :class="tone(feedState.tone).chip" :title="feedState.title">
            <span class="h-2 w-2 rounded-full" :class="[tone(feedState.tone).fill, feedState.tone === 'ok' ? 's1-blink' : '']"></span>
            {{ feedState.label }}
          </span>
          <span class="font-mono text-sm tabular-nums text-slate-500 dark:text-slate-400">{{ updatedLabel }}</span>
          <span class="font-mono font-bold tabular-nums" :class="wall ? 'text-2xl' : 'text-lg'">{{ clockLabel }}</span>
          <Button v-if="!wall" variant="ghost" size="icon" class="h-9 w-9" aria-label="Refresh" @click="fetchMetrics">
            <RefreshCw class="h-5 w-5" :class="{ 'animate-spin': loading }" />
          </Button>
        </div>
      </div>

      <!-- Connection and freshness notices. The page keeps showing the last
           good data under any of these; it just says how old it is. -->
      <div v-if="loaded && !snap.configured" class="rounded-xl border border-dashed border-slate-300 bg-white px-4 py-3 dark:border-slate-600 dark:bg-slate-900/60">
        <p class="font-semibold">SentinelOne is not connected</p>
        <p class="mt-1 text-sm text-slate-600 dark:text-slate-300">
          Set <code class="rounded bg-slate-100 px-1 font-mono dark:bg-slate-800">S1_BASE_URL</code> and
          <code class="rounded bg-slate-100 px-1 font-mono dark:bg-slate-800">S1_API_TOKEN</code> in <code class="rounded bg-slate-100 px-1 font-mono dark:bg-slate-800">.env</code>.
        </p>
      </div>
      <div v-else-if="!ready" class="rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm text-slate-600 dark:border-slate-700 dark:bg-slate-900/60 dark:text-slate-300">
        Connecting to {{ snap.console || 'SentinelOne' }}. The first figures usually arrive within a few seconds.
      </div>
      <template v-else>
        <div v-if="!snap.ok" class="flex-none rounded-xl border border-rose-300 bg-rose-50 px-4 py-3 dark:border-rose-800 dark:bg-rose-900/30">
          <p class="flex items-center gap-2 font-semibold text-rose-700 dark:text-rose-300">
            <AlertTriangle class="h-4 w-4" /> Cannot read SentinelOne right now. Showing data from {{ dataAgeLabel }}.
          </p>
          <pre class="mt-1 whitespace-pre-wrap break-words font-mono text-xs text-rose-700 dark:text-rose-300">{{ snap.error }}</pre>
        </div>
        <div v-else-if="stale" class="flex-none rounded-xl border border-rose-300 bg-rose-50 px-4 py-2 text-sm font-semibold text-rose-700 dark:border-rose-800 dark:bg-rose-900/30 dark:text-rose-300">
          The last update was {{ dataAgeLabel }}. The page is reconnecting and will reload itself if the feed does not come back.
        </div>
        <div v-if="slowError && !wall" class="flex-none rounded-xl border border-slate-200 bg-slate-50 px-4 py-2 text-sm text-slate-600 dark:border-slate-700 dark:bg-slate-800/50 dark:text-slate-300">
          The background refresh (estate charts, licences, trend, full queue) failed; live figures are unaffected.
          <span class="font-mono text-xs text-slate-500 dark:text-slate-400">{{ slowError }}</span>
        </div>
      </template>

      <template v-if="ready">
        <S1ActionTiles class="flex-none" :queue="queue" :agents="agents" :threats="threats"
          :new-count="newCount" :new-window-min="Math.round(newWindowMs / 60000)"
          :active="filter" :wall="wall" @filter="setFilter" />

        <S1QueueSplit class="flex-none" :queue="queue" :wall="wall" />

        <div class="grid gap-3 lg:grid-cols-[minmax(0,1.75fr)_minmax(22rem,1fr)]"
          :class="wall ? 'min-h-0 flex-1' : 'lg:h-[46rem]'">
          <S1ThreatList :class="wall ? '' : 'h-[36rem] lg:h-auto'"
            :threats="open" :now="now" :new-window-ms="newWindowMs" :filter="filter"
            :truncated="!!snap.openTruncated" :base-url="snap.baseUrl || ''" :wall="wall"
            @update:filter="setFilter" @select="openThreat = $event" />
          <div class="flex min-h-0 min-w-0 flex-col gap-3">
            <S1ActivityFeed class="flex-1" :class="wall ? '' : 'h-[28rem] lg:h-auto'"
              :feed="snap.activity || {}" :now="now" :wall="wall" @select="openFromActivity" />
            <S1FleetCard class="flex-none" :agents="agents" :threats="threats" :trend="snap.trend || []" :wall="wall" />
          </div>
        </div>

        <S1EstatePanel v-if="!wall" class="mt-3" :snap="snap" :dark="dark" :now="now" />
      </template>
    </div>

    <S1ThreatDrawer :threat="openThreat" :base-url="snap.baseUrl || ''" :now="now"
      :new-window-ms="newWindowMs" @close="openThreat = null" />

    <Settings v-if="!wall" @refreshData="fetchMetrics" />
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { ArrowLeft, RefreshCw, AlertTriangle } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import Settings from '@/components/Settings.vue'
import S1ActionTiles from '@/components/s1/S1ActionTiles.vue'
import S1QueueSplit from '@/components/s1/S1QueueSplit.vue'
import S1ThreatList from '@/components/s1/S1ThreatList.vue'
import S1ActivityFeed from '@/components/s1/S1ActivityFeed.vue'
import S1FleetCard from '@/components/s1/S1FleetCard.vue'
import S1ThreatDrawer from '@/components/s1/S1ThreatDrawer.vue'
import S1EstatePanel from '@/components/s1/S1EstatePanel.vue'
import { tone, fmt, elapsed, isNew } from '@/components/s1/s1'
import { isFullscreen, now as serverNow } from '@/store'
import s1Icon from '@/assets/sentinelone.png'

const snap = ref({ configured: false, ok: false, ready: false, status: 'unknown', threats: {}, agents: {}, queue: {} })
const loaded = ref(false)
const loading = ref(false)
const live = ref(false)
const lastFrame = ref(0)
const openThreat = ref(null)

const dark = ref(document.documentElement.classList.contains('dark'))
let themeObserver = null

const wall = computed(() => isFullscreen.value)
const now = computed(() => serverNow.value)
const ready = computed(() => !!(snap.value.configured && snap.value.ready))
const threats = computed(() => snap.value.threats || {})
const agents = computed(() => snap.value.agents || {})
const queue = computed(() => snap.value.queue || {})
const open = computed(() => snap.value.open || [])
const newWindowMs = computed(() => (snap.value.newWindowSeconds || 600) * 1000)
const newCount = computed(() => open.value.filter(th => isNew(th, now.value, newWindowMs.value)).length)
const slowError = computed(() => {
  const s = snap.value.tiers && snap.value.tiers.slow
  return s && s.updatedAt && !s.ok ? s.error : ''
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
const dataAgeLabel = computed(() => (dataAt.value ? `${elapsed(dataAt.value, now.value)} ago` : 'never'))
const stale = computed(() => ready.value && dataAt.value > 0 && now.value - dataAt.value > staleAfterMs.value)

const feedState = computed(() => {
  if (!loaded.value) return { label: 'Connecting', tone: 'muted', title: 'Waiting for the first update' }
  if (ready.value && !snap.value.ok) return { label: 'Console unreachable', tone: 'crit', title: snap.value.error || '' }
  if (stale.value) return { label: 'Stale', tone: 'crit', title: 'No fresh data from the server' }
  if (!live.value) return { label: 'Polling', tone: 'warn', title: 'Live stream down; polling every 15s' }
  return { label: 'Live', tone: 'ok', title: `Streaming; SentinelOne is read every ${fastEverySec.value}s` }
})
const updatedLabel = computed(() => (dataAt.value ? `updated ${dataAgeLabel.value}` : 'waiting'))
const clockLabel = computed(() => new Date(now.value)
  .toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }))
const subtitle = computed(() => {
  const parts = []
  if (snap.value.console) parts.push(snap.value.console)
  if (agents.value.total) parts.push(`${fmt(agents.value.total)} endpoints`)
  parts.push(`read every ${fastEverySec.value}s`)
  return parts.join('  /  ')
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
  openThreat.value = row || { id: a.threatId, name: a.primary || 'Threat', stub: true }
}
const onKey = (e) => { if (e.key === 'Escape' && openThreat.value) openThreat.value = null }

// --- data -------------------------------------------------------------------
const accept = (body) => {
  if (!body || typeof body !== 'object') return
  snap.value = body
  loaded.value = true
  lastFrame.value = Date.now()
  // Keep an open drawer pointed at the live row, so its state updates.
  if (openThreat.value && !openThreat.value.stub) {
    const row = (body.open || []).find(th => th.id === openThreat.value.id)
    if (row) openThreat.value = row
  }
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
  themeObserver = new MutationObserver(() => {
    dark.value = document.documentElement.classList.contains('dark')
  })
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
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
  if (themeObserver) themeObserver.disconnect()
  closeLive()
  clearTimeout(reconnect)
  if (watchdog) clearInterval(watchdog)
  window.removeEventListener('keydown', onKey)
  document.title = 'SentinelOne'
})
</script>

<style scoped>
.s1-blink { animation: s1-blink 2.4s ease-in-out infinite; }
@keyframes s1-blink { 0%, 100% { opacity: 1; } 50% { opacity: 0.3; } }
@media (prefers-reduced-motion: reduce) {
  .s1-blink, .animate-spin { animation: none; }
}
</style>
