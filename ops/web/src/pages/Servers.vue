<script setup lang="ts">
import { computed } from 'vue'
import { PhFolders, PhGlobe, PhHardDrives } from '@phosphor-icons/vue'
import { now, state } from '../lib/live'
import { bytes, pct, plural, sinceText, uptime } from '../lib/format'
import type { Check, Group } from '../lib/types'
import DayStrip from '../parts/DayStrip.vue'
import Meter from '../parts/Meter.vue'
import Spark from '../charts/Spark.vue'
import StateTag from '../parts/StateTag.vue'
import Waiting from '../parts/Waiting.vue'

const groups = computed(() => state.value?.groups ?? [])
const all = computed(() => groups.value.flatMap((g) => g.checks))
const down = computed(() => all.value.filter((c) => c.state === 'down').length)
const look = computed(() => all.value.filter((c) => c.state === 'warn' || c.state === 'stale').length)
const title = computed(() => (!all.value.length ? 'Servers and apps' : down.value ? `${plural(down.value, 'thing is', 'things are')} down` : look.value ? `${plural(look.value, 'thing needs', 'things need')} a look` : 'Servers and apps are all answering'))
const icon = { domain: PhHardDrives, apps: PhGlobe, shares: PhFolders, other: PhHardDrives }

/** A controller and its DNS answer are one server: one row, two times. */
function rows(g: Group) {
  const dns = new Map(g.checks.filter((c) => c.label.startsWith('DNS ')).map((c) => [c.label.slice(4), c]))
  return g.checks.filter((c) => !c.label.startsWith('DNS ') || g.kind !== 'domain').map((c) => ({ c, dns: g.kind === 'domain' ? dns.get(c.label) : undefined }))
}
const worse = (a: Check, b?: Check) => (b && a.state === 'ok' && b.state !== 'ok' ? b : a)
const ms = (c?: Check) => (!c ? '' : c.state === 'down' ? 'Down' : c.ms >= 0 ? `${c.ms} ms` : '')
const used = (c: Check) => pct((c.counts?.totalBytes ?? 0) - (c.counts?.freeBytes ?? 0), c.counts?.totalBytes ?? 0)
const fullness = (c: Check) => (used(c) >= 95 ? 'err' : used(c) >= 85 ? 'warn' : '')
</script>

<template>
  <div class="page">
    <header class="page-head"><div><h1>{{ title }}</h1><p v-if="all.length">{{ plural(all.length, 'check') }} on domain controllers, file shares and hosted apps.</p></div></header>
    <Waiting v-if="!state" :heights="[260, 200]" />
    <section v-else-if="!all.length" class="sec"><div class="empty plain"><PhHardDrives :size="28" /><b>No servers or apps yet</b><span>Any check in the current dashboard that is not a site shows up here.</span></div></section>
    <template v-for="g in groups" v-else :key="g.name">
      <section v-if="g.kind === 'shares'" class="sec">
        <div class="sec-head"><component :is="icon[g.kind]" :size="18" class="ink3" /><h2>File shares</h2><span class="facts">Opened and read every five minutes, like a person would</span></div>
        <ul class="shares">
          <li v-for="c in g.checks" :key="c.key">
            <p class="top"><b>{{ c.label }}</b><span class="mono ink3 cut">{{ c.host }}</span><StateTag :check="c" /></p>
            <template v-if="c.counts?.totalBytes">
              <Meter :value="used(c)" :tone="fullness(c)" :label="`${used(c)}% full`" />
              <p class="num ink2"><span><b>{{ bytes(c.counts.freeBytes) }}</b> free of {{ bytes(c.counts.totalBytes) }}</span><span>{{ used(c) }}% full</span></p>
            </template>
            <p v-if="c.reason" :class="c.state === 'down' ? 't-err' : 't-warn'">{{ c.reason }}{{ c.since ? `, for ${sinceText(c, now)}` : '' }}</p>
            <p class="days"><DayStrip :strip="c.strip" :step="5" :height="14" /><span class="num ink2">{{ uptime(c.month) }}</span></p>
          </li>
        </ul>
      </section>

      <section v-else class="sec">
        <div class="sec-head"><component :is="icon[g.kind]" :size="18" class="ink3" /><h2>{{ g.name }}</h2></div>
        <div class="scroll-x">
          <table class="table">
            <thead><tr><th>Name</th><th :class="{ long: g.kind === 'apps' }">Address</th><th class="r">{{ g.kind === 'apps' ? 'Answers in' : 'Ping' }}</th><th v-if="g.kind === 'domain'" class="r">DNS</th><th class="sp">Last 40 checks</th><th class="long">Last 30 days</th><th class="r long">Uptime</th><th>State</th></tr></thead>
            <tbody>
              <tr v-for="{ c, dns } in rows(g)" :key="c.key">
                <td class="name">{{ c.label }}</td>
                <td class="ink2" :class="g.kind === 'apps' ? 'long' : 'mono'">{{ c.host }}</td>
                <td class="r" :class="{ 't-err': c.state === 'down' }">{{ ms(c) }}</td>
                <td v-if="g.kind === 'domain'" class="r" :class="{ 't-err': dns?.state === 'down' }">{{ ms(dns) }}</td>
                <td class="sp"><Spark :values="c.spark" /></td>
                <td class="long"><DayStrip :strip="c.strip" :step="6" /></td>
                <td class="r long">{{ uptime(c.month) }}</td>
                <td><StateTag :check="worse(c, dns)" :what="worse(c, dns) === dns ? 'DNS' : ''" /><span v-if="worse(c, dns).reason" class="why">{{ worse(c, dns).reason }}{{ worse(c, dns).since ? `, for ${sinceText(worse(c, dns), now)}` : '' }}</span></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
td { white-space: nowrap; }
.name { font-weight: 500; }
.why { margin-left: 8px; color: var(--ink-2); font-size: 12px; }
.shares { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); border-top: 1px solid var(--line); }
.shares li { padding: 14px 16px; display: grid; gap: 9px; align-content: start; border-right: 1px solid var(--line); margin-right: -1px; min-width: 0; }
.shares p { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.shares .top b { font-size: 16px; line-height: 22px; font-weight: 600; }
.shares .top > :last-child { margin-left: auto; }
.shares .num b { font-weight: 600; color: var(--ink); }
@media (max-width: 1100px) { .sp { display: none; } }
@media (max-width: 720px) { .long { display: none; } }
</style>
