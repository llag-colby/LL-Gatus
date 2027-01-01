<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { PhMagnifyingGlass } from '@phosphor-icons/vue'
import { now } from '../../lib/live'
import { usePanel } from '../../lib/panel'
import { useQuery } from '../../lib/query'
import { ago, date, num, plural } from '../../lib/format'
import type { Security, Severity, VulnApp, VulnCVE } from '../../lib/types'
import Stat from '../../parts/Stat.vue'
import StatStrip from '../../parts/StatStrip.vue'
import VTable, { type Col } from '../../parts/VTable.vue'

const props = defineProps<{ sec: Security }>()
const panel = usePanel(), route = useRoute()
const by = useQuery('by', 'software'), level = useQuery('level'), find = useQuery('q'), attacks = useQuery('attacks')
const v = computed(() => props.sec.vulns)
const word: Record<Severity, string> = { critical: 'Critical', high: 'High', medium: 'Medium', low: 'Low' }
const tone = (s: string) => (s === 'critical' ? 'err' : s === 'high' ? 'warn' : '')
const rank = (s: string) => ['critical', 'high', 'medium', 'low'].indexOf(s)
const at = (s: Severity) => ({ path: route.path, query: { ...route.query, level: level.value === s ? undefined : s } })

const hit = (text: string) => !find.value || text.toLowerCase().includes(find.value.toLowerCase())
const place = computed(() => new Map((v.value?.apps ?? []).map((a, i) => [a.name, i + 1])))
const apps = computed(() => (v.value?.apps ?? []).filter((a) => (!level.value || a[level.value as Severity] > 0) && (!attacks.value || a.exploit) && hit(`${a.name} ${a.vendor}`)))
const cves = computed(() => (v.value?.list ?? []).filter((c) => (!level.value || c.severity === level.value) && (!attacks.value || c.exploit) && hit(`${c.id} ${c.app}`)))
const exploited = computed(() => (v.value?.list ?? []).filter((c) => c.exploit).length)
const most = computed(() => Math.max(1, ...(v.value?.apps ?? []).map((a) => a.machines)))

const appCols: Col<VulnApp>[] = [
  { key: 'place', label: 'Order', width: '72px', sort: (a) => place.value.get(a.name) ?? 0 },
  { key: 'name', label: 'Software', sort: (a) => a.name },
  { key: 'critical', label: 'Critical', width: '84px', right: true, sort: (a) => a.critical, desc: true },
  { key: 'high', label: 'High', width: '72px', right: true, sort: (a) => a.high, desc: true },
  { key: 'lower', label: 'Lower', width: '76px', right: true, drop: 3, sort: (a) => a.medium + a.low, desc: true },
  { key: 'machines', label: 'Computers', width: '240px', drop: 1, sort: (a) => a.machines, desc: true },
  { key: 'clears', label: 'Off the critical list', width: '170px', right: true, drop: 2 },
]
const cveCols: Col<VulnCVE>[] = [
  { key: 'sev', label: 'Severity', width: '130px', sort: (c) => rank(c.severity) },
  { key: 'id', label: 'Vulnerability', width: '220px', sort: (c) => c.id },
  { key: 'app', label: 'In', sort: (c) => c.app },
  { key: 'attacks', label: 'Attacks', width: '110px', drop: 1, sort: (c) => (c.exploit ? 0 : 1) },
  { key: 'published', label: 'Published', width: '110px', drop: 2, sort: (c) => c.published ?? 0, desc: true },
  { key: 'machines', label: 'Computers', width: '110px', right: true, sort: (c) => c.machines, desc: true },
]
</script>

