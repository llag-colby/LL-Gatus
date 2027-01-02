<template>
  <div id="global" ref="globalEl" :class="['bg-background text-foreground', { 'fs-active': isFullscreen }]">
    <!-- Loading State -->
    <div v-if="!retrievedConfig" class="flex items-center justify-center min-h-screen">
      <Loading size="lg" />
    </div>

    <!-- Main App Container -->
    <div v-else class="relative">
      <!-- Header -->
      <header class="sticky top-0 z-40 border-b bg-card/70 backdrop-blur supports-[backdrop-filter]:bg-card/60">
        <div class="w-full px-4 sm:px-6 py-3">
          <div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
            <!-- Logo -->
            <router-link
              to="/"
              class="flex items-center shrink-0 hover:opacity-80 transition-opacity"
              data-tooltip="Back to dashboard"
              data-tip-pos="bottom"
            >
              <div class="h-10 flex items-center">
                <img
                  v-if="logo"
                  :src="logo"
                  alt="Long Lewis"
                  class="h-full w-auto object-contain"
                />
                <img
                  v-else
                  src="./assets/logo.svg"
                  alt="Gatus"
                  class="h-full w-auto object-contain"
                />
              </div>
            </router-link>

            <!-- Controls: search / filter / sort + actions -->
            <div class="flex items-center gap-2 sm:gap-3 flex-wrap justify-end grow">
              <SearchBar />

              <div class="flex flex-wrap items-center justify-end gap-1">
                <a
                  :href="opsUrl"
                  class="opslink"
                  data-tooltip="Open the new dashboard"
                  data-tip-pos="bottom"
                  aria-label="New dashboard"
                >
                  <LayoutDashboard class="h-4 w-4" />
                  <span class="navlabel">New dashboard</span>
                </a>
                <SimulatePanel />
                <Button
                  variant="ghost"
                  size="icon"
                  class="h-9 w-9"
                  @click="toggleSound"
                  :data-tooltip="soundEnabled ? 'Mute alerts' : 'Enable sound alerts'"
                  data-tip-pos="bottom"
                >
                  <Volume2 v-if="soundEnabled" class="h-5 w-5" />
                  <VolumeX v-else class="h-5 w-5" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  class="h-9 w-9"
                  @click="toggleFullscreen"
                  :data-tooltip="isFullscreen ? 'Exit full screen' : 'Full screen'"
                  data-tip-pos="bottom"
                >
                  <Minimize v-if="isFullscreen" class="h-5 w-5" />
                  <Maximize v-else class="h-5 w-5" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  class="h-9 w-9"
                  @click="refreshData"
                  data-tooltip="Refresh data"
                  data-tip-pos="bottom"
                >
                  <RefreshCw class="h-5 w-5" />
                </Button>
                <router-link
                  to="/jira"
                  class="navlink"
                  data-tooltip="Jira service desk"
                  data-tip-pos="bottom"
                  aria-label="Jira"
                >
                  <!-- Rendered as a background-image span (not an <img>) so the
                       header's custom-css rule for the wordmark logo
                       (`header img { filter: brightness(0) invert(1) }`) doesn't
                       repaint this icon into a solid white box. -->
                  <span class="jira-ico" :style="{ backgroundImage: `url(${jiraIcon})` }"></span>
                  <span class="navlabel">Jira</span>
                </router-link>
                <router-link
                  to="/s1"
                  class="navlink"
                  data-tooltip="SentinelOne endpoint security"
                  data-tip-pos="bottom"
                  aria-label="SentinelOne"
                >
                  <!-- Same background-image span trick as the Jira icon: the
                       header's `header img { filter: brightness(0) invert(1) }`
                       rule for the wordmark would otherwise flatten this into
                       a solid white square. -->
                  <span class="jira-ico" :style="{ backgroundImage: `url(${s1Icon})` }"></span>
                  <span class="navlabel">SentinelOne</span>
                </router-link>
                <router-link
                  v-if="showPings"
                  to="/pings"
                  class="inline-flex items-center justify-center h-9 w-9 rounded-md hover:bg-accent transition-colors"
                  data-tooltip="Ping targets: change, add or remove IPs"
                  data-tip-pos="bottom"
                  aria-label="Ping targets"
                >
                  <Crosshair class="h-5 w-5" />
                </router-link>
                <router-link
                  to="/settings"
                  class="inline-flex items-center justify-center h-9 w-9 rounded-md hover:bg-accent transition-colors"
                  data-tooltip="Settings"
                  data-tip-pos="bottom"
                  aria-label="Settings"
                >
                  <!-- An inline lucide SVG, not an <img>: the header's custom-css
                       rule (`header img { filter: brightness(0) invert(1) }`)
                       only matches <img>, so this needs no workaround. -->
                  <SlidersHorizontal class="h-5 w-5" />
                </router-link>
                <HeaderControls />
              </div>

              <!-- Optional configured navigation buttons -->
              <nav v-if="buttons && buttons.length" class="hidden md:flex items-center gap-1">
                <a
                  v-for="button in buttons"
                  :key="button.name"
                  :href="button.link"
                  target="_blank"
                  class="px-3 py-2 text-sm font-medium rounded-md hover:bg-accent hover:text-accent-foreground transition-colors"
                >
                  {{ button.name }}
                </a>
              </nav>
            </div>
          </div>
        </div>
      </header>

      <!-- Main Content -->
      <main class="relative">
        <router-view v-slot="{ Component }">
          <transition name="route" mode="out-in">
            <component :is="Component" @showTooltip="showTooltip" :announcements="announcements" />
          </transition>
        </router-view>
      </main>

      <!-- Footer -->
      <footer class="border-t mt-auto">
        <div class="w-full px-4 sm:px-6 py-6">
          <div class="flex flex-col items-center gap-4">
            <div class="text-sm text-muted-foreground text-center">
              <span v-if="buildVersion" class="opacity-60 font-mono text-xs">build #{{ buildVersion }}</span>
            </div>
            <Social />
          </div>
        </div>
      </footer>
    </div>

    <!-- Tooltip -->
    <Tooltip :result="tooltip.result" :event="tooltip.event" :isPersistent="tooltipIsPersistent" />

    <!-- Global toast notifications (bottom-right) -->
    <ToastContainer />
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { Maximize, Minimize, RefreshCw, SlidersHorizontal, Crosshair, LayoutDashboard, Volume2, VolumeX } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import SearchBar from './components/SearchBar.vue'
import SimulatePanel from './components/SimulatePanel.vue'
import ToastContainer from './components/ToastContainer.vue'
import Social from './components/Social.vue'
import Tooltip from './components/Tooltip.vue'
import Loading from './components/Loading.vue'
import jiraIcon from '@/assets/jira.png'
import s1Icon from '@/assets/sentinelone.png'
import HeaderControls from '@/components/HeaderControls.vue'
import { requestRefresh, soundEnabled, setSoundEnabled, applyStatusColors, isFullscreen } from '@/store'
import { unlockAudio } from '@/utils/sounds'
import { installTooltips, hideTooltip } from '@/utils/tooltip'
import { installWallGuard, wallMode } from '@/utils/wallguard'

