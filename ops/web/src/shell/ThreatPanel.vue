<script setup lang="ts">
import './panel.css'
import { computed } from 'vue'
import { PhArrowSquareOut } from '@phosphor-icons/vue'
import { now, state } from '../lib/live'
import { useLoad } from '../lib/load'
import { usePanel } from '../lib/panel'
import { ago, dateTime, kindWord, threatName, threatTone, threatWord } from '../lib/format'
import type { Security } from '../lib/types'

const props = defineProps<{ id: string }>()
const panel = usePanel()
const security = useLoad<Security>('/api/security')
const t = computed(() => security.data.value?.threats.find((x) => x.id === props.id))
const site = computed(() => state.value?.sites.find((s) => s.slug === t.value?.site))
const others = computed(() => (security.data.value?.threats ?? []).filter((x) => x.machine === t.value?.machine && x.id !== props.id))
const same = computed(() => new Set((security.data.value?.threats ?? []).filter((x) => x.name === t.value?.name && x.machine !== t.value?.machine).map((x) => x.machine)).size)

const todo = computed(() => {
  if (!t.value) return null
  if (t.value.state === 'failed') return { tone: 'err', head: 'The clean-up did not work', text: 'SentinelOne tried to remove this and could not. Open it there and run the clean-up again.' }
  if (t.value.state === 'active') return { tone: 'err', head: 'Nobody has stopped this yet', text: 'SentinelOne saw it but did not remove it. Open it there, then clean it up or mark it as harmless.' }
  if (t.value.state === 'working') return { tone: 'warn', head: 'Someone is on it', text: 'It is marked as in progress in SentinelOne.' }
  if (t.value.open) return { tone: 'ok', head: 'Already stopped', text: 'Nothing is running. It only waits to be closed in SentinelOne.' }
  return { tone: 'plain', head: 'Closed', text: t.value.state === 'benign' ? 'Someone marked it as harmless.' : 'It was stopped, and someone closed it.' }
})
</script>

<template>
  <div v-if="t">
    <div class="ph">
      <h2>{{ threatName(t) }}</h2>
      <p>{{ kindWord(t.kind) }}</p>
      <div class="pills"><span class="pill" :class="threatTone[t.state]">{{ threatWord[t.state] }}</span><span v-if="!t.open" class="pill">Closed</span><span v-if="t.reboot" class="pill warn">Needs a restart</span></div>
    </div>
    <div class="pb">
      <div v-if="todo" class="todo" :class="todo.tone"><b>{{ todo.head }}</b>{{ todo.text }}</div>
      <a v-if="security.data.value?.summary.console" class="btn" :class="{ main: t.state === 'failed' || t.state === 'active' }" style="margin-top: 12px" :href="`${security.data.value.summary.console}/incidents/threats/${t.id}/overview`" target="_blank" rel="noopener">Open in SentinelOne<PhArrowSquareOut :size="15" /></a>
    </div>
    <div class="pb">
      <dl class="facts-list">
        <dt>Computer</dt><dd><RouterLink class="link mono" :to="panel.to('machine', t.machine)">{{ t.machine }}</RouterLink></dd>
        <template v-if="site"><dt>Site</dt><dd><RouterLink class="link" :to="`/sites/${site.slug}`">{{ site.name }}</RouterLink></dd></template>
        <dt>Found</dt><dd>{{ dateTime(t.at) }} <span class="ink3">{{ ago(t.at, now) }}</span></dd>
        <dt>Caught by</dt><dd>{{ t.engines?.join(', ') || 'Unknown' }}</dd>
        <template v-if="same"><dt>Also on</dt><dd>{{ same }} other {{ same === 1 ? 'computer' : 'computers' }} this month</dd></template>
      </dl>
    </div>
    <div v-if="others.length" class="pb">
      <h3>Also on this computer <span>last 30 days</span></h3>
      <div class="rows">
        <RouterLink v-for="o in others.slice(0, 10)" :key="o.id" :to="panel.to('threat', o.id)"><span class="pill" :class="threatTone[o.state]">{{ threatWord[o.state] }}</span><span class="cut">{{ threatName(o) }}</span><span class="end">{{ ago(o.at, now) }}</span></RouterLink>
      </div>
    </div>
  </div>
  <div v-else class="ph"><h2>Threat</h2><p>{{ security.data.value ? 'This threat is older than 30 days and already closed.' : 'Loading' }}</p></div>
</template>
