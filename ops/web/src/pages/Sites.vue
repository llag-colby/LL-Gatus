<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { now, state } from '../lib/live'
import { useQuery } from '../lib/query'
import { apCounts, counted, firewallBox, isBad, linkBox, modemBoxes, noModem, otherBoxes, phoneBox, switchBox, totals, wifiBox, worst, type Box } from '../lib/boxes'
import { carrier, num, plural, uptime } from '../lib/format'
import type { Check, Site } from '../lib/types'
import Block from '../parts/Block.vue'
import Board from '../parts/Board.vue'
import DayStrip from '../parts/DayStrip.vue'
import Spark from '../charts/Spark.vue'
import StateTag from '../parts/StateTag.vue'
import Waiting from '../parts/Waiting.vue'

// Every part of every site. "Everything" is the picture: a row is a site, a
// column a part. Each kind has its own list, with addresses and history.
const router = useRouter()
const show = useQuery('show', 'all')
const sites = computed(() => state.value?.sites ?? [])
const kinds = computed(() => (state.value ? totals(state.value).filter((k) => k.to.startsWith('/sites')) : []))
const offline = computed(() => sites.value.filter((s) => s.state === 'down').length)
const look = computed(() => sites.value.filter((s) => s.state === 'warn' || s.state === 'stale').length)
const title = computed(() => (!sites.value.length ? 'Sites' : offline.value ? `${plural(offline.value, 'site is', 'sites are')} offline` : look.value ? `${plural(look.value, 'site needs', 'sites need')} a look` : 'Every site is working'))
const line = computed(() => `${plural(sites.value.length, 'site')}, and every part of its network.`)

const rank = { down: 0, warn: 1, stale: 1, none: 2, off: 2, ok: 2 }
const sorted = computed(() => [...sites.value].sort((a, b) => rank[a.state] - rank[b.state] || a.name.localeCompare(b.name)))
const columns = computed(() => {
  const t = now.value, any = (f: (s: Site) => unknown) => sites.value.some(f)
  const all: { name: string; on: boolean; box: (s: Site) => Box | undefined }[] = [
    { name: 'Internet 1', on: true, box: (s) => s.links[0] && linkBox(s.links[0], t) },
    { name: 'Internet 2', on: any((s) => s.links[1]), box: (s) => s.links[1] && linkBox(s.links[1], t) },
    { name: 'Modems', on: true, box: (s) => together(modemBoxes(s, t)) ?? noModem(s) },
    { name: 'Firewall', on: true, box: (s) => firewallBox(s, t) },
    { name: 'Switches', on: true, box: (s) => (s.switches ? switchBox(s.switches, t) : { key: `${s.slug}-sw`, label: 'Switches', value: 'Add IP', state: 'unset', note: `Add the address of a switch at ${s.name}`, add: 'Core Switch' }) },
    { name: 'Wi-Fi', on: any((s) => s.wifi), box: (s) => s.wifi && wifiBox(s.wifi, t) },
    { name: 'Phones', on: any((s) => s.phones), box: (s) => s.phones && phoneBox(s.phones, t) },
    { name: 'Other', on: any((s) => s.other?.length), box: (s) => together(otherBoxes(s, t)) },
  ]
  return all.filter((c) => c.on)
})

/** Several of one kind in one cell: the worst of them speaks. */
function together(list: Box[]): Box | undefined {
  if (list.length < 2) return list[0]
  const state = worst(list), bad = list.filter(isBad)
  return { ...(list.find((b) => b.state === state) ?? list[0]), value: bad.length ? `${bad.length} of ${list.length} off` : `${list.length} up`, state, note: (bad.length ? bad : list).map((b) => b.note).join('. ') }
}

