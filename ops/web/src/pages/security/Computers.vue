<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { PhBugBeetle, PhDownloadSimple, PhMagnifyingGlass } from '@phosphor-icons/vue'
import { now, state } from '../../lib/live'
import { usePanel } from '../../lib/panel'
import { useQuery } from '../../lib/query'
import { brief, num, userName } from '../../lib/format'
import { actNames, fleetOrder, fleetState, fleetWord, isAway } from '../../lib/fleet'
import { saveCsv } from '../../lib/csv'
import type { Machine, Security } from '../../lib/types'
import VTable, { type Col } from '../../parts/VTable.vue'

const props = defineProps<{ sec: Security; machines: Machine[] }>()
const panel = usePanel(), route = useRoute()
const show = useQuery('show', 'all'), site = useQuery('site'), find = useQuery('q')
const names = computed(() => Object.fromEntries((state.value?.sites ?? []).map((s) => [s.slug, s.name])))
const act = computed(() => actNames(props.sec.summary.act))
const missing = computed(() => !props.sec.machinesAt && props.sec.errors.length > 0)
const stand = (m: Machine) => fleetState(m, act.value, now.value)

const tests: Record<string, [string, (m: Machine) => boolean]> = {
  all: ['All', () => true],
  act: ['Open threat', (m) => act.value.has(m.name.toLowerCase())],
  old: ['Agent out of date', (m) => !m.upToDate],
  away: ['Not seen for a week', (m) => isAway(m, now.value)],
  critical: ['Critical vulnerabilities', (m) => !!m.critical],
  server: ['Servers', (m) => m.type === 'server'],
  reboot: ['Needs a restart', (m) => !!m.reboot],
  firewall: ['Firewall off', (m) => m.firewall === false],
}
const scoped = computed(() => {
  const words = find.value.toLowerCase().split(/\s+/).filter(Boolean)
  return props.machines.filter((m) => (!site.value || (m.site || 'none') === site.value) && words.every((w) => `${m.name} ${m.user} ${m.localIp} ${m.model} ${m.os} ${m.serial}`.toLowerCase().includes(w)))
})
const chips = computed(() => Object.entries(tests).map(([id, [text, test]]) => ({ id, text, n: scoped.value.filter(test).length })).filter((c) => c.n || c.id === show.value || c.id === 'all'))
const rows = computed(() => scoped.value.filter((tests[show.value] ?? tests.all)[1]))
const sites = computed(() => [...new Set(props.machines.map((m) => m.site || 'none'))].map((s) => ({ id: s, name: names.value[s] ?? 'Not matched to a site' })).sort((a, b) => a.name.localeCompare(b.name)))

const cols: Col<Machine>[] = [
  { key: 'stand', label: 'State', width: '164px', sort: (m) => fleetOrder.indexOf(stand(m)) },
  { key: 'name', label: 'Computer', width: '190px', sort: (m) => m.name },
  { key: 'user', label: 'Last user', width: '140px', drop: 4, sort: (m) => userName(m.user) },
  { key: 'site', label: 'Site', width: '150px', drop: 3, sort: (m) => names.value[m.site ?? ''] ?? '' },
  { key: 'os', label: 'System', drop: 7, sort: (m) => m.os ?? '' },
  { key: 'version', label: 'Agent', width: '110px', drop: 6, sort: (m) => m.version ?? '' },
  { key: 'critical', label: 'Critical CVEs', width: '108px', right: true, drop: 1, sort: (m) => m.critical ?? 0, desc: true },
  { key: 'recent', label: 'Threats, 30 days', width: '132px', right: true, drop: 5, sort: (m) => m.recent ?? 0, desc: true },
  { key: 'seen', label: 'Seen', width: '92px', right: true, sort: (m) => (m.online ? now.value : m.lastSeen ?? 0), desc: true },
]
const tone = { act: 'err', away: '', old: 'warn', fine: 'ok' }

const save = () => saveCsv(`computers-${show.value}`, ['Computer', 'State', 'Last user', 'Site', 'System', 'Model', 'Serial', 'Agent', 'Critical vulnerabilities', 'High vulnerabilities', 'Threats in 30 days', 'Online', 'Last seen', 'Address'],
  rows.value.map((m) => [m.name, fleetWord[stand(m)], userName(m.user), names.value[m.site ?? ''], m.os, m.model, m.serial, m.version, m.critical ?? 0, m.high ?? 0, m.recent ?? 0, m.online ? 'Yes' : 'No', m.lastSeen ? new Date(m.lastSeen).toLocaleString('en-US') : '', m.localIp]))
</script>

<template>
  <section class="sec">
    <div class="sec-head">
      <button v-for="c in chips" :key="c.id" class="chip" :aria-pressed="show === c.id" @click="show = c.id">{{ c.text }}<span class="n">{{ num(c.n) }}</span></button>
      <div class="end filters">
        <label class="field"><span class="sr">Site</span><select v-model="site"><option value="">Every site</option><option v-for="s in sites" :key="s.id" :value="s.id">{{ s.name }}</option></select></label>
        <label class="field"><PhMagnifyingGlass :size="15" /><input v-model="find" placeholder="Name, user, address" aria-label="Find a computer" size="18"></label>
        <button v-note="'Save this list for Excel'" class="btn" :disabled="!rows.length" @click="save"><PhDownloadSimple :size="16" />Save list</button>
      </div>
    </div>
    <VTable v-if="rows.length" :rows="rows" :cols="cols" :id="(m) => m.name" :picked="String(route.query.machine ?? '')" sort-by="stand" @pick="panel.open('machine', $event.name)">
      <template #stand="{ row }"><span class="pill" :class="tone[stand(row)]">{{ stand(row) === 'away' ? 'Not seen' : fleetWord[stand(row)] }}</span></template>
      <template #name="{ row }"><span class="mono" style="font-weight: 500">{{ row.name }}</span></template>
      <template #user="{ row }">{{ userName(row.user) }}</template>
      <template #site="{ row }">{{ names[row.site ?? ''] ?? '' }}</template>
      <template #os="{ row }"><span class="ink2">{{ row.os }}</span></template>
      <template #version="{ row }"><span :class="row.upToDate ? 'ink2' : 't-warn'">{{ row.version }}</span></template>
      <template #critical="{ row }"><b v-if="row.critical" style="font-weight: 500">{{ row.critical }}</b><span v-else class="ink3">0</span></template>
      <template #recent="{ row }"><span v-if="row.recent" class="hits"><PhBugBeetle :size="14" />{{ row.recent }}</span><span v-else class="ink3">0</span></template>
      <template #seen="{ row }"><span v-if="row.online" class="t-ok">Online</span><span v-else class="ink2">{{ row.lastSeen ? `${brief(now - row.lastSeen)} ago` : 'Never' }}</span></template>
    </VTable>
    <div v-else class="empty plain"><b>{{ machines.length ? 'Nothing matches' : missing ? 'There is no list of computers yet' : 'Reading every computer from SentinelOne' }}</b><span>{{ machines.length ? 'Try another filter or a shorter search.' : missing ? 'The read failed. It is tried again every ten minutes.' : 'The first read takes a minute or two.' }}</span></div>
  </section>
</template>

<style scoped>
.filters { flex-wrap: wrap; }
.hits { display: inline-flex; align-items: center; gap: 4px; }
.btn:disabled { opacity: 0.5; cursor: default; }
</style>