<template>
  <template v-if="v">
    <StatStrip>
      <Stat v-for="s in v.severity" :key="s.name" :label="word[s.name]" :value="num(s.cves)" :sub="`on ${plural(s.machines, 'computer')}`" :to="at(s.name)" :on="level === s.name" />
      <Stat label="With attacks in the wild" :value="num(exploited)" sub="Attack code is public" :to="{ path: route.path, query: { ...route.query, attacks: attacks ? undefined : 'yes' } }" :on="!!attacks" />
    </StatStrip>
    <section class="sec">
      <div class="sec-head">
        <div class="segments" role="group" aria-label="List by"><button :aria-pressed="by === 'software'" @click="by = 'software'">By software</button><button :aria-pressed="by === 'cve'" @click="by = 'cve'">By vulnerability</button></div>
        <span class="facts">{{ by === 'cve' ? plural(cves.length, 'vulnerability', 'vulnerabilities') : 'Best order to patch: critical first, then the most computers' }}</span>
        <div class="end"><label class="field"><PhMagnifyingGlass :size="15" /><input v-model="find" placeholder="Software or CVE" aria-label="Find software or a vulnerability" size="18"></label></div>
      </div>
      <VTable v-if="by !== 'cve' && apps.length" key="apps" :rows="apps" :cols="appCols" :id="(a) => a.name" :picked="String(route.query.app ?? '')" sort-by="place" @pick="panel.open('app', $event.name)">
        <template #place="{ row }"><span class="ink3 num">{{ place.get(row.name) }}</span></template>
        <template #name="{ row }"><b style="font-weight: 500">{{ row.name }}</b><span v-if="row.exploit" class="pill err mini">Attacks exist</span></template>
        <template #critical="{ row }"><b v-if="row.critical" class="t-err" style="font-weight: 600">{{ row.critical }}</b><span v-else class="ink3">0</span></template>
        <template #high="{ row }"><span :class="{ ink3: !row.high }">{{ row.high }}</span></template>
        <template #lower="{ row }"><span class="ink3">{{ row.medium + row.low }}</span></template>
        <template #machines="{ row }"><span class="len"><s><i :style="{ width: `${(100 * row.machines) / most}%` }" /></s><u>{{ num(row.machines) }}</u></span></template>
        <template #clears="{ row }"><span v-if="row.critical" v-note="'Computers with no critical vulnerability left once this and everything above it is updated'">{{ num(row.clears) }} so far</span></template>
      </VTable>
      <VTable v-else-if="by === 'cve' && cves.length" key="cves" :rows="cves" :cols="cveCols" :id="(c) => c.id" :picked="String(route.query.cve ?? '')" sort-by="sev" @pick="panel.open('cve', $event.id)">
        <template #sev="{ row }"><span class="pill" :class="tone(row.severity)">{{ row.severity ? word[row.severity] : 'Unrated' }}{{ row.score ? ` ${row.score}` : '' }}</span></template>
        <template #id="{ row }"><b class="num" style="font-weight: 500">{{ row.id }}</b></template>
        <template #app="{ row }">{{ row.app }}</template>
        <template #attacks="{ row }"><span v-if="row.exploit" class="t-err">Exist</span><span v-else class="ink3">None known</span></template>
        <template #published="{ row }"><span class="ink2">{{ row.published ? date(row.published) : '' }}</span></template>
        <template #machines="{ row }">{{ num(row.machines) }}</template>
      </VTable>
      <div v-else class="empty plain"><b>Nothing matches</b><span>Try another severity or a shorter search.</span></div>
      <p v-if="sec.vulnsAt" class="foot">Read from SentinelOne {{ ago(sec.vulnsAt, now) }}.<template v-if="v.truncated"> The list was too long to read whole, so the real numbers are higher.</template></p>
    </section>
  </template>
  <div v-else class="sec"><div class="empty plain"><b>{{ sec.vulnBusy ? 'Reading the list of vulnerabilities' : 'No vulnerability list' }}</b><span>{{ sec.vulnBusy ? 'The first read can take a few minutes.' : 'SentinelOne has not shared it. The token may need the Application Risk permission.' }}</span></div></div>
</template>

<style scoped>
.mini { height: 18px; font-size: 11px; padding: 0 7px; margin-left: 8px; }
.len { display: flex; align-items: center; gap: 8px; }
.len s { flex: 1; min-width: 0; }
.len i { display: block; height: 6px; border-radius: 0 3px 3px 0; background: var(--c1); min-width: 2px; }
.len u { text-decoration: none; width: 36px; font-variant-numeric: tabular-nums; }
.foot { padding: 10px 16px; font-size: 12px; color: var(--ink-3); border-top: 1px solid var(--line); }
@media (max-width: 720px) { .mini { display: none; } }
</style>
