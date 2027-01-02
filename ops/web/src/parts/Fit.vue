<script setup lang="ts">
import { computed, ref } from 'vue'
import { bestColumns, useWidth } from '../lib/size'

// A grid of boxes that picks its columns so the last row is not left half empty.
const props = defineProps<{ n: number; least: number }>()
const box = ref<HTMLElement | null>(null)
const width = useWidth(box, 1000)
// On a phone, two smaller boxes side by side beat one long column.
const cols = computed(() => bestColumns(props.n, width.value, width.value < 480 ? Math.min(props.least, 150) : props.least, 10))
</script>

<template>
  <ul ref="box" :style="{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }"><slot /></ul>
</template>

<style scoped>
ul { display: grid; gap: 10px; }
</style>
