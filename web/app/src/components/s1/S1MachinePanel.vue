<template>
  <aside :class="['fixed inset-y-0 right-0 z-40 flex w-[380px] max-w-full flex-col border-l bg-white shadow-[0_12px_40px_rgba(20,30,55,.26)] dark:bg-[#181c22] dark:shadow-[0_12px_40px_rgba(0,0,0,.6)]', T.line]"
    role="dialog" :aria-label="machine.name">
    <div :class="['flex flex-none items-start gap-2 border-b px-4 py-3', T.line]">
      <div class="min-w-0 flex-1">
        <h2 :class="[T.ink, 'truncate font-mono text-[15px] font-semibold']">{{ machine.name }}</h2>
        <p :class="[T.ink3, 'text-[12px]']">
          {{ [machine.os, `${machine.threats.length} open`].filter(Boolean).join(' · ') }}
          <span v-if="machine.infected" :class="[TONE.err.text, 'font-medium']"> · infected</span>
        </p>
      </div>
      <button type="button" :class="[T.iconBtn, T.focus]" aria-label="Close" data-tooltip="Close" @click="$emit('close')">
        <X class="h-4 w-4" />
      </button>
    </div>

    <ul :class="['min-h-0 flex-1 overflow-auto divide-y', T.divide]">
      <li v-for="th in machine.threats" :key="th.id" class="px-4 py-2.5">
        <div class="flex items-center gap-2">
          <span :class="[TONE[STATES[stateOf(th)].tone].soft, TONE[STATES[stateOf(th)].tone].text, 'flex-none rounded-full px-2 py-px text-[12px] font-medium']">
            {{ STATES[stateOf(th)].label }}
          </span>
          <span :class="[T.ink3, 'ml-auto flex-none text-[12px] tabular-nums']">{{ age(th.createdAt, now) }}</span>
        </div>
        <div class="mt-1 flex items-center gap-2">
          <span :class="[T.ink, 'min-w-0 flex-1 truncate text-[13px]']" :data-tooltip="th.name">{{ th.name || 'Unnamed threat' }}</span>
          <a v-if="baseUrl && th.id" :href="`${baseUrl}/incidents/threats/${encodeURIComponent(th.id)}/overview`"
            target="_blank" rel="noopener" :class="[T.blueText, 'flex-none text-[12px] font-medium hover:underline']">Open</a>
        </div>
      </li>
    </ul>

    <div :class="['flex-none border-t px-4 py-3', T.line]">
      <a v-if="baseUrl" :href="`${baseUrl}/incidents/threats`" target="_blank" rel="noopener" :class="[T.btn, T.focus, 'w-full justify-center']">
        <ExternalLink class="h-4 w-4" />Open threats in SentinelOne
      </a>
    </div>
  </aside>
</template>

<script setup>
import { X, ExternalLink } from 'lucide-vue-next'
import { T, TONE, STATES, stateOf, age } from './s1'

defineProps({
  machine: { type: Object, required: true },
  baseUrl: { type: String, default: '' },
  now: { type: Number, default: 0 },
})
defineEmits(['close'])
</script>
