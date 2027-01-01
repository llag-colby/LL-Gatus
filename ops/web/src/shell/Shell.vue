<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  PhArrowSquareOut, PhBuildings, PhChartBar, PhHardDrives, PhHeadset, PhMagnifyingGlass, PhMoon, PhPulse, PhShieldCheck, PhSidebarSimple, PhSun, PhTelevision, PhWarningCircle,
} from '@phosphor-icons/vue'
import { connection, heardAt, now, state } from '../lib/live'
import { setTheme, theme } from '../lib/theme'
import { ago } from '../lib/format'
import { usePanel } from '../lib/panel'
import Palette from './Palette.vue'
import PanelHost from './PanelHost.vue'

const route = useRoute(), panel = usePanel()
const main = ref<HTMLElement | null>(null)
const searching = ref(false)

const read = (k: string) => { try { return localStorage.getItem(k) } catch { return null } }
const small = ref(read('ops-nav') === 'small')
watch(small, (v) => { try { localStorage.setItem('ops-nav', v ? 'small' : 'wide') } catch { /* not kept in a private window */ } })

const items = computed(() => {
  const s = state.value
  const crit = s?.issues.filter((i) => i.severity === 'crit').length ?? 0
  const warn = (s?.issues.length ?? 0) - crit
  const sites = s?.sites.filter((x) => x.state !== 'ok' && x.state !== 'off') ?? []
  const servers = s?.groups.flatMap((g) => g.checks).filter((c) => c.state === 'down' || c.state === 'warn') ?? []
  const act = s?.security.act.filter((a) => a.state !== 'working').length ?? 0
  const count = (n: number, tone: string) => (n ? { n, tone } : null)
  return [
    { to: '/', icon: PhPulse, text: 'Now', count: count(crit, 'err') ?? count(warn, 'warn') },
    { to: '/sites', icon: PhBuildings, text: 'Sites', count: count(sites.length, sites.some((x) => x.state === 'down') ? 'err' : 'warn') },
    { to: '/security', icon: PhShieldCheck, text: 'Security', count: count(act, 'err') },
    { to: '/desk', icon: PhHeadset, text: 'Service desk', count: count(s?.desk.breached ?? 0, 'warn') },
    { to: '/servers', icon: PhHardDrives, text: 'Servers and apps', count: count(servers.length, servers.some((c) => c.state === 'down') ? 'err' : 'warn') },
    { to: '/report', icon: PhChartBar, text: 'Report', count: null },
  ]
})
const here = (to: string) => (to === '/' ? route.path === '/' : route.path.startsWith(to))

const status = computed(() => ({
  starting: { tone: 'info', text: 'Connecting' },
  live: { tone: 'ok', text: 'Live' },
  behind: { tone: 'warn', text: 'Reconnecting' },
  down: { tone: 'err', text: 'Checks not arriving' },
})[connection.value])
const old = computed(() => state.value?.engine.url || `http://${location.hostname}:8080`)

function keys(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); searching.value = !searching.value }
  else if (e.key === '/' && !(e.target as HTMLElement).closest('input, select, textarea')) { e.preventDefault(); searching.value = true }
  else if (e.key === 'Escape' && !searching.value && panel.current()) panel.close()
}
onMounted(() => addEventListener('keydown', keys))
onBeforeUnmount(() => removeEventListener('keydown', keys))
watch(() => route.path, () => { searching.value = false; main.value?.scrollTo(0, 0) })
</script>

<template>
  <div class="shell" :class="{ small }">
    <header class="top no-print">
      <RouterLink to="/" class="brand" aria-label="Long-Lewis Ops, now">
        <svg viewBox="0 0 32 32" width="24" height="24" aria-hidden="true"><rect width="32" height="32" rx="8" fill="var(--accent)" /><path d="M5 17h5l3-8 5 15 3-7h6" fill="none" stroke="var(--accent-ink)" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
        <span>Long-Lewis Ops</span>
      </RouterLink>
      <button class="search" @click="searching = true"><PhMagnifyingGlass :size="16" /><span class="cut">Search sites, computers, tickets</span><kbd>Ctrl K</kbd></button>
      <div class="tools">
        <span class="live" role="status"><i class="dot" :class="status.tone" />{{ status.text }}</span>
        <button v-note="theme === 'dark' ? 'Light' : 'Dark'" class="icon-btn" :aria-label="theme === 'dark' ? 'Switch to light' : 'Switch to dark'" @click="setTheme(theme === 'dark' ? 'light' : 'dark')">
          <PhSun v-if="theme === 'dark'" :size="18" /><PhMoon v-else :size="18" />
        </button>
      </div>
    </header>

    <nav class="nav no-print" aria-label="Pages">
      <RouterLink v-for="i in items" :key="i.to" v-note="small ? i.text : ''" :to="i.to" :class="{ on: here(i.to) }" :aria-current="here(i.to) ? 'page' : undefined">
        <component :is="i.icon" :size="18" :weight="here(i.to) ? 'fill' : 'regular'" /><span class="text">{{ i.text }}</span>
        <b v-if="i.count" :class="i.count.tone">{{ i.count.n }}</b>
      </RouterLink>
      <div class="foot">
        <RouterLink v-note="small ? 'TV wall' : ''" to="/wall"><PhTelevision :size="18" /><span class="text">TV wall</span></RouterLink>
        <a v-note="small ? 'Current dashboard' : 'Change ping targets and limits here'" :href="old" target="_blank" rel="noopener"><PhArrowSquareOut :size="18" /><span class="text">Current dashboard</span></a>
        <button :aria-label="small ? 'Show names' : 'Icons only'" @click="small = !small"><PhSidebarSimple :size="18" /><span class="text">Icons only</span></button>
      </div>
    </nav>

    <main ref="main" class="main">
      <div v-if="connection === 'down' || connection === 'behind'" class="band" :class="connection === 'down' ? 'err' : 'warn'" role="alert">
        <PhWarningCircle :size="18" />
        <span v-if="connection === 'down'">The dashboard that runs the checks is not answering. These are the last results{{ state?.engine.seenAt ? `, from ${ago(state.engine.seenAt, now)}` : '' }}.</span>
        <span v-else>Connection lost, trying again. What you see {{ state ? `is from ${ago(heardAt, now)}` : 'will appear when it is back' }}.</span>
      </div>
      <RouterView v-slot="{ Component }"><component :is="Component" :key="route.path.split('/')[1] + (route.params.slug ?? '')" /></RouterView>
    </main>

    <PanelHost class="no-print" />
    <Palette v-if="searching" @close="searching = false" />
  </div>
