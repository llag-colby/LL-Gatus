<script setup lang="ts">
import './panel.css'
import { computed } from 'vue'
import { PhArrowSquareOut } from '@phosphor-icons/vue'
import { state } from '../lib/live'
import { useLoad } from '../lib/load'
import { usePanel } from '../lib/panel'
import { date, plural, userName } from '../lib/format'
import type { Machine, Security, VulnCVE } from '../lib/types'

const props = defineProps<{ kind: 'app' | 'cve'; name: string }>()
const panel = usePanel()
const security = useLoad<Security>('/api/security')
const machines = useLoad<Machine[]>('/api/security/machines', 60_000)
const exposed = useLoad<string[]>(() => `/api/security/exposed?${props.kind}=${encodeURIComponent(props.name)}`, 300_000)

const cves = computed(() => new Map((security.data.value?.vulns?.list ?? []).map((c) => [c.id, c])))
const app = computed(() => (props.kind === 'app' ? security.data.value?.vulns?.apps.find((a) => a.name === props.name) : undefined))
const cve = computed(() => (props.kind === 'cve' ? cves.value.get(props.name) : undefined))
const list = computed(() => (app.value?.cves ?? []).map((c) => cves.value.get(c)).filter((c): c is VulnCVE => !!c))
const tone = (s: string) => (s === 'critical' ? 'err' : s === 'high' ? 'warn' : '')
const cap = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : 'Unrated')

// Grouped by site, because that is how someone goes and fixes them.
const bySite = computed(() => {
  const known = new Map((machines.data.value ?? []).map((m) => [m.name, m]))
  const names = new Map((state.value?.sites ?? []).map((s) => [s.slug, s.name]))
  const out = new Map<string, { name: string; user: string }[]>()
  for (const n of exposed.data.value ?? []) {
    const site = names.get(known.get(n)?.site ?? '') ?? 'Not matched to a site'
    out.set(site, [...(out.get(site) ?? []), { name: n, user: userName(known.get(n)?.user) }])
  }
  return [...out].sort((a, b) => b[1].length - a[1].length)
})
</script>

<template>
  <div>
    <div class="ph">
      <h2>{{ name }}</h2>
      <p>{{ app?.vendor || cve?.app }}</p>
      <div class="pills">
        <template v-if="app">
          <span v-if="app.critical" class="pill err">{{ app.critical }} critical</span><span v-if="app.high" class="pill warn">{{ app.high }} high</span><span v-if="app.medium + app.low" class="pill">{{ app.medium + app.low }} lower</span>
        </template>
        <template v-if="cve"><span class="pill" :class="tone(cve.severity)">{{ cap(cve.severity) }}{{ cve.score ? ` ${cve.score}` : '' }}</span></template>
        <span v-if="app?.exploit || cve?.exploit" class="pill err">Attacks exist</span>
      </div>
    </div>
    <div v-if="cve" class="pb">
      <dl class="facts-list">
        <dt>In</dt><dd><RouterLink class="link" :to="panel.to('app', cve.app)">{{ cve.app }}</RouterLink></dd>
        <template v-if="cve.published"><dt>Published</dt><dd>{{ date(cve.published) }}</dd></template>
        <dt>What it is</dt><dd><a class="link" :href="`https://nvd.nist.gov/vuln/detail/${cve.id}`" target="_blank" rel="noopener">Read about it at NIST</a></dd>
      </dl>
    </div>
    <div v-if="list.length" class="pb">
      <h3>Vulnerabilities <span>{{ list.length }}</span></h3>
      <div class="rows">
        <RouterLink v-for="c in list" :key="c.id" :to="panel.to('cve', c.id)"><span class="pill" :class="tone(c.severity)">{{ cap(c.severity) }}</span><span class="num">{{ c.id }}</span><span v-if="c.exploit" class="t-err" style="font-size: 12px">Attacks exist</span><span class="end">{{ plural(c.machines, 'computer') }}</span></RouterLink>
      </div>
    </div>
    <div class="pb">
      <h3>Computers to update <span>{{ exposed.data.value?.length ?? '' }}</span></h3>
      <details v-for="[site, ms] in bySite" :key="site" :open="bySite.length < 3 || ms.length < 6">
        <summary>{{ site }} <span>{{ ms.length }}</span></summary>
        <div class="rows"><RouterLink v-for="m in ms" :key="m.name" :to="panel.to('machine', m.name)"><span class="mono">{{ m.name }}</span><span class="end">{{ m.user }}</span></RouterLink></div>
      </details>
    </div>
    <div v-if="security.data.value?.summary.console" class="pb"><a class="btn" :href="security.data.value.summary.console" target="_blank" rel="noopener">Open SentinelOne<PhArrowSquareOut :size="15" /></a></div>
  </div>
</template>

<style scoped>
summary { cursor: pointer; padding: 6px 0; font-weight: 500; }
summary span { color: var(--ink-3); font-weight: 400; font-size: 12px; margin-left: 4px; }
</style>
