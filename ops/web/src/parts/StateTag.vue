<script setup lang="ts">
import { computed } from 'vue'
import { PhWarning, PhWarningOctagon } from '@phosphor-icons/vue'
import { now } from '../lib/live'
import { brief, stateWord } from '../lib/format'
import { isBad } from '../lib/boxes'
import type { Check } from '../lib/types'

// A state as a box in its color, with how long it has been that way.
const props = defineProps<{ check: Check }>()
const text = computed(() => (isBad(props.check) && props.check.since ? `${stateWord[props.check.state]}, ${brief(now.value - props.check.since)}` : stateWord[props.check.state]))
</script>

<template>
  <span class="tag fill" :class="check.state"><PhWarningOctagon v-if="check.state === 'down'" :size="14" weight="fill" /><PhWarning v-else-if="isBad(check)" :size="14" weight="fill" />{{ text }}</span>
</template>

<style scoped>
.tag { display: inline-flex; align-items: center; justify-content: center; gap: 5px; min-width: 132px; height: 24px; padding: 0 10px; border-radius: 6px; font-size: 12px; font-weight: 500; white-space: nowrap; }
</style>
