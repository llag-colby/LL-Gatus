<script setup lang="ts">
import { now } from '../lib/live'
import { brief } from '../lib/format'
import type { FeedEvent } from '../lib/types'
defineProps<{ events: FeedEvent[]; whole?: boolean }>()
</script>

<template>
  <ol v-if="events.length" class="feed" :class="{ whole }">
    <li v-for="(e, i) in events" :key="e.at + e.title + i">
      <component :is="e.to ? 'router-link' : 'div'" :to="e.to"><i class="dot" :class="e.tone" /><span class="t">{{ e.title }}<template v-if="e.count > 1">, {{ e.count }} times</template></span><time>{{ brief(now - e.at) }}</time></component>
    </li>
  </ol>
  <div v-else class="empty plain">Outages and threats from the last week show here.</div>
</template>

<style scoped>
/* Inside a box of fixed height, a row that does not fit wraps to a second
   column nobody sees. So a row is there or not, never cut in half. */
.feed { padding: 0 6px 8px; }
.feed.whole { position: absolute; inset: 0 0 8px; padding-bottom: 0; display: flex; flex-flow: column wrap; overflow: hidden; }
.whole li { width: 100%; }
li > * { display: flex; gap: 10px; padding: 5px 10px 5px 15px; border-radius: 8px; line-height: 18px; }
.dot { margin-top: 6px; }
.t { min-width: 0; text-wrap: pretty; }
a:hover { background: var(--panel-3); }
time { margin-left: auto; font-size: 12px; color: var(--ink-3); font-variant-numeric: tabular-nums; padding-left: 8px; }
</style>
