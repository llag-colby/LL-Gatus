<script setup lang="ts">
import { computed } from 'vue'
import { PhFolders, PhGlobe, PhHardDrives, PhWarning, PhWarningOctagon } from '@phosphor-icons/vue'
import { now, state } from '../lib/live'
import { isBad } from '../lib/boxes'
import { bytes, pct, plural, sinceText, uptime } from '../lib/format'
import type { Check, Group } from '../lib/types'
import Fit from '../parts/Fit.vue'
import DayStrip from '../parts/DayStrip.vue'
import Waiting from '../parts/Waiting.vue'

const groups = computed(() => state.value?.groups ?? [])
const all = computed(() => groups.value.flatMap((g) => g.checks))
const down = computed(() => all.value.filter((c) => c.state === 'down').length)
const look = computed(() => all.value.filter((c) => c.state === 'warn' || c.state === 'stale').length)
const title = computed(() => (!all.value.length ? 'Servers and apps' : down.value ? `${plural(down.value, 'thing is', 'things are')} down` : look.value ? `${plural(look.value, 'thing needs', 'things need')} a look` : 'Servers and apps are all answering'))
const icon = { domain: PhHardDrives, apps: PhGlobe, shares: PhFolders, other: PhHardDrives }
const names = { domain: '', apps: '', shares: 'File shares', other: '' }

/** DNS sits next to the server that answers it. */
const order = (g: Group) => (g.kind !== 'domain' ? g.checks : [...g.checks].sort((a, b) => a.label.replace(/^DNS /, '').localeCompare(b.label.replace(/^DNS /, '')) || a.label.length - b.label.length))
const space = (c: Check) => c.counts?.totalBytes
const used = (c: Check) => pct((c.counts?.totalBytes ?? 0) - (c.counts?.freeBytes ?? 0), c.counts?.totalBytes ?? 0)
const value = (c: Check) => {
  if (c.state === 'down') return 'Down'
  if (c.state === 'stale') return 'No news'
  if (c.state === 'off') return 'Paused'
  if (space(c)) return `${bytes(c.counts!.freeBytes)} free`
  return c.ms >= 0 ? `${c.ms} ms` : 'Waiting'
}
const more = (c: Check) => {
  if (c.reason) return `${c.reason}${c.since ? `, for ${sinceText(c, now.value)}` : ''}`
  if (space(c)) return `${used(c)}% of ${bytes(c.counts!.totalBytes)} used`
  return 'Working'
}
</script>

<template>
  <div class="page">
    <header class="page-head"><div><h1>{{ title }}</h1><p v-if="all.length">{{ plural(all.length, 'check') }} on servers, file shares and hosted apps.</p></div></header>
    <Waiting v-if="!state" :heights="[180, 180, 180]" />
    <section v-else-if="!all.length" class="sec"><div class="empty plain"><PhHardDrives :size="28" /><b>No servers or apps yet</b><span>Any check in the current dashboard that is not a site shows up here.</span></div></section>
    <div v-else class="groups"><section v-for="g in groups" :key="g.name" :style="{ flex: `1 1 ${Math.min(100, g.checks.length * 15)}%`, minWidth: `min(100%, ${Math.min(3, g.checks.length) * 215}px)` }">
      <h2><component :is="icon[g.kind]" :size="18" class="ink3" />{{ names[g.kind] || g.name }}</h2>
      <Fit class="boxes" :n="g.checks.length" :least="210">
        <li v-for="c in order(g)" :key="c.key" class="fill" :class="c.state">
          <p class="top"><b>{{ c.label }}</b><PhWarningOctagon v-if="c.state === 'down'" :size="20" weight="fill" /><PhWarning v-else-if="isBad(c)" :size="20" weight="fill" /></p>
          <p class="value">{{ value(c) }}</p>
          <p>{{ more(c) }}</p>
          <p v-if="space(c) && c.state !== 'down' && c.state !== 'stale'" class="bar"><i :style="{ width: `${used(c)}%` }" /></p>
          <p class="host">{{ c.host }}</p>
          <p class="foot"><DayStrip :strip="c.strip" :step="5" :height="16" plain /><span class="few">30 days</span><span class="num">{{ uptime(c.month) }}</span></p>
        </li>
      </Fit>
    </section></div>
  </div>
</template>

<style scoped>
h2 { display: flex; align-items: center; gap: 8px; font-size: 14px; font-weight: 600; margin-bottom: 8px; }
.groups { display: flex; flex-wrap: wrap; gap: 20px 24px; }
.groups > section { display: flex; flex-direction: column; }
.boxes { flex: 1; }
li { border-radius: 12px; padding: 12px 14px; display: flex; flex-direction: column; min-width: 0; box-shadow: var(--shadow-rest); }
.top { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 14px; }
.top b { font-weight: 600; }
.value { font-size: 24px; line-height: 32px; font-weight: 600; font-variant-numeric: tabular-nums; }
.host { overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
.bar { height: 6px; border-radius: 3px; margin: 6px 0; background: color-mix(in srgb, currentColor 26%, transparent); overflow: hidden; }
.bar i { display: block; height: 100%; background: currentColor; }
.few { display: none; }
@media (max-width: 720px) { .foot :deep(svg) { display: none; } .few { display: inline; } .value { font-size: 21px; } }
.foot { margin-top: auto; padding-top: 10px; display: flex; align-items: center; justify-content: space-between; gap: 8px; }
</style>
