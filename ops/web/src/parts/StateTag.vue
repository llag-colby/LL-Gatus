<script setup lang="ts">
import { computed } from 'vue'
import { now } from '../lib/live'
import { brief, stateWord } from '../lib/format'
import type { Check } from '../lib/types'

// A state as a word. Working is a quiet dot, so the pills on a page are
// only ever the things in trouble.
const props = defineProps<{ check: Check; what?: string }>()
const bad = computed(() => ['down', 'warn', 'stale'].includes(props.check.state))
const text = computed(() => {
  const c = props.check, word = props.what ? `${props.what}: ${stateWord[c.state].toLowerCase()}` : stateWord[c.state]
  return bad.value && c.since ? `${word}, ${brief(now.value - c.since)}` : word
})
</script>

<template>
  <span v-if="bad" class="pill" :class="{ err: check.state === 'down', warn: check.state === 'warn' }">{{ text }}</span>
  <span v-else class="calm"><i class="dot" :class="check.state" />{{ text }}</span>
</template>

<style scoped>
.calm { display: inline-flex; align-items: center; gap: 7px; color: var(--ink-2); white-space: nowrap; padding-left: 8px; }
</style>
