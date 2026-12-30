<template>
  <section :class="[T.surface, 'flex min-h-0 min-w-0 flex-col overflow-hidden']" aria-label="Machines with open threats">
    <div class="flex flex-none flex-wrap items-center gap-x-4 gap-y-2 px-4 pt-3 pb-3">
      <h2 :class="[T.ink, wall ? 'text-[18px]' : 'text-[14px]', 'font-semibold']">Machines</h2>
      <span :class="[T.ink3, 'text-[12px] tabular-nums']">{{ fmt(machines.length) }} with open threats</span>
      <div v-if="!wall" class="ml-auto flex flex-wrap gap-1.5">
        <button v-for="f in filters" :key="f.id" type="button" @click="$emit('filter', f.id)"
          :class="[T.focus, 'inline-flex h-7 items-center gap-1.5 rounded-full border px-3 text-[12px] font-medium',
            active === f.id
              ? 'border-transparent bg-[#e9f0ff] text-[#2459e0] dark:bg-[#1c2f53] dark:text-[#8ab4ff]'
              : 'border-[#e1e5ee] text-[#525c70] hover:bg-[#f6f8fb] dark:border-[#2c3038] dark:text-[#c0c4cc] dark:hover:bg-[#1e2229]']">
          {{ f.label }}<span class="tabular-nums opacity-70">{{ f.count }}</span>
        </button>
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-auto">
      <table class="w-full border-collapse">
        <thead :class="[T.head, 'sticky top-0 z-10']">
          <tr :class="[T.ink2, wall ? 'text-[14px]' : 'text-[12px]', 'font-medium']">
            <th class="w-[9.5rem] px-4 py-2 text-left font-medium">Status</th>
            <th class="px-2 py-2 text-left font-medium">Machine</th>
            <th class="w-24 px-2 py-2 text-right font-medium">Threats</th>
            <th class="w-24 px-4 py-2 text-right font-medium">Newest</th>
          </tr>
        </thead>
        <tbody :class="['divide-y', T.divide]">
          <tr v-for="m in shown" :key="m.name" @click="$emit('open', m)" tabindex="0"
            @keydown.enter="$emit('open', m)"
            :class="[T.hover, T.focus, 'cursor-pointer', wall ? 'h-12 text-[16px]' : 'h-9 text-[13px]']">
            <td class="px-4">
              <span :class="[TONE[STATES[m.worst].tone].soft, TONE[STATES[m.worst].tone].text,
                'inline-flex items-center rounded-full px-2 py-px font-medium', wall ? 'text-[14px]' : 'text-[12px]']">
                {{ STATES[m.worst].label }}
              </span>
            </td>
            <td :class="[T.ink, 'px-2']">
              <span class="font-mono font-medium" :class="wall ? 'text-[15px]' : 'text-[12px]'">{{ m.name }}</span>
              <span v-if="m.infected" :class="[TONE.err.text, 'ml-2 text-[12px] font-medium']">infected</span>
              <span v-if="m.fresh" :class="[TONE.blue.soft, TONE.blue.text, 'ml-2 rounded-full px-2 py-px text-[11px] font-medium']">New</span>
            </td>
            <td :class="[T.ink, 'px-2 text-right font-semibold tabular-nums']">{{ m.threats.length }}</td>
            <td :class="[T.ink2, 'px-4 text-right tabular-nums']">{{ age(m.newest, now) }}</td>
          </tr>
        </tbody>
      </table>
      <div v-if="!shown.length" class="flex flex-col items-center gap-1 px-4 py-10 text-center">
        <ShieldCheck :class="[TONE.ok.text, 'h-6 w-6']" />
        <p :class="[T.ink2, 'text-[13px]']">{{ active === 'all' ? 'No open threats.' : 'Nothing in this view.' }}</p>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { ShieldCheck } from 'lucide-vue-next'
import { T, TONE, STATES, fmt, age } from './s1'

const props = defineProps({
  machines: { type: Array, default: () => [] },
  active: { type: String, default: 'all' },
  now: { type: Number, default: 0 },
  wall: { type: Boolean, default: false },
})
defineEmits(['filter', 'open'])

const TESTS = {
  all: () => true,
  action: (m) => m.needsAction,
  failed: (m) => m.failed,
  infected: (m) => m.infected,
  new: (m) => m.fresh,
}
const filters = computed(() => [
  { id: 'all', label: 'All' },
  { id: 'action', label: 'Needs action' },
  { id: 'failed', label: 'Failed' },
  { id: 'infected', label: 'Infected' },
  { id: 'new', label: 'New' },
].map(f => ({ ...f, count: props.machines.filter(TESTS[f.id]).length })))

// The wall always shows everything, worst first.
const shown = computed(() => props.machines.filter(TESTS[props.wall ? 'all' : props.active] || TESTS.all))
</script>
