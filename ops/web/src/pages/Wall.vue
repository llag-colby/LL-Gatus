<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { PhArrowsOut, PhMoon, PhSignOut, PhSun, PhWarningCircle } from '@phosphor-icons/vue'
import { connection, heardAt, now, state } from '../lib/live'
import { ago } from '../lib/format'
import { deskSilence, securitySilence } from '../lib/sources'
import { setTheme, theme } from '../lib/theme'
import WallOverview from './wall/WallOverview.vue'
import WallSecurity from './wall/WallSecurity.vue'
import WallDesk from './wall/WallDesk.vue'

// For a screen across the room. Everything is sized from the screen itself,
// so the same picture fills a 720p TV and a 4K one, and nothing is cut off.
//   /wall, /wall/security, /wall/desk
//   ?rotate=30 changes screen every 30 seconds, ?theme=dark sets the theme
const route = useRoute(), router = useRouter()
const screens = [['overview', 'Everything'], ['security', 'Security'], ['desk', 'Service desk']] as const
const screen = computed(() => String(route.params.screen || 'overview'))
const em = ref(16)
const fit = () => { em.value = Math.max(7, Math.min(innerWidth / 128, innerHeight / 72)) }

const rotate = computed(() => Math.max(0, Number(route.query.rotate) || 0))
let turn = 0
watch([rotate, screen], () => {
  clearTimeout(turn)
  if (!rotate.value) return
  turn = window.setTimeout(() => {
    const i = screens.findIndex(([id]) => id === screen.value)
    router.replace({ path: `/wall/${screens[(i + 1) % screens.length][0]}`, query: route.query })
  }, Math.max(5, rotate.value) * 1000)
}, { immediate: true })