interface Row { site: Site; c: Check; name: string; what: string }
const parts = (s: Site): (Row & { kind: string })[] => {
  const row = (kind: string, c: Check | undefined, name: string, what = '') => (c ? [{ kind, site: s, c, name, what }] : [])
  const count = (n: { total: number; off: number }) => (n.total ? `${num(n.total - n.off)} of ${num(n.total)} online` : '')
  const ports = s.firewall?.counts?.wansExpected
  return [
    ...s.links.flatMap((l) => row('internet', l, carrier(l), l.isp ? l.label : '')),
    ...(s.modems ?? []).flatMap((m) => row('internet', m, m.label)),
    ...row('firewalls', s.firewall, 'Firewall', ports ? `${s.firewall!.counts!.wansUp} of ${ports} uplinks up` : ''),
    ...row('network', s.switches, s.switches?.counts ? 'Switches' : s.switches?.label ?? '', count(counted(s.switches))),
    ...row('network', s.wifi, 'Wi-Fi', count(apCounts(s.wifi))),
    ...row('phones', s.phones, 'Phones', count(counted(s.phones))),
    ...(s.other ?? []).flatMap((o) => row('other', o, o.label)),
  ]
}
const list = computed(() => sites.value.flatMap(parts))
const trouble = computed(() => list.value.filter((r) => isBad(r.c)))
const shown = computed(() => {
  const rows = show.value === 'trouble' ? trouble.value : list.value.filter((r) => r.kind === show.value)
  return sites.value.map((s) => ({ s, rows: rows.filter((r) => r.site === s) })).filter((x) => x.rows.length)
})
/** A count has no ping time, so those lists drop the columns that need one. */
const timed = computed(() => shown.value.some((x) => x.rows.some((r) => r.c.host)))
</script>

