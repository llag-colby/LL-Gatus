<script setup lang="ts">
import './wall.css'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PhDesktop, PhPhone, PhShieldCheck, PhWifiHigh } from '@phosphor-icons/vue'
import { now } from '../../lib/live'
import { brief, bytes, carrier, num } from '../../lib/format'
import type { Check, Group, Site, State } from '../../lib/types'
import WallIssues from './WallIssues.vue'

const props = defineProps<{ state: State; em: number }>()

// As many columns as make the tiles largest. A tile wants to be about as wide
// as an address and a time, and as tall as two links and a footer.
const area = ref<HTMLElement | null>(null), size = ref({ w: 1400, h: 950 })
const watcher = new ResizeObserver(([e]) => { size.value = { w: e.contentRect.width, h: e.contentRect.height } })
onMounted(() => { if (area.value) watcher.observe(area.value) })
onBeforeUnmount(() => watcher.disconnect())
const tiles = computed(() => props.state.sites.length + props.state.groups.length)
const grid = computed(() => {
  let best = { cols: 1, fit: 0 }
  for (let cols = 1; cols <= tiles.value; cols++) {
    const rows = Math.ceil(tiles.value / cols), gap = 0.9 * props.em
    const fit = Math.min((size.value.w - gap * (cols - 1)) / cols / 20, (size.value.h - gap * (rows - 1)) / rows / 14)
    if (fit > best.fit) best = { cols, fit }
  }
  return best
})
// The text inside a tile grows and shrinks with the tile.
const text = computed(() => Math.min(grid.value.fit, props.em * 1.35))

const value = (c: Check) => {
  if (c.state === 'down') return `Down${c.since ? ` ${brief(now.value - c.since)}` : ''}`
  if (c.state === 'stale') return 'No news'
  if (c.state === 'off') return 'Paused'
  if (c.counts?.totalBytes) return `${bytes(c.counts.freeBytes)} free`
  return c.ms >= 0 ? `${c.ms} ms` : ''
}
const bad = (c?: Check) => !!c && (c.state === 'down' || c.state === 'warn' || c.state === 'stale')
const lines = (g: Group) => (g.kind !== 'domain' ? g.checks.map((c) => ({ name: c.label, c })) : g.checks.filter((c) => !c.label.startsWith('DNS ')).map((c) => {
  const dns = g.checks.find((d) => d.label === `DNS ${c.label}`)
  return { name: c.label, c: c.state === 'ok' && dns && dns.state !== 'ok' ? dns : c }
}))
const phones = (s: Site) => {
  const n = s.phones?.counts
  return !s.phones ? '' : s.phones.state === 'down' ? 'Down' : n?.offline ? `${n.offline} off` : n?.total ? String(n.total) : 'On'
}
const aps = (s: Site) => {
  const n = s.wifi?.counts ?? {}, total = n.apsCountedTotal ?? n.apsTotal ?? 0, off = total - (n.apsCountedOnline ?? n.apsOnline ?? total)
  return s.wifi?.state === 'down' ? 'Down' : off > 0 ? `${off} off` : String(total || 'On')
}
const links = computed(() => props.state.sites.flatMap((s) => s.links))
const up = computed(() => links.value.filter((l) => l.state === 'ok' || l.state === 'warn').length)
const act = computed(() => props.state.security.act.filter((a) => a.state !== 'working').length)
</script>

