<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { PhArrowRight, PhCheckCircle, PhPhone, PhPhoneSlash, PhPhoneX, PhTreeStructure, PhWarning, PhWarningOctagon, PhWifiHigh, PhWifiX } from '@phosphor-icons/vue'
import { connection, now, state } from '../lib/live'
import { firewallBox, linkBox, modemBoxes, networkBox, noModem, otherBoxes, phoneBox, switchBox, wifiBox, type Box } from '../lib/boxes'
import { useLoad } from '../lib/load'
import { usePanel } from '../lib/panel'
import { ago, brief, carrier, dateTime, num, pct, plural, sinceText, span, threatName, threatTone, threatWord, uptime } from '../lib/format'
import { actNames, fleetOrder, fleetState, fleetWord } from '../lib/fleet'
import type { SitePage } from '../lib/types'
import Stat from '../parts/Stat.vue'
import StatStrip from '../parts/StatStrip.vue'
import DayStrip from '../parts/DayStrip.vue'
import Block from '../parts/Block.vue'
import StateTag from '../parts/StateTag.vue'
import Problem from '../parts/Problem.vue'
import Waiting from '../parts/Waiting.vue'
import Lines from '../charts/Lines.vue'
import FleetMap from '../charts/FleetMap.vue'

const route = useRoute(), router = useRouter(), panel = usePanel()
const slug = computed(() => String(route.params.slug))
const { data, error, reload } = useLoad<SitePage>(() => (slug.value ? `/api/sites/${slug.value}` : ''), 30_000)
// The live state moves every few seconds, the rest of the page every 30.
const site = computed(() => state.value?.sites.find((s) => s.slug === slug.value) ?? data.value?.site)
const issues = computed(() => state.value?.issues.filter((i) => i.site === slug.value) ?? [])

const line = computed(() => {
  const s = site.value
  if (!s) return ''
  const up = s.links.filter((l) => l.state === 'ok' || l.state === 'warn')
  if (s.state === 'down') return 'Nothing connects this site right now.'
  if (s.links.length === 1) return s.links[0].state === 'stale' ? 'Its only link has stopped reporting.' : `Connected through ${carrier(s.links[0])}, with no second link to fall back on.`
  return up.length === s.links.length ? `Connected through ${up.map(carrier).join(' and ')}.` : `Running on ${up.map(carrier).join(' and ')} alone.`
})
const boxes = computed<Box[]>(() => {
  const s = site.value, t = now.value
  if (!s) return []
  const some = (b?: Box | false) => (b ? [b] : [])
  return [...s.links.map((l) => linkBox(l, t)), ...(s.modems?.length ? modemBoxes(s, t) : [noModem(s)]), firewallBox(s, t), ...(s.switches ? [] : s.wifi ? [] : [networkBox(s, t)]),
    ...some(s.switches && switchBox(s.switches, t)), ...some(s.wifi && wifiBox(s.wifi, t)), ...some(s.phones && phoneBox(s.phones, t)), ...otherBoxes(s, t)]
})
/** The last list UniFi gave is old, so nothing in it is known to work. */
const unseen = computed(() => site.value?.switches?.state === 'stale')
const act = computed(() => actNames(state.value?.security.act ?? []))
const counts = computed(() => fleetOrder.map((f) => ({ f, n: (data.value?.machines ?? []).filter((m) => fleetState(m, act.value, now.value) === f).length })))
const phones = computed(() => data.value?.phones ?? [])
const offPhones = computed(() => phones.value.filter((p) => !p.online && !p.excluded))
const onPhones = computed(() => phones.value.filter((p) => p.online && !p.excluded))
const ignored = computed(() => phones.value.filter((p) => p.excluded).length)
const downtime = computed(() => (data.value?.outages ?? []).reduce((n, o) => n + ((o.to || now.value) - o.from), 0))
const jump = (e: Event) => router.push(`/sites/${(e.target as HTMLSelectElement).value}`)
</script>