<template>
  <div class="page">
    <header class="page-head">
      <div><h1>{{ title }}</h1><p>{{ line }}</p></div>
      <div class="page-actions">
        <button class="chip" :aria-pressed="show === 'all'" @click="show = 'all'">Everything</button>
        <button v-for="k in kinds" :key="k.id" class="chip" :aria-pressed="show === k.id" @click="show = k.id">{{ k.label }}<span class="n">{{ k.of }}</span></button>
        <button class="chip" :aria-pressed="show === 'trouble'" @click="show = 'trouble'">In trouble<span class="n">{{ trouble.length }}</span></button>
      </div>
    </header>
    <Waiting v-if="!state" :heights="[560]" />

    <template v-else-if="show === 'all'">
      <div class="matrix scroll-x">
        <table>
          <thead><tr><th>Site</th><th v-for="c in columns" :key="c.name" :class="{ ip: c.name.startsWith('Internet') }">{{ c.name }}</th><th class="hist">Connected, last 30 days</th></tr></thead>
          <tbody>
            <tr v-for="s in sorted" :key="s.slug" @click="router.push(`/sites/${s.slug}`)">
              <th scope="row"><RouterLink :to="`/sites/${s.slug}`" class="site fill deep" :class="s.state" @click.stop>{{ s.name }}</RouterLink></th>
              <td v-for="c in columns" :key="c.name"><Block v-if="c.box(s)" :box="{ ...c.box(s)!, label: c.name.startsWith('Internet') ? c.box(s)!.label : '' }" :site="s.name" :host="c.name.startsWith('Internet')" class="cell" /><span v-else class="no" aria-label="Not watched" /></td>
              <td class="hist"><div><DayStrip :strip="s.strip" :step="6" /><span class="num ink2">{{ uptime(s.month) }}</span></div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <Board class="small" :sites="sites" />
    </template>

    <section v-else class="sec links">
      <div class="scroll-x">
        <table class="table">
          <thead><tr><th>Site</th><th>Part</th><th v-if="timed">Address</th><th v-if="timed" class="r">Now</th><th v-if="timed" class="sp">Last 40 checks</th><th class="run">Last 30 days</th><th class="r up">Uptime</th><th class="st">State</th><th class="why">Reason</th></tr></thead>
          <tbody v-for="x in shown" :key="x.s.slug" @click="router.push(`/sites/${x.s.slug}`)">
            <tr v-for="(r, i) in x.rows" :key="r.c.key" class="click">
              <td class="name" :class="{ blank: i }"><RouterLink v-if="i === 0" :to="`/sites/${x.s.slug}`" @click.stop>{{ x.s.name }}</RouterLink></td>
              <td class="isp">{{ r.name }}<span class="ink3">{{ r.what }}</span></td>
              <td v-if="timed" class="host mono ink2">{{ r.c.host }}</td>
              <td v-if="timed" class="r ms">{{ r.c.ms >= 0 && r.c.state !== 'stale' ? `${r.c.ms} ms` : '' }}</td>
              <td v-if="timed" class="sp"><Spark v-if="r.c.spark" :values="r.c.spark" /></td>
              <td class="run"><DayStrip v-if="r.c.strip" :strip="r.c.strip" :step="6" /></td>
              <td class="r up" :class="{ 't-warn': r.c.month >= 0 && r.c.month < 0.995 }">{{ r.c.month >= 0 ? uptime(r.c.month) : '' }}</td>
              <td class="st"><StateTag :check="r.c" /></td>
              <td class="why ink2">{{ r.c.reason }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!shown.length" class="empty"><b>{{ show === 'trouble' ? 'Nothing is in trouble' : 'Nothing of this kind is watched yet' }}</b></div>
    </section>
  </div>
</template>

<style scoped>
.matrix table { border-collapse: separate; border-spacing: 4px; margin: -4px; width: calc(100% + 8px); table-layout: fixed; }
.matrix thead th { text-align: left; font-size: 12px; font-weight: 500; color: var(--ink-2); padding: 0 8px; height: 24px; white-space: nowrap; }
.matrix th:first-child { width: 168px; }
.matrix th.hist { width: 246px; }
/* Always wide enough for the longest address. */
@media (max-width: 1700px) { .matrix th.ip { width: 122px; } }
.matrix tbody tr { cursor: pointer; }
.matrix td, .matrix tbody th { padding: 0; height: 50px; }
.site { display: flex; align-items: center; height: 100%; padding: 0 12px; border-radius: 7px; font-weight: 600; font-size: 13.5px; text-align: left; white-space: nowrap; }
.site:hover { filter: brightness(1.07); }
.cell { height: 50px; font-size: 12.5px; border-radius: 7px; padding-block: 0; line-height: 1.22; }
.no { display: block; width: 12px; height: 1.5px; border-radius: 1px; background: var(--line-strong); margin-left: 8px; }
.hist > div { display: flex; align-items: center; justify-content: flex-end; gap: 10px; }
.matrix .hist { text-align: right; }
.small { display: none; }

.links { overflow: hidden; }
.name { font-weight: 500; white-space: nowrap; }
.name a:hover { text-decoration: underline; text-underline-offset: 2px; }
td { white-space: nowrap; }
.isp .ink3 { margin-left: 8px; }
.why { width: 99%; }
.sp, .run, .st { width: 1px; }
/* A line between sites, none between the parts of one site. */
.table tbody td { border-bottom: 0; }
.table tbody tr:last-child td { border-bottom: 1px solid var(--line); }
.table tbody:last-of-type tr:last-child td { border-bottom: 0; }
@media (max-width: 1400px) { .matrix .hist { display: none; } }
@media (max-width: 1250px) { .sp { display: none; } }
@media (max-width: 1140px) { .matrix { display: none; } .small { display: block; } }
/* On a phone a part is two short lines, so an address is never cut off. */
@media (max-width: 720px) {
  thead { display: none; }
  .table tbody { display: block; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .table tbody:last-of-type { border-bottom: 0; }
  .table tbody tr { display: grid; grid-template: 'name name' 'isp st' 'host ms' 'why why' / 1fr auto; padding: 4px 16px; }
  .table tbody tr td { display: block; height: auto; padding: 1px 0; border: 0 !important; width: auto; white-space: normal; }
  .table tbody tr :is(.sp, .run, .up, .blank) { display: none; }
  .name { grid-area: name; } .isp { grid-area: isp; } .host { grid-area: host; } .st { grid-area: st; } .ms { grid-area: ms; } .why { grid-area: why; }
}
</style>