<template>
  <div class="over">
    <div ref="area" class="area">
      <div class="tiles" :style="{ gridTemplateColumns: `repeat(${grid.cols}, minmax(0, 1fr))`, fontSize: `${text}px` }">
        <section v-for="s in state.sites" :key="s.slug" class="tile" :class="s.state">
          <h2>{{ s.name }}</h2>
          <ul>
            <li v-for="l in s.links" :key="l.key" :class="l.state">
              <i class="dot" :class="l.state" /><span class="cut">{{ carrier(l) }}</span><b>{{ value(l) }}</b><code>{{ l.host }}</code>
            </li>
          </ul>
          <footer>
            <span v-if="s.phones" :class="{ bad: bad(s.phones) }"><PhPhone size="1.15em" />{{ phones(s) }}</span>
            <span v-if="s.wifi" :class="{ bad: bad(s.wifi) }"><PhWifiHigh size="1.15em" />{{ aps(s) }}</span>
            <span v-if="s.firewall" :class="{ bad: bad(s.firewall) }"><PhShieldCheck size="1.15em" />{{ s.firewall.state === 'ok' ? '' : s.firewall.state === 'down' ? 'Down' : 'Look' }}</span>
            <span v-if="s.machines" :class="{ bad: s.machines.act }"><PhDesktop size="1.15em" />{{ s.machines.act ? `${s.machines.act} at risk` : s.machines.total }}</span>
          </footer>
        </section>
        <section v-for="g in state.groups" :key="g.name" class="tile" :class="g.state === 'down' ? 'warn' : g.state">
          <h2>{{ g.name }}</h2>
          <ul class="tight"><li v-for="l in lines(g)" :key="l.c.key" :class="l.c.state"><i class="dot" :class="l.c.state" /><span class="cut">{{ l.name }}</span><b>{{ value(l.c) }}</b></li></ul>
        </section>
      </div>
    </div>

    <aside>
      <section class="w-sec attention"><h2>Needs attention<span>{{ state.issues.length || '' }}</span></h2><WallIssues :issues="state.issues" :em="em" /></section>
      <dl class="w-nums">
        <div><dt>Links up</dt><dd :class="{ 't-warn': up < links.length }">{{ up }}<i>of {{ links.length }}</i></dd></div>
        <div v-if="state.security.known"><dt>Threats to act on</dt><dd :class="{ 't-err': act }">{{ act }}</dd></div>
        <div v-if="state.desk.known"><dt>Open tickets</dt><dd>{{ num(state.desk.open) }}</dd></div>
        <div v-if="state.desk.known"><dt>Past SLA</dt><dd :class="{ 't-warn': state.desk.breached }">{{ state.desk.breached }}</dd></div>
      </dl>
    </aside>
  </div>
</template>

<style scoped>
.over { flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr) 33em; gap: 1.1em; }
.area { min-width: 0; min-height: 0; position: relative; }
.tiles { position: absolute; inset: 0; display: grid; grid-auto-rows: minmax(0, 1fr); gap: 0.8em; }
.tile { background: var(--panel); border: 1px solid var(--line); border-radius: 0.8em; padding: 0.75em 0.95em 0.7em; display: flex; flex-direction: column; min-width: 0; overflow: hidden; box-shadow: var(--shadow-rest); }
.tile.warn { border-color: var(--warn-edge); background: color-mix(in oklab, var(--warn-soft) 42%, var(--panel)); }
.tile.down { border-color: var(--err-fill); background: var(--err-soft); }
.tile.stale { border-color: var(--control-border); }
h2 { font-size: 1.28em; line-height: 1.25; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.tile ul { flex: 1; display: flex; flex-direction: column; justify-content: space-evenly; min-height: 0; }
li { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; column-gap: 0.55em; line-height: 1.28; }
li .dot { width: 0.6em; height: 0.6em; }
li b { font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
li span { color: var(--ink-2); }
/* The address has the whole line to itself, so the longest one fits. */
code { grid-column: 2 / -1; font: 0.95em/1.3 var(--mono); color: var(--ink-3); white-space: nowrap; letter-spacing: -0.01em; }
li.down b, li.down span { color: var(--err); }
li.warn b { color: var(--warn); }
li.stale b { color: var(--ink-2); }
footer { display: flex; gap: 1.1em; color: var(--ink-2); font-size: 1.02em; white-space: nowrap; min-height: 1.3em; }
footer span { display: inline-flex; align-items: center; gap: 0.35em; font-variant-numeric: tabular-nums; }
footer .bad { color: var(--warn); font-weight: 600; }
aside { display: flex; flex-direction: column; gap: 1.1em; min-height: 0; }
.attention { flex: 1; }
.w-nums { grid-template-columns: 1fr 1fr; }
.w-nums > :last-child:nth-child(odd) { grid-column: 1 / -1; }
</style>
