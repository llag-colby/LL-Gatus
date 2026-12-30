<template>
  <section :class="[T.surface, 'flex min-h-0 min-w-0 flex-col overflow-hidden']" aria-label="Activity">
    <div class="flex flex-none items-center gap-3 px-4 pt-3 pb-3">
      <h2 :class="[T.ink, wall ? 'text-[18px]' : 'text-[14px]', 'font-semibold']">Activity</h2>
      <span v-if="!feed.available && feed.error" :class="[TONE.warn.text, 'text-[12px] font-medium']"
        :data-tooltip="feed.error">Feed unavailable</span>
      <div v-if="!wall" :class="[T.track, 'ml-auto inline-flex rounded-lg p-0.5']">
        <button v-for="v in VIEWS" :key="v.id" type="button" @click="view = v.id"
          :class="[T.focus, 'h-[26px] rounded-md px-2.5 text-[12px] font-medium',
            view === v.id ? 'bg-white text-[#1a2133] shadow-sm dark:bg-[#181c22] dark:text-[#eceef3]' : 'text-[#525c70] dark:text-[#c0c4cc]']">
          {{ v.label }}
        </button>
      </div>
    </div>
    <ul :class="['min-h-0 flex-1 overflow-auto border-t divide-y', T.line, T.divide]">
      <li v-for="a in items" :key="a.id"
        @click="a.threatId && $emit('open', a)"
        :class="['flex items-center gap-2.5 px-4', wall ? 'h-12' : 'h-9', a.threatId ? ['cursor-pointer', T.hover] : '']">
        <span :class="[dot(a.tone), 'h-2 w-2 flex-none rounded-full']" aria-hidden="true"></span>
        <span :class="[T.ink, wall ? 'text-[15px]' : 'text-[13px]', 'min-w-0 flex-1 truncate']" :data-tooltip="a.primary">{{ a.primary }}</span>
        <span :class="[T.ink3, wall ? 'text-[13px]' : 'text-[11px]', 'flex-none font-medium tabular-nums']">{{ age(a.createdAt, now) }}</span>
      </li>
      <li v-if="!items.length" :class="[T.ink3, 'px-4 py-8 text-center text-[13px]']">
        {{ feed.available || feed.items ? 'Nothing recent.' : 'Waiting for the feed.' }}
      </li>
    </ul>
  </section>
</template>

<script setup>
import { ref, computed } from 'vue'
import { T, TONE, age } from './s1'

const props = defineProps({
  feed: { type: Object, default: () => ({}) },
  now: { type: Number, default: 0 },
  wall: { type: Boolean, default: false },
})
defineEmits(['open'])

const VIEWS = [{ id: 'threats', label: 'Threats' }, { id: 'all', label: 'All' }]
const view = ref('threats')
// Agent scans, logins and connects are most of the feed and none of the news.
const THREAT_KINDS = new Set(['detected', 'mitigated', 'failed', 'closed', 'verdict', 'threat'])

const items = computed(() => {
  const all = props.feed.items || []
  const list = (props.wall || view.value === 'threats') ? all.filter(a => THREAT_KINDS.has(a.kind)) : all
  return list.slice(0, 40)
})

const dot = (tone) => ({
  crit: TONE.err.fill,
  warn: TONE.warn.fill,
  ok: TONE.ok.fill,
  info: TONE.blue.fill,
}[tone] || TONE.muted.fill)
</script>
