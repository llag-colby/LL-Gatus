<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { PhBugBeetle } from '@phosphor-icons/vue'
import { useWidth } from '../lib/size'
import { uptime } from '../lib/format'
import type { Site } from '../lib/types'
import CheckCell from './CheckCell.vue'
import DayStrip from './DayStrip.vue'
import GearCell from './GearCell.vue'

// Every site in one picture: a row is a site, a column is something it needs
// to work. Reading across answers "what is wrong there", down "where else".
const props = defineProps<{ sites: Site[] }>()
const router = useRouter()
const box = ref<HTMLElement | null>(null)
const width = useWidth(box, 1000)
const has = computed(() => ({
  // On a phone the two links of a site stand under each other.
  second: width.value > 560 && props.sites.some((s) => s.links.length > 1),
  phones: width.value > 560,
  gear: width.value > 640 && props.sites.some((s) => s.firewall || s.wifi),
  machines: width.value > 680 && props.sites.some((s) => s.machines),
  days: width.value > 800,
  number: width.value > 1000,
}))
const rank = { down: 0, warn: 1, stale: 2, none: 3, off: 4, ok: 5 }
// Trouble first, then by name. A healthy site never jumps around.
const rows = computed(() => [...props.sites].sort((a, b) => Math.min(rank[a.state], 2) - Math.min(rank[b.state], 2) || (rank[a.state] < 3 ? 0 : 1) - (rank[b.state] < 3 ? 0 : 1) || a.name.localeCompare(b.name)))
const short = computed(() => width.value < 900)
const wide = computed(() => width.value > 1060)
</script>

<template>
  <div ref="box" class="board">
    <table class="table">
      <thead>
        <tr>
          <th>Site</th><th>{{ has.second ? 'Link 1' : 'Internet' }}</th><th v-if="has.second">Link 2</th><th v-if="has.phones">Phones</th><th v-if="has.gear">Gear</th>
          <th v-if="has.machines">Computers</th><th v-if="has.days" class="r">{{ has.number ? 'Connected, last 30 days' : 'Last 14 days' }}</th>
        </tr>
      </thead>
      <TransitionGroup tag="tbody" name="move">
        <tr v-for="s in rows" :key="s.slug" class="click" tabindex="0" @click="router.push(`/sites/${s.slug}`)" @keydown.enter="router.push(`/sites/${s.slug}`)">
          <td class="name">{{ s.name }}</td>
          <td v-if="has.second" class="l"><CheckCell :check="s.links[0]" kind="link" :short="short" /></td>
          <td v-else class="stack"><CheckCell v-for="l in s.links" :key="l.key" :check="l" kind="link" /></td>
          <td v-if="has.second" class="l"><CheckCell :check="s.links[1]" kind="link" :short="short" /></td>
          <td v-if="has.phones"><CheckCell :check="s.phones" kind="phones" :short="short" /></td>
          <td v-if="has.gear"><GearCell :firewall="s.firewall" :wifi="s.wifi" /></td>
          <td v-if="has.machines" class="m">
            <template v-if="s.machines">{{ s.machines.total }}<b v-if="s.machines.act" v-note="`${s.machines.act} with a threat to act on`" class="t-err"><PhBugBeetle :size="14" weight="fill" />{{ s.machines.act }}</b></template>
          </td>
          <td v-if="has.days" class="d"><DayStrip :strip="s.strip" :step="wide ? 6 : 5" :days="has.number ? 30 : 14" /><span v-if="has.number" class="num" :class="{ low: s.month >= 0 && s.month < 0.995 }">{{ uptime(s.month) }}</span></td>
        </tr>
      </TransitionGroup>
    </table>
  </div>
</template>

<style scoped>
.table td { height: 38px; }
.table td:not(:first-child):not(:last-child), .table th:not(:first-child):not(:last-child) { padding: 0 9px; }
.name { font-weight: 500; white-space: nowrap; }
.l { width: 21%; }
.l :deep(.cell) { max-width: 210px; }
.stack { padding-block: 6px !important; }
.m { font-variant-numeric: tabular-nums; white-space: nowrap; }
.m b { font-weight: 600; margin-left: 8px; display: inline-flex; align-items: center; gap: 3px; vertical-align: -2px; }
.d { white-space: nowrap; }
td.d > :deep(svg) { display: inline-block; vertical-align: middle; }
.d { text-align: right; }
.d .num { display: inline-block; width: 52px; color: var(--ink-2); }
.d .low { color: var(--warn); font-weight: 500; }
.move-move { transition: transform 0.24s ease-out; }
</style>
