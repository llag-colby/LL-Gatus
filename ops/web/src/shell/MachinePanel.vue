<script setup lang="ts">
import './panel.css'
import { computed } from 'vue'
import { PhArrowSquareOut, PhCheckCircle } from '@phosphor-icons/vue'
import { now, state } from '../lib/live'
import { useLoad } from '../lib/load'
import { usePanel } from '../lib/panel'
import { ago, date, plural, threatName, threatTone, threatWord, userName } from '../lib/format'
import { actNames, fleetState, fleetWord } from '../lib/fleet'
import type { Machine, Security } from '../lib/types'

const props = defineProps<{ name: string }>()
const panel = usePanel()
const machines = useLoad<Machine[]>('/api/security/machines', 60_000)
const security = useLoad<Security>('/api/security')
const patches = useLoad<{ app: string; count: number }[]>(() => `/api/security/machine?name=${encodeURIComponent(props.name)}`, 300_000)

const m = computed(() => machines.data.value?.find((x) => x.name.toLowerCase() === props.name.toLowerCase()))
const site = computed(() => state.value?.sites.find((s) => s.slug === m.value?.site))
const threats = computed(() => (security.data.value?.threats ?? []).filter((t) => t.machine.toLowerCase() === props.name.toLowerCase()))
const mine = computed(() => m.value && fleetState(m.value, actNames(security.data.value?.summary.act ?? []), now.value))
const tone = computed(() => ({ act: 'err', away: '', old: 'warn', fine: 'ok' })[mine.value ?? 'fine'])
const lacks = computed(() => !m.value && machines.data.value)
const consoleLink = computed(() => security.data.value?.summary.console)
</script>

<template>
  <div>
    <div class="ph">
      <h2 class="mono">{{ name }}</h2>
      <p v-if="m">{{ [m.model, m.type].filter(Boolean).join(', ') }}</p>
      <div v-if="m" class="pills">
        <span class="pill" :class="tone">{{ fleetWord[mine!] }}</span>
        <span v-if="m.infected" class="pill err">Infected</span>
        <span v-if="m.isolated" class="pill warn">Cut off from the network</span>
        <span v-if="m.reboot" class="pill warn">Needs a restart</span>
      </div>
    </div>

    <div v-if="threats.length" class="pb">
      <h3>Threats <span>last 30 days</span></h3>
      <div class="rows">
        <RouterLink v-for="t in threats.slice(0, 12)" :key="t.id" :to="panel.to('threat', t.id)">
          <span class="pill" :class="threatTone[t.state]">{{ threatWord[t.state] }}</span><span class="cut">{{ threatName(t) }}</span><span class="end">{{ ago(t.at, now) }}</span>
        </RouterLink>
      </div>
    </div>

    <div v-if="m" class="pb">
      <h3>Computer</h3>
      <dl class="facts-list">
        <dt>Last user</dt><dd>{{ userName(m.user) || 'Unknown' }}</dd>
        <dt>Site</dt><dd><RouterLink v-if="site" class="link" :to="`/sites/${site.slug}`">{{ site.name }}</RouterLink><template v-else>Not matched to a site</template></dd>
        <dt>Seen</dt><dd>{{ m.online ? 'Online now' : m.lastSeen ? ago(m.lastSeen, now) : 'Never' }}</dd>
        <dt>System</dt><dd>{{ m.os || 'Unknown' }}</dd>
        <dt>Agent</dt><dd>{{ m.version }} <span :class="m.upToDate ? 'ink3' : 't-warn'">{{ m.upToDate ? 'Up to date' : 'Out of date' }}</span></dd>
        <dt>Last full scan</dt><dd>{{ m.scannedAt ? date(m.scannedAt) : 'Not yet' }}</dd>
        <template v-if="m.firewall !== undefined"><dt>Firewall</dt><dd :class="{ 't-warn': !m.firewall }">{{ m.firewall ? 'On' : 'Off' }}</dd></template>
        <dt>Address</dt><dd class="mono">{{ m.localIp || 'Unknown' }}</dd>
        <dt>Public address</dt><dd class="mono">{{ m.externalIp || 'Unknown' }}</dd>
        <template v-if="m.serial"><dt>Serial</dt><dd class="mono">{{ m.serial }}</dd></template>
      </dl>
    </div>
    <div v-else-if="lacks" class="pb"><p class="ink2">SentinelOne has no computer with this name right now. It may have been renamed or retired.</p></div>

    <div v-if="m && patches.data.value" class="pb">
      <h3>To update <span>{{ plural(m.critical ?? 0, 'critical', 'critical') }}, {{ m.high ?? 0 }} high</span></h3>
      <div v-if="patches.data.value.length" class="rows">
        <RouterLink v-for="p in patches.data.value" :key="p.app" :to="panel.to('app', p.app)"><span class="cut">{{ p.app }}</span><span class="end">{{ plural(p.count, 'vulnerability', 'vulnerabilities') }}</span></RouterLink>
      </div>
      <p v-else class="ink2" style="display: flex; gap: 6px; align-items: center"><PhCheckCircle :size="16" class="t-ok" />No critical or high vulnerabilities.</p>
    </div>
    <div v-if="consoleLink" class="pb"><a class="btn" :href="consoleLink" target="_blank" rel="noopener">Open SentinelOne<PhArrowSquareOut :size="15" /></a></div>
  </div>
</template>
