<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { state } from '../lib/live'
import { useQuery } from '../lib/query'
import { plural, uptime } from '../lib/format'
import type { Check } from '../lib/types'
import DayStrip from '../parts/DayStrip.vue'
import Spark from '../charts/Spark.vue'
import StateTag from '../parts/StateTag.vue'
import Waiting from '../parts/Waiting.vue'

const router = useRouter()
const show = useQuery('show', 'all')
const sites = computed(() => state.value?.sites ?? [])
const links = computed(() => sites.value.flatMap((s) => s.links))
const bad = (c: Check) => c.state === 'down' || c.state === 'warn' || c.state === 'stale'
const down = computed(() => links.value.filter((l) => l.state === 'down').length)
const title = computed(() => (down.value ? `${plural(down.value, 'internet link is', 'internet links are')} down` : 'Every internet link is up'))
const line = computed(() => `${plural(sites.value.length, 'site')} on ${plural(links.value.length, 'link')}.`)
const shown = computed(() => sites.value.map((s) => ({ s, links: show.value === 'trouble' ? s.links.filter(bad) : s.links })).filter((x) => x.links.length))
const trouble = computed(() => links.value.filter(bad).length)
</script>

<template>
  <div class="page">
    <header class="page-head">
      <div><h1>{{ title }}</h1><p>{{ line }}</p></div>
      <div class="page-actions">
        <button class="chip" :aria-pressed="show === 'all'" @click="show = 'all'">All links<span class="n">{{ links.length }}</span></button>
        <button class="chip" :aria-pressed="show === 'trouble'" @click="show = 'trouble'">In trouble<span class="n">{{ trouble }}</span></button>
      </div>
    </header>
    <Waiting v-if="!state" :heights="[560]" />
    <section v-else class="sec links">
      <div class="scroll-x">
        <table class="table">
          <thead><tr><th>Site</th><th>Carrier</th><th>Address</th><th class="r">Now</th><th class="sp">Last 40 checks</th><th>Last 30 days</th><th class="r">Uptime</th><th>State</th></tr></thead>
          <tbody v-for="x in shown" :key="x.s.slug" @click="router.push(`/sites/${x.s.slug}`)">
            <tr v-for="(l, i) in x.links" :key="l.key" class="click">
              <td class="name" :class="{ blank: i }"><RouterLink v-if="i === 0" :to="`/sites/${x.s.slug}`" @click.stop>{{ x.s.name }}</RouterLink></td>
              <td class="isp">{{ l.isp || l.label }}</td>
              <td class="host mono ink2">{{ l.host }}</td>
              <td class="r ms">{{ l.ms >= 0 && l.state !== 'stale' ? `${l.ms} ms` : '' }}</td>
              <td class="sp"><Spark :values="l.spark" /></td>
              <td class="days"><DayStrip :strip="l.strip" :step="6" /></td>
              <td class="r up" :class="{ 't-warn': l.month >= 0 && l.month < 0.995 }">{{ uptime(l.month) }}</td>
              <td class="st"><StateTag :check="l" /></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!shown.length" class="empty"><b>No link is in trouble</b></div>
    </section>
  </div>
</template>

<style scoped>
.links { overflow: hidden; }
.name { font-weight: 500; white-space: nowrap; }
.name a:hover { text-decoration: underline; text-underline-offset: 2px; }
td { white-space: nowrap; }
/* A line between sites, none between the links of one site. */
.table tbody td { border-bottom: 0; }
.table tbody tr:last-child td { border-bottom: 1px solid var(--line); }
.table tbody:last-of-type tr:last-child td { border-bottom: 0; }
@media (max-width: 1100px) { .sp { display: none; } }
/* On a phone a link is two short lines, so an address is never cut off. */
@media (max-width: 720px) {
  thead { display: none; }
  .table tbody { display: block; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .table tbody:last-of-type { border-bottom: 0; }
  .table tbody tr { display: grid; grid-template: 'name name' 'isp st' 'host ms' / 1fr auto; padding: 4px 16px; }
  .table tbody tr td { display: block; height: auto; padding: 1px 0; border: 0 !important; }
  .table tbody tr :is(.sp, .days, .up, .blank) { display: none; }
  .name { grid-area: name; } .isp { grid-area: isp; } .host { grid-area: host; } .st { grid-area: st; } .ms { grid-area: ms; }
}
</style>
