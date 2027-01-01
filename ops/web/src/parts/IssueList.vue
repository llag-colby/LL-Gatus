<script setup lang="ts">
import { computed, ref } from 'vue'
import { PhCheckCircle, PhWarning, PhWarningOctagon } from '@phosphor-icons/vue'
import { now } from '../lib/live'
import { brief } from '../lib/format'
import type { Issue } from '../lib/types'

// On a very bad day the list would push everything else off the page.
const props = withDefaults(defineProps<{ issues: Issue[]; calm?: string; most?: number }>(), { calm: undefined, most: 12 })
const all = ref(false)
const shown = computed(() => (all.value || props.issues.length <= props.most + 1 ? props.issues : props.issues.slice(0, props.most)))
</script>

<template>
  <TransitionGroup v-if="issues.length" tag="ul" name="row" class="issues">
    <li v-for="i in shown" :key="i.id">
      <RouterLink :to="i.to">
        <PhWarningOctagon v-if="i.severity === 'crit'" :size="18" weight="fill" class="t-err" aria-label="Urgent" /><PhWarning v-else :size="18" weight="fill" class="amber" aria-label="Needs a look" />
        <span class="words"><b>{{ i.title }}</b><span>{{ i.detail }}</span></span>
        <time v-if="i.since">{{ i.sinceMin && now - i.since >= 60_000 ? '>' : '' }}{{ brief(now - i.since) }}</time>
      </RouterLink>
    </li>
    <li v-if="issues.length > most + 1" key="more"><button class="more" @click="all = !all">{{ all ? 'Show fewer' : `Show ${issues.length - shown.length} more` }}</button></li>
  </TransitionGroup>
  <div v-else class="empty"><PhCheckCircle :size="28" /><b>Nothing needs you</b><span>{{ calm ?? 'Anything that breaks shows up here first.' }}</span></div>
</template>

<style scoped>
.issues { padding: 0 6px 8px; }
a { display: flex; gap: 10px; padding: 7px 10px; border-radius: 8px; align-items: flex-start; }
a:hover { background: var(--panel-3); }
.more { width: 100%; padding: 7px 10px 7px 38px; border-radius: 8px; text-align: left; font-size: 12px; font-weight: 500; color: var(--accent-text); }
.more:hover { background: var(--panel-3); }
a > svg { margin-top: 1px; }
.amber { color: var(--warn-edge); }
.words { min-width: 0; flex: 1; display: block; }
.words b { display: block; font-weight: 500; line-height: 18px; }
.words span { display: block; font-size: 12px; line-height: 16px; color: var(--ink-3); }
time { font-size: 12px; line-height: 18px; color: var(--ink-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
.row-enter-active { transition: opacity 0.14s, transform 0.22s; }
.row-leave-active { transition: opacity 0.12s; position: absolute; }
.row-move { transition: transform 0.24s ease-out; }
.row-enter-from { opacity: 0; transform: translateY(-6px); }
.row-leave-to { opacity: 0; }
</style>
