<template>
  <!-- Refresh interval: how often every page reloads its data by itself. -->
  <div ref="menuRoot" class="relative">
    <button type="button" @click="open = !open"
      class="inline-flex h-9 items-center gap-1.5 rounded-md px-2.5 text-sm font-medium hover:bg-accent transition-colors"
      :aria-label="`Auto refresh every ${label(interval)}`" :aria-expanded="open"
      :data-tooltip="`Auto refresh: every ${label(interval)}`" data-tip-pos="bottom">
      <Timer class="h-5 w-5" />
      <span class="hidden tabular-nums sm:inline">{{ label(interval) }}</span>
    </button>
    <div v-if="open" role="menu"
      class="absolute right-0 top-full z-50 mt-1 min-w-[8rem] overflow-hidden rounded-[10px] border bg-popover p-1 text-popover-foreground shadow-lg">
      <div class="px-2 py-1 text-[11px] font-medium text-muted-foreground">Auto refresh</div>
      <button v-for="i in INTERVALS" :key="i.value" type="button" role="menuitemradio" :aria-checked="interval === i.value"
        @click="choose(i.value)"
        :class="['flex h-8 w-full items-center justify-between rounded-md px-2 text-sm hover:bg-accent',
          interval === i.value ? 'font-semibold' : '']">
        Every {{ i.label }}<Check v-if="interval === i.value" class="h-4 w-4" />
      </button>
    </div>
  </div>

  <!-- Theme -->
  <button type="button" @click="toggleTheme"
    class="inline-flex h-9 w-9 items-center justify-center rounded-md hover:bg-accent transition-colors"
    :aria-label="dark ? 'Switch to light mode' : 'Switch to dark mode'"
    :data-tooltip="dark ? 'Light mode' : 'Dark mode'" data-tip-pos="bottom">
    <Sun v-if="dark" class="h-5 w-5" />
    <Moon v-else class="h-5 w-5" />
  </button>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { Sun, Moon, Timer, Check } from 'lucide-vue-next'
import { requestRefresh } from '@/store'

// Same choices, storage key and cookie as the floating control this replaces,
// so a wall keeps the interval and theme it already had.
const INTERVALS = [
  { value: '10', label: '10s' },
  { value: '30', label: '30s' },
  { value: '60', label: '1m' },
  { value: '120', label: '2m' },
  { value: '300', label: '5m' },
  { value: '600', label: '10m' },
]
const DEFAULT_INTERVAL = '300'
const INTERVAL_KEY = 'gatus:refresh-interval'
const THEME_COOKIE = 'theme'
const THEME_MAX_AGE = 31536000

const stored = () => {
  try {
    const v = localStorage.getItem(INTERVAL_KEY)
    return INTERVALS.some(i => i.value === v) ? v : DEFAULT_INTERVAL
  } catch (e) {
    return DEFAULT_INTERVAL
  }
}
const label = (v) => (INTERVALS.find(i => i.value === v) || { label: `${v}s` }).label

const interval = ref(stored())
const open = ref(false)
const menuRoot = ref(null)
let timer = null

const start = () => {
  clearInterval(timer)
  timer = setInterval(() => requestRefresh(true), Number(interval.value) * 1000)
}
const choose = (v) => {
  interval.value = v
  open.value = false
  try { localStorage.setItem(INTERVAL_KEY, v) } catch (e) { /* private mode: not remembered */ }
  requestRefresh(true)
  start()
}

// --- theme --------------------------------------------------------------------
const cookieTheme = () => document.cookie.match(new RegExp(`${THEME_COOKIE}=(dark|light);?`))?.[1] || ''
const wantsDark = () => {
  const c = cookieTheme()
  return c === 'dark' || (!c && window.matchMedia('(prefers-color-scheme: dark)').matches)
}
const dark = ref(document.documentElement.classList.contains('dark'))
const applyTheme = () => {
  document.documentElement.classList.toggle('dark', wantsDark())
  dark.value = document.documentElement.classList.contains('dark')
}
const toggleTheme = () => {
  document.cookie = `${THEME_COOKIE}=${dark.value ? 'light' : 'dark'}; path=/; max-age=${THEME_MAX_AGE}; samesite=strict`
  applyTheme()
}
// Settings > Display can change the theme too; keep the icon honest.
let observer = null

const onDocClick = (e) => { if (open.value && menuRoot.value && !menuRoot.value.contains(e.target)) open.value = false }
const onKey = (e) => { if (e.key === 'Escape') open.value = false }

onMounted(() => {
  applyTheme()
  start()
  observer = new MutationObserver(() => { dark.value = document.documentElement.classList.contains('dark') })
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKey)
})
onUnmounted(() => {
  clearInterval(timer)
  if (observer) observer.disconnect()
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKey)
})
</script>
