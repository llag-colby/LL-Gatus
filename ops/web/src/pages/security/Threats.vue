<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { PhMagnifyingGlass } from '@phosphor-icons/vue'
import { now, state } from '../../lib/live'
import { usePanel } from '../../lib/panel'
import { useQuery } from '../../lib/query'
import { ago, kindWord, num, threatName, threatTone, threatWord } from '../../lib/format'
import type { Security, Threat } from '../../lib/types'
import VTable, { type Col } from '../../parts/VTable.vue'

const props = defineProps<{ sec: Security }>()
const panel = usePanel(), route = useRoute()
const show = useQuery('show', 'all'), kind = useQuery('kind'), site = useQuery('site'), find = useQuery('q')
const names = computed(() => Object.fromEntries((state.value?.sites ?? []).map((s) => [s.slug, s.name])))

const needs = (t: Threat) => t.open && (t.state === 'failed' || t.state === 'active' || t.state === 'working')
const tests: Record<string, (t: Threat) => boolean> = {
  all: () => true, act: needs, close: (t) => t.open && !needs(t), closed: (t) => !t.open,
}
const scoped = computed(() => props.sec.threats.filter((t) => (!kind.value || kindWord(t.kind) === kind.value) && (!site.value || (t.site || 'none') === site.value)
  && (!find.value || `${t.name} ${t.machine} ${t.kind}`.toLowerCase().includes(find.value.toLowerCase()))))
const chips = computed(() => [['all', 'All'], ['act', 'Needs action'], ['close', 'Waiting to be closed'], ['closed', 'Closed']].map(([id, text]) => ({ id, text, n: scoped.value.filter(tests[id]).length })))
const rows = computed(() => scoped.value.filter(tests[show.value] ?? tests.all))
const kinds = computed(() => [...new Set(props.sec.threats.map((t) => kindWord(t.kind)))].sort())
const sites = computed(() => [...new Set(props.sec.threats.map((t) => t.site || 'none'))].map((s) => ({ id: s, name: names.value[s] ?? 'Not matched to a site' })).sort((a, b) => a.name.localeCompare(b.name)))
const order = { failed: 0, active: 1, working: 2, contained: 3, benign: 4 }
const cols: Col<Threat>[] = [
  { key: 'state', label: 'State', width: '150px', sort: (t) => order[t.state] },
  { key: 'name', label: 'Threat', sort: (t) => threatName(t) },
  { key: 'kind', label: 'Kind', width: '150px', drop: 1, sort: (t) => kindWord(t.kind) },
  { key: 'machine', label: 'Computer', width: '190px', drop: 0.5, sort: (t) => t.machine },
  { key: 'site', label: 'Site', width: '150px', drop: 2, sort: (t) => names.value[t.site ?? ''] ?? '' },
  { key: 'by', label: 'Caught by', width: '200px', drop: 3, sort: (t) => t.engines?.[0] ?? '' },
  { key: 'at', label: 'Found', width: '120px', right: true, sort: (t) => t.at, desc: true },
]
</script>

<template>
  <section class="sec">
    <div class="sec-head">
      <button v-for="c in chips" :key="c.id" class="chip" :aria-pressed="show === c.id" @click="show = c.id">{{ c.text }}<span class="n">{{ num(c.n) }}</span></button>
      <div class="end filters">
        <label class="field"><span class="sr">Kind</span><select v-model="kind"><option value="">Every kind</option><option v-for="k in kinds" :key="k">{{ k }}</option></select></label>
        <label class="field"><span class="sr">Site</span><select v-model="site"><option value="">Every site</option><option v-for="s in sites" :key="s.id" :value="s.id">{{ s.name }}</option></select></label>
        <label class="field"><PhMagnifyingGlass :size="15" /><input v-model="find" placeholder="Name or computer" aria-label="Find a threat" size="16"></label>
      </div>
    </div>
    <VTable v-if="rows.length" :rows="rows" :cols="cols" :id="(t) => t.id" :picked="String(route.query.threat ?? '')" sort-by="at" sort-down @pick="panel.open('threat', $event.id)">
      <template #state="{ row }"><span class="pill" :class="threatTone[row.state]">{{ threatWord[row.state] }}</span></template>
      <template #name="{ row }"><b style="font-weight: 500">{{ threatName(row) }}</b></template>
      <template #kind="{ row }">{{ kindWord(row.kind) }}</template>
      <template #machine="{ row }"><span class="mono">{{ row.machine }}</span></template>
      <template #site="{ row }">{{ names[row.site ?? ''] ?? '' }}</template>
      <template #by="{ row }"><span class="ink2">{{ row.engines?.[0] }}</span></template>
      <template #at="{ row }"><span class="ink2">{{ ago(row.at, now) }}</span></template>
    </VTable>
    <div v-else class="empty plain"><b>Nothing matches</b><span>Threats from the last 30 days, and every open one, are listed here.</span></div>
  </section>
</template>

<style scoped>
.filters { flex-wrap: wrap; }
</style>