// The controls show when the mouse moves and leave by themselves.
const awake = ref(false)
let sleep = 0
function wake() {
  awake.value = true
  clearTimeout(sleep)
  sleep = window.setTimeout(() => { awake.value = false }, 3000)
}
let stay: WakeLockSentinel | null = null
async function keepOn() {
  try { stay = await navigator.wakeLock?.request('screen') } catch { stay = null /* the TV's own settings decide */ }
}
const seen = () => { if (!document.hidden) keepOn() }
onMounted(() => {
  fit()
  keepOn()
  addEventListener('resize', fit)
  addEventListener('pointermove', wake)
  document.addEventListener('visibilitychange', seen)
  const asked = route.query.theme
  if (asked === 'dark' || asked === 'light') setTheme(asked, false)
})
onBeforeUnmount(() => {
  clearTimeout(turn)
  clearTimeout(sleep)
  removeEventListener('resize', fit)
  removeEventListener('pointermove', wake)
  document.removeEventListener('visibilitychange', seen)
  stay?.release().catch(() => {})
})
const full = () => (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => {})
const clock = computed(() => new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' }).format(now.value))
const today = computed(() => new Intl.DateTimeFormat('en-US', { weekday: 'long', month: 'long', day: 'numeric' }).format(now.value))

const silent = computed(() => (screen.value === 'security' ? securitySilence(state.value?.security) : screen.value === 'desk' ? deskSilence(state.value?.desk) : null))
const title = computed(() => {
  const s = state.value
  if (!s) return 'Connecting'
  if (!s.sites.length && screen.value === 'overview') return 'Reading the checks'
  if (silent.value) return screen.value === 'desk' ? 'Service desk' : 'Security'
  if (screen.value === 'security') {
    const n = s.security.act.filter((a) => a.state !== 'working').length
    return n ? `${n} ${n === 1 ? 'computer needs' : 'computers need'} someone` : 'No threats to act on'
  }
  if (screen.value === 'desk') return s.desk.breached ? `${s.desk.breached} ${s.desk.breached === 1 ? 'ticket is' : 'tickets are'} past SLA` : 'No ticket is past its SLA'
  const n = s.issues.length
  return n ? `${n} ${n === 1 ? 'thing needs' : 'things need'} attention` : 'Everything is working'
})
const tone = computed(() => {
  const s = state.value
  if (!s || silent.value || (!s.sites.length && screen.value === 'overview')) return 'none'
  const bad = screen.value === 'security' ? s.security.act.some((a) => a.state !== 'working') : screen.value === 'desk' ? false : s.issues.some((i) => i.severity === 'crit')
  const look = screen.value === 'security' ? s.security.act.length : screen.value === 'desk' ? s.desk.breached : s.issues.length
  return bad ? 'down' : look ? 'warn' : 'ok'
})
</script>

<template>
  <div class="wall" :style="{ fontSize: `${em}px` }" :class="{ awake }">
    <header>
      <h1 class="fill" :class="tone">{{ title }}</h1>
      <p v-if="connection === 'down' || connection === 'behind'" class="lost"><PhWarningCircle size="1.3em" weight="fill" />{{ connection === 'down' ? 'Checks are not arriving' : 'Connection lost' }}{{ state ? `, last from ${ago(connection === 'down' ? state.engine.seenAt ?? heardAt : heardAt, now)}` : '' }}</p>
      <div class="when"><span>{{ today }}</span><b>{{ clock }}</b></div>
    </header>
    <template v-if="state">
      <WallSecurity v-if="screen === 'security'" :state="state" :em="em" />
      <WallDesk v-else-if="screen === 'desk'" :state="state" :em="em" />
      <WallOverview v-else :state="state" :em="em" />
    </template>

    <div class="controls">
      <div class="segments"><RouterLink v-for="[id, text] in screens" :key="id" :to="{ path: `/wall/${id}`, query: route.query }" :class="{ on: screen === id }">{{ text }}</RouterLink></div>
      <RouterLink class="btn small" :to="{ path: route.path, query: { ...route.query, rotate: rotate ? undefined : 30 } }">{{ rotate ? 'Stop rotating' : 'Rotate' }}</RouterLink>
      <button class="icon-btn" :aria-label="theme === 'dark' ? 'Light' : 'Dark'" @click="setTheme(theme === 'dark' ? 'light' : 'dark')"><PhSun v-if="theme === 'dark'" :size="18" /><PhMoon v-else :size="18" /></button>
      <button class="icon-btn" aria-label="Full screen" @click="full"><PhArrowsOut :size="18" /></button>
      <RouterLink class="icon-btn" aria-label="Leave the wall" to="/"><PhSignOut :size="18" /></RouterLink>
    </div>
  </div>
</template>

<style scoped>
.wall { height: 100vh; overflow: hidden; display: flex; flex-direction: column; padding: 1.3em 1.6em 1.6em; gap: 1.2em; background: var(--bg); line-height: 1.3; cursor: none; }
.wall.awake { cursor: auto; }
header { display: flex; align-items: center; gap: 2em; flex: none; }
h1 { font-size: 2.3em; line-height: 1.15; font-weight: 600; padding: 0.14em 0.55em 0.18em; border-radius: 0.32em; letter-spacing: -0.01em; white-space: nowrap; }
.when { margin-left: auto; display: flex; align-items: baseline; gap: 1em; color: var(--ink-2); white-space: nowrap; }
.when span { font-size: 1.2em; }
.when b { font-size: 2.3em; line-height: 1.15; font-weight: 600; color: var(--ink); font-variant-numeric: tabular-nums; letter-spacing: -0.01em; }
.lost { display: flex; align-items: center; gap: 0.5em; font-size: 1.2em; font-weight: 500; color: var(--err); background: var(--err-soft); border-radius: 0.6em; padding: 0.35em 0.8em; white-space: nowrap; }
.controls { position: fixed; left: 50%; bottom: 18px; z-index: 30; transform: translate(-50%, 12px); display: flex; align-items: center; gap: 8px; padding: 8px; background: var(--panel); border-radius: 12px; box-shadow: var(--shadow-menu); font-size: 13px; opacity: 0; pointer-events: none; transition: opacity 0.14s, transform 0.14s; }
.awake .controls, .controls:focus-within { opacity: 1; transform: translate(-50%, 0); pointer-events: auto; }
.segments a { display: inline-flex; align-items: center; height: 24px; padding: 0 10px; border-radius: 6px; font-size: 12px; font-weight: 500; color: var(--ink-2); }
.segments a.on { background: var(--panel); color: var(--ink); box-shadow: var(--shadow-rest); }
</style>