</template>

<style scoped>
.shell { display: grid; grid-template: 48px minmax(0, 1fr) / 200px minmax(0, 1fr) auto; height: 100%; }
.shell.small { grid-template-columns: 52px minmax(0, 1fr) auto; }
.top { grid-column: 1 / -1; display: grid; grid-template-columns: 1fr minmax(0, 420px) 1fr; align-items: center; gap: 16px; padding: 0 12px 0 14px; background: var(--panel); border-bottom: 1px solid var(--line); z-index: 20; }
.brand { display: flex; align-items: center; gap: 10px; font-weight: 600; font-size: 14px; white-space: nowrap; justify-self: start; }
.search { display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 6px 0 10px; border-radius: 8px; background: var(--panel-3); color: var(--ink-3); min-width: 0; }
.search:hover { color: var(--ink-2); }
kbd { margin-left: auto; font: 500 11px/18px var(--font); padding: 0 6px; border-radius: 5px; background: var(--panel); border: 1px solid var(--line-strong); white-space: nowrap; }
.tools { display: flex; align-items: center; gap: 8px; justify-self: end; }
.live { display: inline-flex; align-items: center; gap: 7px; font-size: 12px; font-weight: 500; color: var(--ink-2); white-space: nowrap; }

.nav { background: var(--panel); border-right: 1px solid var(--line); padding: 10px 8px; display: flex; flex-direction: column; gap: 2px; overflow-y: auto; overflow-x: hidden; }
.nav a, .nav button { display: flex; align-items: center; gap: 10px; height: 34px; padding: 0 9px; border-radius: 8px; font-weight: 500; color: var(--ink-2); white-space: nowrap; flex: none; width: 100%; }
.nav a:hover, .nav button:hover { background: var(--panel-3); color: var(--ink); }
.nav a.on { background: var(--accent-soft); color: var(--accent-text); }
.nav b { margin-left: auto; min-width: 20px; height: 18px; padding: 0 6px; border-radius: 9px; font-size: 11px; line-height: 18px; text-align: center; font-weight: 600; font-variant-numeric: tabular-nums; }
.nav b.err { background: var(--err-fill); color: #fff; }
.nav b.warn { background: var(--warn-soft); color: var(--warn); }
.foot { margin-top: auto; padding-top: 10px; display: flex; flex-direction: column; gap: 2px; }
.small .text { display: none; }
.small .nav a { position: relative; }
.small .nav b { position: absolute; top: 1px; right: -1px; min-width: 15px; height: 15px; line-height: 15px; font-size: 10px; padding: 0 4px; }

.main { overflow-y: auto; overflow-x: hidden; min-width: 0; scrollbar-gutter: stable; }
.main > .band { margin: 12px 24px 0; }

@media (max-width: 720px) {
  .shell, .shell.small { grid-template: 48px minmax(0, 1fr) / minmax(0, 1fr); }
  .top { grid-template-columns: auto minmax(0, 1fr) auto; gap: 10px; }
  .brand span, kbd { display: none; }
  .main { scrollbar-gutter: auto; }
  .main > .band { margin: 12px 12px 0; }
  .nav { position: fixed; inset: auto 0 0; z-index: 20; flex-direction: row; justify-content: space-between; gap: 0; padding: 4px 6px calc(4px + env(safe-area-inset-bottom)); border: 0; border-top: 1px solid var(--line); }
  .nav a { position: relative; flex: 1; height: 44px; justify-content: center; padding: 0; }
  .nav .text, .foot { display: none; }
  .nav b { position: absolute; top: 3px; left: calc(50% + 4px); margin: 0; min-width: 16px; height: 16px; line-height: 16px; padding: 0 4px; font-size: 10px; }
}
@media print {
  .shell { display: block; height: auto; }
  .main { overflow: visible; }
}
</style>
