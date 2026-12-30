<template>
  <section :class="[T.surface, 'flex-none px-4 py-3']" aria-label="Fleet">
    <div class="flex items-baseline gap-3">
      <h2 :class="[T.ink, wall ? 'text-[18px]' : 'text-[14px]', 'font-semibold']">Fleet</h2>
      <span :class="[T.ink3, 'text-[12px] tabular-nums']">{{ fmt(agents.total) }} agents</span>
      <span :class="[onlineTone.text, 'ml-auto font-semibold tabular-nums', wall ? 'text-[18px]' : 'text-[14px]']">{{ onlinePct }}% online</span>
    </div>
    <div :class="[T.track, 'mt-2 h-1.5 overflow-hidden rounded-full']">
      <div :class="[onlineTone.fill, 'h-full rounded-full']" :style="{ width: onlinePct + '%' }"></div>
    </div>
    <dl class="mt-3 grid grid-cols-3 gap-2">
      <div v-for="f in facts" :key="f.label">
        <dt :class="[T.ink3, 'text-[12px]']">{{ f.label }}</dt>
        <dd :class="[f.tone ? TONE[f.tone].text : T.ink, 'whitespace-nowrap font-semibold tabular-nums', wall ? 'text-[18px]' : 'text-[14px]']">{{ f.value }}</dd>
      </div>
    </dl>

    <div class="mt-4 flex items-baseline gap-3">
      <h3 :class="[T.ink, 'text-[13px] font-semibold']">Detections</h3>
      <span :class="[T.ink3, 'text-[12px]']">last {{ days.length }} days</span>
      <span :class="[T.ink2, 'ml-auto text-[12px] tabular-nums']">{{ fmt(total) }} total</span>
    </div>
    <div class="mt-2 flex h-14 items-end gap-[3px]" role="img" :aria-label="`${total} detections in ${days.length} days`">
      <div v-for="(d, i) in days" :key="d.date" class="flex h-full flex-1 items-end"
        :data-tooltip="`${d.label}: ${d.created}`">
        <div :class="[i === days.length - 1 ? TONE.blue.fill : TONE.muted.fill, 'w-full rounded-[2px]']"
          :style="{ height: d.created ? Math.max(8, (d.created / peak) * 100) + '%' : '2px', opacity: d.created ? 1 : 0.45 }"></div>
      </div>
    </div>
    <div :class="[T.ink3, 'mt-1 flex justify-between text-[11px] font-medium']">
      <span>{{ days.length ? days[0].label : '' }}</span><span>Today</span>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { T, TONE, fmt } from './s1'

const props = defineProps({
  agents: { type: Object, default: () => ({}) },
  trend: { type: Array, default: () => [] },
  wall: { type: Boolean, default: false },
})

const onlinePct = computed(() => props.agents.total ? Math.round((props.agents.online / props.agents.total) * 100) : 0)
const onlineTone = computed(() => onlinePct.value >= 90 ? TONE.ok : onlinePct.value >= 75 ? TONE.warn : TONE.err)

const facts = computed(() => {
  const a = props.agents
  const used = a.activeLicenses || 0
  const of = a.totalLicenses || 0
  const over = of && used > of
  return [
    { label: 'Offline', value: fmt(a.offline != null ? a.offline : (a.total || 0) - (a.online || 0)) },
    { label: 'Out of date', value: fmt(a.outOfDate), tone: a.outOfDate ? 'warn' : '' },
    { label: over ? `${fmt(used - of)} over licence` : 'Licences', value: of ? `${fmt(used)} / ${fmt(of)}` : fmt(used), tone: over ? 'err' : '' },
  ]
})

const days = computed(() => props.trend.map(p => {
  const d = new Date(`${p.date}T12:00:00`)
  return { date: p.date, created: p.created || 0, label: d.toLocaleDateString([], { month: 'short', day: 'numeric' }) }
}))
const total = computed(() => days.value.reduce((n, d) => n + d.created, 0))
const peak = computed(() => Math.max(1, ...days.value.map(d => d.created)))
</script>
