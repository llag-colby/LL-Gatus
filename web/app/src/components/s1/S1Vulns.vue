<template>
  <section :class="[T.surface, 'flex min-h-0 min-w-0 flex-col overflow-hidden']" aria-label="Vulnerabilities">
    <div class="flex flex-none flex-wrap items-baseline gap-x-3 gap-y-1 px-4 pt-3 pb-3">
      <h2 :class="[T.ink, wall ? 'text-[18px]' : 'text-[14px]', 'font-semibold']">Vulnerabilities</h2>
      <span v-if="v.available" :class="[T.ink3, 'text-[12px] tabular-nums']">
        {{ fmt(v.cves) }} open CVEs on {{ fmt(v.machines) }} machines
      </span>
      <span v-if="v.available" :class="[T.ink3, 'ml-auto text-[11px] font-medium']"
        :data-tooltip="v.error ? `Last read failed: ${v.error}` : 'Read every 30 minutes'">
        <span v-if="v.error" :class="TONE.warn.text">stale, </span>{{ ageLabel }}
      </span>
    </div>

    <!-- Not available: one line, why. -->
    <div v-if="!v.available" :class="['flex flex-1 items-center gap-3 border-t px-4 py-4', T.line]">
      <ShieldQuestion :class="[T.ink3, 'h-5 w-5 flex-none']" />
      <span :class="[T.ink2, 'text-[13px]']">{{ v.error || 'Reading vulnerability data from SentinelOne.' }}</span>
    </div>

    <template v-else>
      <!-- Severity: the same bento strip as the top of the page. -->
      <div :class="['grid flex-none grid-cols-2 border-t sm:grid-cols-4', T.line]">
        <div v-for="(s, i) in severity" :key="s.name"
          :class="['px-4 py-3', i > 0 ? ['sm:border-l', T.line] : '', i === 2 ? ['border-t sm:border-t-0', T.line] : '', i === 3 ? ['border-l border-t sm:border-t-0', T.line] : '']">
          <div class="flex items-center gap-1.5">
            <span :class="[TONE[s.tone].fill, 'h-2 w-2 rounded-full']" aria-hidden="true"></span>
            <span :class="[T.ink2, wall ? 'text-[15px]' : 'text-[12px]']">{{ s.name }}</span>
          </div>
          <div :class="[s.cves && s.alert ? TONE[s.tone].text : T.ink, wall ? 'text-[34px]' : 'text-[22px]', 'font-semibold leading-tight tabular-nums']">{{ fmt(s.cves) }}</div>
          <div :class="[T.ink3, wall ? 'text-[14px]' : 'text-[12px]', 'tabular-nums']">{{ fmt(s.machines) }} machines</div>
        </div>
      </div>

      <!-- What to patch first -->
      <div :class="['grid min-h-0 flex-1 border-t lg:grid-cols-2', T.line]">
        <div class="flex min-h-0 flex-col">
          <h3 :class="[T.ink, 'flex-none px-4 pt-3 pb-1 text-[13px] font-semibold']">Most exposed apps</h3>
          <ul class="min-h-0 flex-1 overflow-auto pb-2">
            <li v-for="a in v.topApps || []" :key="a.name" :class="['px-4', wall ? 'py-2' : 'py-1.5']">
              <div class="flex items-baseline gap-2">
                <span :class="[T.ink, wall ? 'text-[16px]' : 'text-[13px]', 'min-w-0 flex-1 truncate']" :data-tooltip="a.name">{{ a.name }}</span>
                <span v-if="a.critical" :class="[TONE.err.text, 'flex-none text-[12px] font-semibold tabular-nums']" :data-tooltip="`${a.critical} critical CVEs`">{{ a.critical }} crit</span>
                <span v-if="a.high" :class="[TONE.warn.text, 'flex-none text-[12px] font-semibold tabular-nums']" :data-tooltip="`${a.high} high CVEs`">{{ a.high }} high</span>
                <span :class="[T.ink2, 'w-14 flex-none text-right text-[12px] tabular-nums']">{{ fmt(a.machines) }}</span>
              </div>
              <div :class="[T.track, 'mt-1 h-1 overflow-hidden rounded-full']">
                <div :class="[a.critical ? TONE.err.fill : TONE.warn.fill, 'h-full rounded-full']" :style="{ width: pct(a.machines, appPeak) + '%' }"></div>
              </div>
            </li>
            <li v-if="!(v.topApps || []).length" :class="[T.ink3, 'px-4 py-3 text-[13px]']">No critical or high CVEs.</li>
          </ul>
        </div>
        <div :class="['flex min-h-0 flex-col border-t lg:border-t-0 lg:border-l', T.line]">
          <h3 :class="[T.ink, 'flex-none px-4 pt-3 pb-1 text-[13px] font-semibold']">Top CVEs</h3>
          <ul class="min-h-0 flex-1 overflow-auto pb-2">
            <li v-for="c in v.topCves || []" :key="c.id" :class="['flex items-center gap-2 px-4', wall ? 'h-10' : 'h-8']">
              <span :class="[TONE[sevTone(c.severity)].fill, 'h-2 w-2 flex-none rounded-full']" :data-tooltip="c.severity"></span>
              <a :href="`https://nvd.nist.gov/vuln/detail/${encodeURIComponent(c.id)}`" target="_blank" rel="noopener"
                :class="[T.ink, wall ? 'text-[14px]' : 'text-[12px]', 'flex-none font-mono font-medium hover:underline']">{{ c.id }}</a>
              <span :class="[T.ink3, wall ? 'text-[14px]' : 'text-[12px]', 'min-w-0 flex-1 truncate']">{{ c.app }}</span>
              <span :class="[T.ink2, 'flex-none text-[12px] tabular-nums']" :data-tooltip="`${c.machines} machines`">{{ fmt(c.machines) }}</span>
            </li>
            <li v-if="!(v.topCves || []).length" :class="[T.ink3, 'px-4 py-3 text-[13px]']">No open CVEs.</li>
          </ul>
        </div>
      </div>
    </template>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { ShieldQuestion } from 'lucide-vue-next'
import { T, TONE, fmt, age } from './s1'

const props = defineProps({
  vulns: { type: Object, default: () => ({}) },
  now: { type: Number, default: 0 },
  wall: { type: Boolean, default: false },
})

const v = computed(() => props.vulns || {})
const SEV = {
  Critical: { tone: 'err', alert: true },
  High: { tone: 'warn', alert: true },
  Medium: { tone: 'muted', alert: false },
  Low: { tone: 'muted', alert: false },
}
const severity = computed(() => (v.value.severity || []).map(s => ({ ...s, ...(SEV[s.name] || SEV.Low) })))
const sevTone = (s) => (SEV[s] || SEV.Low).tone
const appPeak = computed(() => Math.max(1, ...(v.value.topApps || []).map(a => a.machines)))
const pct = (n, of) => Math.max(2, Math.round((n / of) * 100))
const ageLabel = computed(() => {
  const a = age(v.value.updatedAt, props.now)
  return a ? (a === 'now' ? 'updated now' : `updated ${a} ago`) : ''
})
</script>
