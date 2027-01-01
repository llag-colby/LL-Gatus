<script setup lang="ts">
import { computed, ref } from 'vue'
import { hideNote, showNote } from '../lib/note'
import { fleetOrder, fleetState, fleetWord, riskLevel, type FleetState } from '../lib/fleet'
import { plural, userName } from '../lib/format'
import type { Machine } from '../lib/types'
import { useWidth } from '../lib/size'

// Every computer there is, one square each, grouped by site. Nothing is
// summed up: a square is a machine, and a click opens it.
const props = withDefaults(defineProps<{
  machines: Machine[]
  names: Record<string, string>
  act: Set<string>
  now: number
  mode?: 'state' | 'risk'
  /** Fades everything but one state. */
  only?: FleetState | null
  cell?: number
  rows?: number
  labels?: boolean
  /** Larger labels, for the TV wall. */
  scale?: number
}>(), { mode: 'state', cell: 13, labels: true, scale: 1 })
const emit = defineEmits<{ pick: [name: string] }>()

const gap = computed(() => 22 * props.scale)
const box = ref<HTMLElement | null>(null)
const width = useWidth(box, 1100)

const blocks = computed(() => {
  const by = new Map<string, Machine[]>()
  for (const m of props.machines) {
    const k = m.site ?? ''
    by.set(k, [...(by.get(k) ?? []), m])
  }
  // As flat as it goes: on one line if that is not too tall, else on two.
  const sizes = [...by].sort((a, b) => (a[0] ? 0 : 1) - (b[0] ? 0 : 1) || b[1].length - a[1].length).map(([slug, l]) => ({ n: l.length, text: (6.4 * (props.names[slug] ?? 'Not matched to a site').length + 26) * props.scale }))
  const linesAt = (rows: number) => {
    let lines = 1, used = 0
    for (const s of sizes) {
      const w = Math.max(props.labels ? s.text : 0, Math.ceil(s.n / rows) * props.cell)
      if (used && used + w > width.value) { lines++; used = 0 }
      used += w + gap.value
    }
    return lines
  }
  const rows = (from: number, to: number, most: number) => {
    for (let r = from; r <= to; r++) if (linesAt(r) <= most) return r
  }
  const alone = Math.ceil(props.machines.length / Math.max(1, Math.floor(width.value / props.cell)))
  const wanted = props.rows ?? (sizes.length < 2 ? Math.max(2, alone) : rows(6, 11, 1) ?? rows(6, 13, 2) ?? 9)
  return [...by].map(([slug, list]) => {
    const squares = list.map((m) => ({ m, s: fleetState(m, props.act, props.now), r: riskLevel(m) }))
    squares.sort((a, b) => props.mode === 'risk'
      ? b.r - a.r || a.m.name.localeCompare(b.m.name)
      : fleetOrder.indexOf(a.s) - fleetOrder.indexOf(b.s) || a.m.name.localeCompare(b.m.name))
    const rows = Math.min(wanted, Math.max(list.length, 1))
    return { slug, name: slug ? props.names[slug] ?? slug : 'Not matched to a site', squares, rows, cols: Math.ceil(list.length / rows) }
  }).sort((a, b) => (a.slug ? 0 : 1) - (b.slug ? 0 : 1) || b.squares.length - a.squares.length || a.name.localeCompare(b.name))
})

type Block = (typeof blocks.value)[number]
function under(e: MouseEvent, b: Block) {
  const r = (e.currentTarget as Element).getBoundingClientRect()
  const col = Math.floor((e.clientX - r.left) / props.cell), row = Math.floor((e.clientY - r.top) / props.cell)
  const hit = row < b.rows && col >= 0 && row >= 0 ? b.squares[col * b.rows + row] : undefined
  return { hit, left: r.left + col * props.cell, top: r.top + row * props.cell }
}
const over = ref('')
function point(e: PointerEvent, b: Block) {
  const { hit, left, top } = under(e, b)
  over.value = hit?.m.id ?? ''
  if (!hit) return hideNote()
  const what = props.mode === 'risk' ? plural(hit.m.critical ?? 0, 'critical vulnerability', 'critical vulnerabilities') : fleetWord[hit.s]
  showNote(`${hit.m.name}${hit.m.user ? ` (${userName(hit.m.user)})` : ''}: ${what}`, { left, top, width: props.cell, bottom: top + props.cell })
}
function pick(e: MouseEvent, b: Block) {
  const { hit } = under(e, b)
  if (hit) { hideNote(); emit('pick', hit.m.name) }
}
const leave = () => { over.value = ''; hideNote() }
</script>

<template>
  <div ref="box" class="fleet" :style="{ gap: `${16 * scale}px ${gap}px`, '--t': `${12 * scale}px` }">
    <div v-for="b in blocks" :key="b.slug" class="block">
      <p v-if="labels"><component :is="b.slug ? 'router-link' : 'span'" :to="`/sites/${b.slug}`">{{ b.name }}</component> <span class="num">{{ b.squares.length }}</span></p>
      <svg :width="b.cols * cell" :height="b.rows * cell" role="img" :aria-label="`${b.name}: ${plural(b.squares.length, 'computer')}`"
        @pointermove="point($event, b)" @pointerleave="leave" @click="pick($event, b)">
        <rect v-for="(q, i) in b.squares" :key="q.m.id" :x="Math.floor(i / b.rows) * cell + 1" :y="(i % b.rows) * cell + 1" :width="cell - 2" :height="cell - 2" :rx="cell / 5"
          :class="[mode === 'risk' ? `r${q.r}` : q.s, { dim: only && only !== q.s, over: over === q.m.id }]" />
      </svg>
    </div>
  </div>
</template>

<style scoped>
.fleet { display: flex; flex-wrap: wrap; align-items: flex-start; }
.block p { font-size: var(--t); line-height: 1.34; margin: 0 0 6px 1px; font-weight: 500; white-space: nowrap; }
.block p span.num { color: var(--ink-3); font-weight: 400; }
.block p a:hover { text-decoration: underline; text-underline-offset: 2px; }
svg { cursor: pointer; }
rect { transition: opacity 0.14s; }
.fine { fill: var(--fleet-ok); }
.old { fill: var(--warn-edge); }
.act { fill: var(--err-fill); }
/* Not seen: an empty outline, because nobody knows. */
.away { fill: var(--panel); stroke: var(--control-border); stroke-width: 1.25; }
.r0 { fill: var(--panel); stroke: var(--line-strong); stroke-width: 1; }
.r1 { fill: var(--r1); }
.r2 { fill: var(--r2); }
.r3 { fill: var(--r3); }
.r4 { fill: var(--r4); }
.dim { opacity: 0.16; }
.over { stroke: var(--ink); stroke-width: 2; opacity: 1; }
</style>
