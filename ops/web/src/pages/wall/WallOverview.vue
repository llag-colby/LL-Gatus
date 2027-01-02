<script setup lang="ts">
import './wall.css'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { connection } from '../../lib/live'
import { totals } from '../../lib/boxes'
import { num } from '../../lib/format'
import type { State } from '../../lib/types'
import GroupTile from '../../parts/GroupTile.vue'
import SiteTile from '../../parts/SiteTile.vue'
import WallIssues from './WallIssues.vue'

const props = defineProps<{ state: State; em: number }>()

// As many columns as make the tiles largest. A tile wants to be about as wide
// as an address and a time, and as tall as two links and a footer.
const area = ref<HTMLElement | null>(null), size = ref({ w: 1400, h: 950 })
const watcher = new ResizeObserver(([e]) => { size.value = { w: e.contentRect.width, h: e.contentRect.height } })
onMounted(() => { if (area.value) watcher.observe(area.value) })
onBeforeUnmount(() => watcher.disconnect())
const tiles = computed(() => props.state.sites.length + props.state.groups.length)
// A site with its modems watched, or something extra, has a row more.
const tall = computed(() => 11.9 + 3.75 * Math.max(0, ...props.state.sites.map((s) => Number(!!s.modems?.length) + Number(!!s.other?.length))))
const grid = computed(() => {
  let best = { cols: 1, fit: 0 }
  for (let cols = 1; cols <= tiles.value; cols++) {
    const rows = Math.ceil(tiles.value / cols), gap = 0.9 * props.em
    const fit = Math.min((size.value.w - gap * (cols - 1)) / cols / 20, (size.value.h - gap * (rows - 1)) / rows / tall.value)
    if (fit > best.fit) best = { cols, fit }
  }
  return best
})
// The text inside a tile grows and shrinks with the tile.
const text = computed(() => Math.min(grid.value.fit, props.em * 1.35))

const act = computed(() => props.state.security.act.filter((a) => a.state !== 'working').length)
const sums = computed(() => {
  const d = props.state.desk, out: { label: string; value: string; of?: string; state: string }[] =
    totals(props.state).map((t) => ({ label: t.label, value: num(t.up), of: num(t.of), state: t.state }))
  if (props.state.security.known) out.push({ label: 'Threats to act on', value: num(act.value), state: act.value ? 'down' : 'ok' })
  if (d.known) out.push({ label: 'Tickets past SLA', value: num(d.breached), of: num(d.open), state: d.breached ? 'warn' : 'ok' })
  return out
})
</script>

<template>
  <div class="over">
    <div ref="area" class="area">
      <div class="tiles" :class="{ old: connection === 'down' }" :style="{ gridTemplateColumns: `repeat(${grid.cols}, minmax(0, 1fr))`, fontSize: `${text}px` }">
        <SiteTile v-for="s in state.sites" :key="s.slug" :site="s" host bare />
        <GroupTile v-for="g in state.groups" :key="g.name" :group="g" bare />
      </div>
    </div>

    <aside>
      <section class="w-sec attention"><h2>Needs attention<span>{{ state.issues.length || '' }}</span></h2><WallIssues :issues="state.issues" :em="em" /></section>
      <dl class="sums">
        <div v-for="k in sums" :key="k.label" class="fill" :class="k.state"><dt>{{ k.label }}</dt><dd>{{ k.value }}<i v-if="k.of">of {{ k.of }}</i></dd></div>
      </dl>
    </aside>
  </div>
</template>

<style scoped>
.over { flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr) 33em; gap: 1.1em; }
.area { min-width: 0; min-height: 0; position: relative; }
.tiles { position: absolute; inset: 0; display: grid; grid-auto-rows: minmax(0, 1fr); gap: 0.8em; }
aside { display: flex; flex-direction: column; gap: 1.1em; min-height: 0; }
.attention { flex: 1; }
.old { filter: grayscale(0.85); }
.sums { display: grid; grid-template-columns: 1fr 1fr; gap: 0.5em; margin: 0; flex: none; }
.sums > div { border-radius: 0.6em; padding: 0.45em 0.8em 0.5em; min-width: 0; }
.sums > :last-child:nth-child(odd) { grid-column: 1 / -1; }
.sums dt { font-size: 1.05em; white-space: nowrap; }
.sums dd { font-size: 1.75em; line-height: 1.2; font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
.sums i { font-style: normal; font-weight: 400; font-size: 0.56em; margin-left: 0.4em; }
</style>
