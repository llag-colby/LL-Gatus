<script setup lang="ts" generic="T">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { PhCaretDown, PhCaretUp } from '@phosphor-icons/vue'
import { useWidth } from '../lib/size'

// A table that draws only the rows near the screen, so a thousand computers
// scroll as smoothly as ten. Columns can be sorted, and the less important
// ones leave when there is no room.

export interface Col<R> {
  key: string
  label: string
  width?: string
  right?: boolean
  /** May leave when there is no room; the highest number leaves first. */
  drop?: number
  sort?: (row: R) => number | string
  /** Largest first on the first click. */
  desc?: boolean
}
const props = defineProps<{
  rows: T[]
  cols: Col<T>[]
  id: (row: T) => string
  picked?: string
  sortBy?: string
  sortDown?: boolean
}>()
const emit = defineEmits<{ pick: [row: T] }>()
defineSlots<{ [name: string]: (p: { row: T }) => unknown }>()

const ROW = 36
const box = ref<HTMLElement | null>(null), body = ref<HTMLElement | null>(null)
const width = useWidth(box, 1200)
const need = (c: Col<T>) => parseInt(c.width ?? '180')
const shown = computed(() => {
  const cols = [...props.cols]
  let total = cols.reduce((n, c) => n + need(c), 0)
  for (const c of props.cols.filter((x) => x.drop).sort((a, b) => b.drop! - a.drop!)) {
    if (total <= width.value) break
    total -= need(c)
    cols.splice(cols.indexOf(c), 1)
  }
  return cols
})

const tight = computed(() => shown.value.reduce((n, c) => n + need(c), 0))
const size = (c: Col<T>) => (tight.value > width.value ? `${(100 * need(c)) / tight.value}%` : c.width)

const sortKey = ref(props.sortBy ?? ''), down = ref(!!props.sortDown)
function sort(c: Col<T>) {
  if (!c.sort) return
  if (sortKey.value === c.key) down.value = !down.value
  else { sortKey.value = c.key; down.value = !!c.desc }
}
const sorted = computed(() => {
  const by = props.cols.find((c) => c.key === sortKey.value)?.sort
  if (!by) return props.rows
  const sign = down.value ? -1 : 1
  return [...props.rows].sort((a, b) => {
    const x = by(a), y = by(b)
    // Blanks last, whichever way it is sorted.
    if (x === '' || y === '') return x === y ? 0 : x === '' ? 1 : -1
    return (typeof x === 'string' ? x.localeCompare(y as string, undefined, { numeric: true }) : x - (y as number)) * sign
  })
})

const from = ref(0), to = ref(60)
let scroller: HTMLElement | null = null, frame = 0
function look() {
  frame = 0
  if (!body.value || !scroller) return
  const above = scroller.getBoundingClientRect().top - body.value.getBoundingClientRect().top
  from.value = Math.max(0, Math.floor(above / ROW) - 12)
  to.value = from.value + Math.ceil(scroller.clientHeight / ROW) + 24
}
const onScroll = () => { frame ||= requestAnimationFrame(look) }
onMounted(() => {
  scroller = box.value?.closest<HTMLElement>('.main') ?? document.documentElement
  scroller.addEventListener('scroll', onScroll, { passive: true })
  addEventListener('resize', onScroll)
  look()
})
onBeforeUnmount(() => {
  scroller?.removeEventListener('scroll', onScroll)
  removeEventListener('resize', onScroll)
  cancelAnimationFrame(frame)
})
watch(() => props.rows.length, onScroll)
const visible = computed(() => sorted.value.slice(from.value, to.value))

function key(e: KeyboardEvent, row: T) {
  const el = e.currentTarget as HTMLElement
  if (e.key === 'Enter') emit('pick', row)
  else if (e.key === 'ArrowDown') (el.nextElementSibling as HTMLElement | null)?.focus()
  else if (e.key === 'ArrowUp') (el.previousElementSibling as HTMLElement | null)?.focus()
  else return
  e.preventDefault()
}
</script>

<template>
  <div ref="box">
    <table class="table vt">
      <colgroup><col v-for="c in shown" :key="c.key" :style="{ width: size(c) }"></colgroup>
      <thead>
        <tr>
          <th v-for="c in shown" :key="c.key" :class="{ r: c.right }" :aria-sort="sortKey === c.key ? (down ? 'descending' : 'ascending') : undefined">
            <button v-if="c.sort" class="sort" :class="{ on: sortKey === c.key }" @click="sort(c)">
              {{ c.label }}<component :is="down ? PhCaretDown : PhCaretUp" v-if="sortKey === c.key" :size="11" weight="bold" />
            </button>
            <template v-else>{{ c.label }}</template>
          </th>
        </tr>
      </thead>
      <tbody ref="body">
        <tr v-if="from > 0" aria-hidden="true" class="gap"><td :colspan="shown.length" :style="{ height: `${from * ROW}px` }" /></tr>
        <tr v-for="row in visible" :key="id(row)" class="click" :class="{ on: picked === id(row) }" tabindex="0" @click="emit('pick', row)" @keydown="key($event, row)">
          <td v-for="c in shown" :key="c.key" :class="{ r: c.right }"><div class="cell"><slot :name="c.key" :row="row" /></div></td>
        </tr>
        <tr v-if="to < sorted.length" aria-hidden="true" class="gap"><td :colspan="shown.length" :style="{ height: `${(sorted.length - to) * ROW}px` }" /></tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.vt { table-layout: fixed; }
.cell { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; line-height: 24px; }
.gap td { padding: 0; border: 0; }
.sort { display: inline-flex; align-items: center; gap: 4px; font-weight: 500; }
.sort:hover, .sort.on { color: var(--ink); }
tr:focus-visible { outline-offset: -2px; }
</style>