<template>
  <div class="page">
    <header class="page-head">
      <div><h1>{{ site?.name ?? 'Site' }}</h1><p>{{ line || '\u00a0' }}</p></div>
      <div class="page-actions">
        <label class="field"><span class="sr">Go to another site</span><select :value="slug" @change="jump"><option v-for="s in state?.sites" :key="s.slug" :value="s.slug">{{ s.name }}</option></select></label>
      </div>
    </header>
    <Problem v-if="error" :text="error" :stale="!!data" @again="reload" />
    <div v-for="i in issues" :key="i.id" class="band" :class="i.severity === 'crit' ? 'err' : 'warn'">
      <component :is="i.severity === 'crit' ? PhWarningOctagon : PhWarning" :size="18" weight="fill" /><span>{{ i.title }}. {{ i.detail }}{{ i.since ? `, for ${sinceText(i, now)}` : '' }}.</span>
      <RouterLink v-if="i.area === 'security'" :to="panel.to('machine', i.to.split('machine=')[1])" class="btn small">Show it</RouterLink>
    </div>

    <div v-if="site" class="boxes" :class="{ old: connection === 'down' }"><Block v-for="b in boxes" :key="b.key" :box="b" :site="site.name" host /></div>

    <template v-if="site && data">
      <StatStrip>
        <Stat label="Connected, 30 days" :value="uptime(site.month)" :sub="data.outages.length ? `${plural(data.outages.length, 'link outage')}` : 'No link outages'" />
        <Stat v-if="site.machines" label="Computers" :value="num(site.machines.total)" :sub="`${site.machines.online} online now`" :to="{ path: '/security/computers', query: { site: slug } }" />
        <Stat v-if="site.machines" label="Critical CVEs" :value="`${pct(site.machines.critical, site.machines.total)}%`" sub="of its computers" :to="{ path: '/security/computers', query: { site: slug, show: 'critical' } }" />
      </StatStrip>

      <div class="grid stretch top">
        <section class="sec">
          <div class="sec-head"><h2>Response time, last 24 hours</h2>
            <div v-if="data.latency.length > 1" class="legend end"><span v-for="(l, i) in data.latency" :key="l.name"><i class="key line" :style="{ background: `var(--c${i + 1})` }" />{{ l.name }}</span></div>
          </div>
          <div class="sec-body"><Lines :series="data.latency" :height="228" /></div>
        </section>
        <section class="sec">
          <div class="sec-head"><h2>Links</h2></div>
          <ul class="links">
            <li v-for="l in site.links" :key="l.key">
              <p><b>{{ carrier(l) }}</b><StateTag :check="l" /></p>
              <p class="ink2"><span class="mono">{{ l.host || 'No address yet' }}</span><span>{{ l.isp ? l.label : '' }}</span></p>
              <p><DayStrip :strip="l.strip" :step="6" /><span class="num ink2">{{ uptime(l.month) }}</span></p>
            </li>
            <li v-if="data.uplinks.length">
              <p><b>{{ data.gateway || 'Firewall' }}</b><StateTag v-if="site.firewall" :check="site.firewall" /></p>
              <p v-for="u in data.uplinks" :key="u.name" class="ink2"><span>{{ u.name }}</span><span class="mono">{{ u.ip }}</span><span :class="u.up ? 't-ok' : 't-err'">{{ u.up ? 'Up' : u.plugged ? 'Down' : 'Unplugged' }}</span></p>
            </li>
          </ul>
        </section>
      </div>

      <section v-if="data.machines.length" class="sec fleet-sec">
        <div class="sec-head"><h2>Computers</h2>
          <span class="mini-key"><span v-for="c in counts.filter((x) => x.n)" :key="c.f"><i :class="c.f" />{{ fleetWord[c.f] }} <b class="num">{{ c.n }}</b></span></span>
          <RouterLink :to="{ path: '/security/computers', query: { site: slug } }" class="link end">List them<PhArrowRight :size="13" /></RouterLink>
        </div>
        <div class="canvas"><FleetMap :machines="data.machines" :names="{}" :act="act" :now="now" :cell="16" :labels="false" @pick="panel.open('machine', $event)" /></div>
      </section>

      <div class="grid stretch three">
        <section class="sec">
          <div class="sec-head"><h2>Outages</h2><span class="facts">{{ data.outages.length ? `${span(downtime)} of link downtime` : '' }}</span></div>
          <ol v-if="data.outages.length" class="list">
            <li v-for="o in data.outages.slice(0, 9)" :key="o.key + o.from"><i class="dot" :class="o.to ? 'info' : 'err'" /><span class="cut">{{ o.label }}</span><span class="ink3">{{ dateTime(o.from) }}</span><b class="num">{{ o.to ? span(o.to - o.from) : `${brief(now - o.from)} so far` }}</b></li>
          </ol>
          <div v-else class="empty"><PhCheckCircle :size="26" /><b>No outages</b><span>None on record for this site.</span></div>
        </section>

        <section class="sec">
          <div class="sec-head"><h2>Threats</h2><span class="facts">Last 30 days</span></div>
          <ol v-if="data.threats.length" class="list">
            <li v-for="t in data.threats.slice(0, 9)" :key="t.id"><RouterLink :to="panel.to('threat', t.id)"><span class="state"><span class="pill" :class="threatTone[t.state]">{{ threatWord[t.state] }}</span></span><span class="cut">{{ threatName(t) }}</span><span class="ink3">{{ ago(t.at, now) }}</span></RouterLink></li>
          </ol>
          <div v-else class="empty"><PhCheckCircle :size="26" /><b>No threats</b><span>Nothing was found here in 30 days.</span></div>
        </section>

        <section class="sec">
          <div class="sec-head"><h2>Phones, switches and Wi-Fi</h2></div>
          <div class="sec-body gear">
            <template v-if="phones.length">
              <p class="ink2"><component :is="offPhones.length ? PhPhoneX : PhPhone" :size="16" :class="offPhones.length ? 't-warn' : 't-ok'" />{{ onPhones.length }} of {{ onPhones.length + offPhones.length }} phones online<template v-if="ignored">, {{ ignored }} ignored</template></p>
              <ul v-if="offPhones.length" class="off"><li v-for="p in offPhones.slice(0, 8)" :key="p.ext"><PhPhoneSlash :size="14" class="t-warn" /><b class="num">{{ p.ext }}</b><span class="cut">{{ p.name }}</span><span class="ink3 cut">{{ p.model }}</span></li></ul>
            </template>
            <p v-else class="ink3">Phones are not watched at this site.</p>
            <template v-if="data.switches.length">
              <p class="ink2"><PhTreeStructure :size="16" :class="unseen ? 't-warn' : data.switches.some((d) => !d.online) ? 't-err' : 't-ok'" /><template v-if="unseen">{{ data.switches.length }} switches, not reporting</template><template v-else>{{ data.switches.filter((d) => d.online).length }} of {{ data.switches.length }} switches online</template></p>
              <ul class="aps"><li v-for="d in data.switches" :key="d.name" v-note="d.model || (d.pinged ? 'Pinged' : '')" class="fill" :class="unseen && !d.pinged ? '' : d.online ? 'ok' : 'down'">{{ d.name }}</li></ul>
            </template>
            <template v-if="data.aps.length">
              <p class="ink2"><component :is="data.aps.some((a) => !a.online && !a.ignored) ? PhWifiX : PhWifiHigh" :size="16" :class="data.aps.some((a) => !a.online && !a.ignored) ? 't-warn' : 't-ok'" />{{ data.aps.filter((a) => a.online).length }} of {{ data.aps.length }} access points online<template v-if="site.wifi?.counts?.clients">, {{ site.wifi.counts.clients }} devices on them</template></p>
              <ul class="aps"><li v-for="a in data.aps" :key="a.name" v-note="`${a.model}${a.ignored ? ', ignored on purpose' : ''}`" class="fill" :class="a.ignored ? 'skip' : site.wifi?.state === 'stale' ? '' : a.online ? 'ok' : 'down'">{{ a.name }}</li></ul>
            </template>
          </div>
        </section>
      </div>
    </template>
    <Waiting v-else-if="!error" :heights="[76, 290, 150]" />
  </div>
