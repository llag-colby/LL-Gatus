<template>
  <section :class="PANEL" aria-label="Live activity">
    <div :class="PANEL_HEAD">
      <span class="flex items-center gap-2">
        <span class="h-2 w-2 flex-none rounded-full"
          :class="available ? 'bg-teal-500 dark:bg-teal-400 s1-blink' : 'bg-slate-400 dark:bg-slate-500'"></span>
        <span :class="LABEL">Live activity</span>
      </span>
      <span class="truncate font-mono text-xs tabular-nums text-slate-500 dark:text-slate-400">
        <template v-if="available">checked {{ ago(feed.checkedAt, now) }}</template>
        <template v-else>unavailable</template>
      </span>
    </div>

    <!-- The feed endpoint is the one part of this page not yet proven against
         the tenant. When it cannot be read the panel says so and why, and
         the rest of the page carries on. -->
    <div v-if="!available" class="flex-none border-b border-slate-200 px-4 py-3 text-sm dark:border-slate-700/80">
      <p class="font-semibold text-slate-800 dark:text-slate-200">The console's activity feed could not be read.</p>
      <p class="mt-1 text-slate-600 dark:text-slate-300">
        Everything else on this page is unaffected.
        <template v-if="feed.retryAt">Retrying {{ until(feed.retryAt, now) }}.</template>
      </p>
      <pre v-if="feed.error" class="mt-2 max-h-24 overflow-auto whitespace-pre-wrap break-words rounded-md bg-slate-100 px-2 py-1.5 font-mono text-xs text-slate-700 dark:bg-slate-800 dark:text-slate-300">{{ feed.error }}</pre>
      <p v-if="items.length" class="mt-2 text-xs text-slate-500 dark:text-slate-400">
        Showing the last events read, {{ ago(feed.updatedAt, now) }}.
      </p>
    </div>

    <TransitionGroup tag="ol" name="s1-feed" class="min-h-0 flex-1" :class="wall ? 'overflow-hidden' : 'overflow-y-auto'">
      <li v-for="a in shown" :key="a.id || a.createdAt + a.primary">
        <component :is="a.threatId ? 'button' : 'div'" :type="a.threatId ? 'button' : undefined"
          class="flex w-full gap-3 border-b border-slate-100 px-4 text-left dark:border-slate-800"
          :class="[
            wall ? 'py-2.5' : 'py-2',
            a.threatId ? 'cursor-pointer hover:bg-slate-50 dark:hover:bg-slate-800/60' : '',
            fresh(a) ? 'bg-violet-50 dark:bg-violet-900/20' : '',
          ]"
          @click="a.threatId && $emit('select', a)">
          <span class="mt-1.5 h-2 w-2 flex-none rounded-full" :class="tone(a.tone).fill"></span>
          <span class="min-w-0 flex-1">
            <span class="block text-slate-800 dark:text-slate-200" :class="wall ? 'text-base' : 'text-sm'">{{ a.primary || kindLabel(a.kind) }}</span>
            <span v-if="a.secondary && !wall" class="block truncate text-xs text-slate-500 dark:text-slate-400" :title="a.secondary">{{ a.secondary }}</span>
            <span class="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs">
              <span class="font-mono tabular-nums text-slate-500 dark:text-slate-400" :title="stamp(a.createdAt)">{{ ago(a.createdAt, now) }}</span>
              <span class="font-semibold" :class="tone(a.tone).text">{{ kindLabel(a.kind) }}</span>
              <span v-if="a.endpoint" class="truncate font-mono text-slate-600 dark:text-slate-300">{{ a.endpoint }}</span>
            </span>
          </span>
        </component>
      </li>
      <li v-if="!shown.length && available" key="empty" class="px-4 py-8 text-center text-sm text-slate-500 dark:text-slate-400">
        No recent console activity.
      </li>
    </TransitionGroup>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { tone, ago, until, stamp, toMs, PANEL, PANEL_HEAD, LABEL } from './s1'

const props = defineProps({
  feed: { type: Object, default: () => ({ items: [] }) },
  now: { type: Number, required: true },
  wall: { type: Boolean, default: false },
  wallRows: { type: Number, default: 12 },
})
defineEmits(['select'])

const available = computed(() => !!(props.feed && props.feed.available))
const items = computed(() => (props.feed && props.feed.items) || [])
const shown = computed(() => (props.wall ? items.value.slice(0, props.wallRows) : items.value))

// Events from the last two minutes are tinted so a glance shows the feed is
// moving.
const fresh = (a) => {
  const ms = toMs(a.createdAt)
  return ms > 0 && props.now - ms < 120000
}

const KINDS = {
  detected: 'Detected', mitigated: 'Mitigated', failed: 'Action failed', closed: 'Closed',
  verdict: 'Verdict', threat: 'Threat', agent: 'Agent', console: 'Console',
}
const kindLabel = (k) => KINDS[k] || 'Event'
</script>

<style scoped>
.s1-feed-enter-active { transition: transform 400ms ease-out, opacity 400ms ease-out; }
.s1-feed-enter-from { transform: translateY(-0.5rem); opacity: 0; }
.s1-blink { animation: s1-blink 2.4s ease-in-out infinite; }
@keyframes s1-blink { 0%, 100% { opacity: 1; } 50% { opacity: 0.3; } }
@media (prefers-reduced-motion: reduce) {
  .s1-feed-enter-active { transition: none; }
  .s1-blink { animation: none; }
}
</style>
