<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PhCheckCircle, PhWarning, PhWarningOctagon } from '@phosphor-icons/vue'
import { now } from '../../lib/live'
import { brief } from '../../lib/format'
import type { Issue } from '../../lib/types'

// As many as fit, whole. What does not fit is counted, never cut in half.
const props = defineProps<{ issues: Issue[]; em: number }>()
const ROW = 3.9
const box = ref<HTMLElement | null>(null), height = ref(600)
const watcher = new ResizeObserver(([e]) => { height.value = e.contentRect.height })
onMounted(() => { if (box.value) watcher.observe(box.value) })
onBeforeUnmount(() => watcher.disconnect())
const room = computed(() => Math.max(1, Math.floor(height.value / (ROW * props.em))))
const shown = computed(() => (props.issues.length <= room.value ? props.issues : props.issues.slice(0, Math.max(1, room.value - 1))))
const rest = computed(() => props.issues.length - shown.value.length)
</script>

<template>
  <div ref="box" class="box">
    <ul v-if="issues.length">
      <li v-for="i in shown" :key="i.id" :style="{ height: `${ROW}em` }">
        <PhWarningOctagon v-if="i.severity === 'crit'" size="1.7em" weight="fill" class="t-err" /><PhWarning v-else size="1.7em" weight="fill" class="amber" />
        <span><b class="cut">{{ i.title }}</b><span class="cut">{{ i.detail }}</span></span>
        <time v-if="i.since">{{ brief(now - i.since) }}</time>
      </li>
      <li v-if="rest" class="rest">and {{ rest }} more</li>
    </ul>
    <div v-else class="calm"><PhCheckCircle size="4em" /><b>Nothing needs you</b></div>
  </div>
</template>

<style scoped>
.box { flex: 1; min-height: 0; overflow: hidden; padding: 0 1.1em; }
li { display: flex; align-items: center; gap: 0.8em; border-top: 1px solid var(--line); }
li > span { min-width: 0; flex: 1; }
li b { display: block; font-size: 1.15em; font-weight: 500; }
li span span { display: block; color: var(--ink-3); font-size: 1.02em; }
time { font-size: 1.1em; color: var(--ink-2); font-variant-numeric: tabular-nums; }
.amber { color: var(--warn-edge); }
.rest { height: 2.6em; color: var(--ink-2); font-size: 1.1em; }
.calm { height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 0.5em; color: var(--ok); }
.calm b { font-size: 1.4em; font-weight: 500; color: var(--ink); }
</style>
