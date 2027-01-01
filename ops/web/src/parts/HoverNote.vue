<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { note } from '../lib/note'

const el = ref<HTMLElement | null>(null)
const half = ref(0)
watch(() => note.text, async () => {
  await nextTick()
  half.value = (el.value?.offsetWidth ?? 0) / 2
})
const left = computed(() => Math.min(innerWidth - half.value - 8, Math.max(half.value + 8, note.x)))
</script>

<template>
  <div v-if="note.text" ref="el" class="note" role="tooltip"
    :style="{ left: `${left}px`, top: `${note.y}px`, transform: `translate(-50%, ${note.below ? '0' : '-100%'})` }">{{ note.text }}</div>
</template>