const route = useRoute()
// The ping editor button belongs to the status pages (the wall of pings),
// not to SentinelOne, Jira or the command wall.
const PING_ROUTES = new Set(['Home', 'SiteOverview', 'EndpointDetails'])
const showPings = computed(() => PING_ROUTES.has(route.name))
// The new dashboard (ops/) runs on the same box on its own port, so whatever
// name or address reached this page reaches that one too.
const opsUrl = `http://${window.location.hostname}:8090/`

// State
const retrievedConfig = ref(false)
const announcements = ref([])
const tooltip = ref({})
const tooltipIsPersistent = ref(false)
let configInterval = null

const refreshData = () => requestRefresh()

// A drill-in click leaves the hovered element behind — drop its bubble too.
watch(() => route.path, () => hideTooltip())

// Sound alerts toggle (the click also unlocks browser audio).
const toggleSound = () => {
  unlockAudio()
  setSoundEnabled(!soundEnabled.value)
}

// Build version (git SHA baked into the server) so a deploy can be verified.
const buildVersion = ref('')
const fetchVersion = async () => {
  try {
    const response = await fetch('/api/v1/version', { cache: 'no-store' })
    if (response.ok) {
      const data = await response.json()
      buildVersion.value = data.version
    }
  } catch (e) {
    // non-fatal
  }
}

// Full-screen toggle — fullscreen the app container (not the document root) so
// it becomes its own scroll context (drilled-in detail pages can scroll).
const globalEl = ref(null)
// isFullscreen lives in the store (shared with Home.vue for the bar count).
const toggleFullscreen = () => {
  if (!document.fullscreenElement) {
    globalEl.value?.requestFullscreen?.()
  } else {
    document.exitFullscreen?.()
  }
}
const handleFullscreenChange = () => {
  isFullscreen.value = !!document.fullscreenElement || wallMode.value
}

