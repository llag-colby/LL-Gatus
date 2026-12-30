<template>
  <section :class="[T.surface, 'flex-none px-4 py-3']" :aria-label="title">
    <div class="flex items-baseline gap-3">
      <h2 :class="[T.ink, wall ? 'text-[18px]' : 'text-[14px]', 'font-semibold']">{{ title }}</h2>
      <span :class="[T.ink3, 'text-[12px] tabular-nums']">{{ fmt(machines.length) }} machines</span>
    </div>
    <div :class="['mt-2 grid gap-2', wall ? 'grid-cols-[repeat(auto-fill,minmax(240px,1fr))]' : 'grid-cols-[repeat(auto-fill,minmax(200px,1fr))]']">
      <button v-for="m in shown" :key="m.name" type="button" @click="$emit('open', m)"
        :class="[T.focus, T.hover, 'flex min-w-0 flex-col items-start rounded-lg border px-3 py-2 text-left', T.line]">
        <span class="flex w-full items-center gap-1.5">
          <span :class="[TONE[STATES[m.worst].tone].fill, 'h-2 w-2 flex-none rounded-full']" aria-hidden="true"></span>
          <span :class="[TONE[STATES[m.worst].tone].text, wall ? 'text-[14px]' : 'text-[12px]', 'font-medium']">{{ STATES[m.worst].label }}</span>
          <span v-if="m.fresh" :class="[TONE.blue.soft, TONE.blue.text, 'rounded-full px-1.5 text-[11px] font-medium']">New</span>
          <span :class="[T.ink3, 'ml-auto text-[11px] font-medium tabular-nums']">{{ age(m.newest, now) }}</span>
        </span>
        <span :class="[T.ink, wall ? 'text-[16px]' : 'text-[13px]', 'mt-0.5 w-full truncate font-mono font-medium']">{{ m.name }}</span>
        <span :class="[T.ink3, 'text-[12px] tabular-nums']">
          {{ m.threats.length }} {{ m.threats.length === 1 ? 'threat' : 'threats' }}<template v-if="m.infected"> · <span :class="TONE.err.text">infected</span></template>
        </span>
      </button>
      <span v-if="more" :class="[T.ink3, 'self-center px-2 text-[12px]']">and {{ more }} more</span>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { T, TONE, STATES, fmt, age } from './s1'

const props = defineProps({
  machines: { type: Array, default: () => [] },
  title: { type: String, default: 'Needs attention' },
  limit: { type: Number, default: 12 },
  now: { type: Number, default: 0 },
  wall: { type: Boolean, default: false },
})
defineEmits(['open'])

const shown = computed(() => props.machines.slice(0, props.limit))
const more = computed(() => Math.max(0, props.machines.length - props.limit))
</script>
