<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { PhArrowSquareOut } from '@phosphor-icons/vue'
import { useLoad } from '../lib/load'
import { num, pct, plural } from '../lib/format'
import { securitySilence } from '../lib/sources'
import type { Machine, Security } from '../lib/types'
import Problem from '../parts/Problem.vue'
import Silent from '../parts/Silent.vue'
import Waiting from '../parts/Waiting.vue'
import Overview from './security/Overview.vue'
import Threats from './security/Threats.vue'
import Computers from './security/Computers.vue'
import Vulnerabilities from './security/Vulnerabilities.vue'

const route = useRoute()
const { data: sec, error, reload } = useLoad<Security>('/api/security')
const { data: machines, error: machineError } = useLoad<Machine[]>('/api/security/machines', 60_000)

const tab = computed(() => (route.params.tab as string) || '')
const sum = computed(() => sec.value?.summary)
const silence = computed(() => securitySilence(sum.value))
const waiting = computed(() => sum.value?.act.filter((a) => a.state !== 'working').length ?? 0)
const title = computed(() => {
  if (!sum.value || silence.value) return 'Security'
  if (waiting.value) return waiting.value === 1 ? '1 computer needs someone' : `${waiting.value} computers need someone`
  return sum.value.act.length ? 'Every open threat has someone on it' : 'No threats to act on'
})
const line = computed(() => {
  const s = sum.value
  if (!s || silence.value) return ''
  const caught = s.found ? ` ${num(s.found)} threats in the last 30 days, ${pct(s.stopped, s.found)}% stopped without help.` : ' No threats in the last 30 days.'
  return `SentinelOne watches ${plural(s.total, 'computer')}.${caught}`
})
const tabs = computed(() => [
  { to: '/security', id: '', text: 'Overview', n: '' },
  { to: '/security/threats', id: 'threats', text: 'Threats', n: sec.value ? num(sec.value.threats.length) : '' },
  { to: '/security/computers', id: 'computers', text: 'Computers', n: machines.value?.length ? num(machines.value.length) : '' },
  { to: '/security/vulnerabilities', id: 'vulnerabilities', text: 'Vulnerabilities', n: sec.value?.vulns ? num(sec.value.vulns.cves) : '' },
])
</script>

<template>
  <div class="page">
    <header class="page-head">
      <div><h1>{{ title }}</h1><p>{{ line || '\u00a0' }}</p></div>
      <div v-if="sum?.console" class="page-actions"><a class="btn" :href="sum.console" target="_blank" rel="noopener">SentinelOne<PhArrowSquareOut :size="15" /></a></div>
    </header>
    <nav v-if="!silence" class="tabs" aria-label="Security">
      <RouterLink v-for="t in tabs" :key="t.id" :to="t.to" :class="{ on: tab === t.id }">{{ t.text }}<span v-if="t.n" class="n">{{ t.n }}</span></RouterLink>
    </nav>

    <Problem v-if="error || machineError" :text="error || machineError" :stale="!!sec" @again="reload" />
    <template v-if="sec && sum">
      <div v-if="silence" class="sec"><Silent :why="silence" /></div>
      <template v-else>
        <div v-for="e in sec.errors" :key="e" class="band warn">{{ e }}</div>
        <Overview v-if="!tab" :sec="sec" :machines="machines ?? []" />
        <Threats v-else-if="tab === 'threats'" :sec="sec" />
        <Computers v-else-if="tab === 'computers'" :sec="sec" :machines="machines ?? []" />
        <Vulnerabilities v-else :sec="sec" />
      </template>
    </template>
    <Waiting v-else-if="!error" :heights="[76, 150, 320]" />
  </div>
</template>