// Computed properties
const logo = computed(() => {
  return window.config && window.config.logo && window.config.logo !== '{{ .UI.Logo }}' ? window.config.logo : ""
})

const buttons = computed(() => {
  return window.config && window.config.buttons ? window.config.buttons : []
})

// Methods
const fetchConfig = async () => {
  try {
    const response = await fetch(`/api/v1/config`)
    if (response.status === 200) {
      const data = await response.json()
      announcements.value = data.announcements || []
    }
    retrievedConfig.value = true
  } catch (error) {
    console.error('Failed to fetch config:', error)
    retrievedConfig.value = true
  }
}

const showTooltip = (result, event, action = 'hover') => {
  if (action === 'click') {
    if (!result) {
      // Deselecting
      tooltip.value = {}
      tooltipIsPersistent.value = false
    } else {
      // Selecting new data point
      tooltip.value = { result, event }
      tooltipIsPersistent.value = true
    }
  } else if (action === 'hover') {
    // Only update tooltip on hover if not in persistent mode
    if (!tooltipIsPersistent.value) {
      tooltip.value = { result, event }
    }
  }
}

const handleDocumentClick = (event) => {
  // Close persistent tooltip when clicking outside
  if (tooltipIsPersistent.value) {
    const tooltipElement = document.getElementById('tooltip')
    // Check if click is on a data point bar or inside tooltip
    const clickedDataPoint = event.target.closest('.flex-1.h-6, .flex-1.h-8')

    if (tooltipElement && !tooltipElement.contains(event.target) && !clickedDataPoint) {
      tooltip.value = {}
      tooltipIsPersistent.value = false
      // Emit event to clear selections in child components
      window.dispatchEvent(new CustomEvent('clear-data-point-selection'))
    }
  }
}

// Fetch config on mount and set up interval
onMounted(() => {
  applyStatusColors()   // push saved custom colors into CSS vars before first paint
  installTooltips()     // global [data-tooltip] bubbles (fixed-position, clamped to the viewport)
  fetchConfig()
  fetchVersion()
  installWallGuard({ onWallChange: (on) => { if (on) isFullscreen.value = true } })
  // Refresh config every 10 minutes for announcements
  configInterval = setInterval(fetchConfig, 600000)
  // Add click listener for closing persistent tooltips
  document.addEventListener('click', handleDocumentClick)
  // Track full-screen state
  document.addEventListener('fullscreenchange', handleFullscreenChange)
  // Unlock audio on the first user interaction (browsers block autoplay)
  window.addEventListener('pointerdown', unlockAudio, { once: true })
  window.addEventListener('keydown', unlockAudio, { once: true })
})

// Clean up interval on unmount
onUnmounted(() => {
  if (configInterval) {
    clearInterval(configInterval)
    configInterval = null
  }
  // Remove click listener
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('fullscreenchange', handleFullscreenChange)
})
</script>

<style scoped>
/* Jira header icon: a background-image span, deliberately NOT an <img>, so the
   wordmark-logo custom CSS (`header img { ... filter: brightness(0) invert(1) }`)
   can't force it to 38px or repaint it solid white. */
.navlink {
  display: inline-flex; align-items: center; gap: 0.4rem;
  height: 2.25rem; padding: 0 0.6rem; border-radius: 0.375rem;
  font-size: 0.82rem; font-weight: 600; white-space: nowrap;
  transition: background-color 0.15s;
}
.navlink:hover { background: hsl(var(--accent)); }
.navlink.router-link-active { background: hsl(var(--accent)); }
.opslink {
  display: inline-flex; align-items: center; gap: 0.4rem;
  height: 2.25rem; padding: 0 0.75rem; margin-right: 0.25rem; border-radius: 0.375rem;
  font-size: 0.82rem; font-weight: 600; white-space: nowrap;
  background: #2563eb; color: #fff; transition: background-color 0.15s;
}
.opslink:hover { background: #1d4ed8; }
.navlabel { display: none; }
@media (min-width: 900px) { .navlabel { display: inline; } }
.jira-ico {
  display: inline-block;
  width: 20px;
  height: 20px;
  background-size: contain;
  background-repeat: no-repeat;
  background-position: center;
}
</style>