</template>

<style scoped>
.boxes { display: grid; grid-template-columns: repeat(auto-fit, minmax(138px, 1fr)); gap: 8px; font-size: 14px; }
.boxes > * { min-height: 76px; border-radius: 10px; padding-inline: 14px; }
.old { filter: grayscale(0.85); }
.top { grid-template-columns: minmax(0, 1fr) 340px; }
.three { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.links { padding: 0 16px 8px; }
.links li { padding: 10px 0; border-top: 1px solid var(--line); display: grid; gap: 4px; }
.links li:first-child { border-top: 0; padding-top: 0; }
.links p { display: flex; align-items: center; justify-content: space-between; gap: 10px; min-height: 20px; }
.links b { font-weight: 500; }
.fleet-sec { overflow: hidden; }
.canvas { background: var(--canvas); border-top: 1px solid var(--line); padding: 14px 16px; }
.mini-key { display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 12px; color: var(--ink-2); }
.mini-key span { display: inline-flex; align-items: center; gap: 6px; }
.mini-key b { font-weight: 600; color: var(--ink); }
.mini-key i { width: 10px; height: 10px; border-radius: 2.5px; }
i.fine { background: var(--fleet-ok); } i.old { background: var(--warn-edge); } i.act { background: var(--err-fill); }
i.away { background: var(--panel); border: 1.25px solid var(--control-border); }
.list { padding: 0 8px 10px; }
.list li, .list a { display: flex; align-items: center; gap: 10px; min-height: 30px; padding: 0 8px; border-radius: 8px; }
.list li:has(a) { padding: 0; }
.list a { width: 100%; }
.list a:hover { background: var(--panel-3); }
.list .ink3 { margin-left: auto; font-size: 12px; white-space: nowrap; }
.state { width: 108px; flex: none; }
.list b { font-weight: 500; white-space: nowrap; min-width: 74px; text-align: right; }
.gear { display: grid; gap: 8px; align-content: start; }
.gear p { display: flex; align-items: center; gap: 8px; }
.off li { display: flex; align-items: center; gap: 8px; height: 26px; }
.off b { font-weight: 500; }
.off .ink3 { margin-left: auto; font-size: 12px; }
.aps { display: flex; flex-wrap: wrap; gap: 6px; }
.aps li { display: inline-flex; align-items: center; height: 24px; padding: 0 9px; border-radius: 6px; font-size: 12px; font-weight: 500; }
.aps .skip { text-decoration: line-through; }
.link { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; }
@media (max-width: 1180px) { .top, .three { grid-template-columns: minmax(0, 1fr); } }
</style>
