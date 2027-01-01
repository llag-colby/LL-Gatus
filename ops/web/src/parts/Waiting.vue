<script setup lang="ts">
defineProps<{ heights?: number[] }>()
</script>

<template>
  <div class="grid" aria-busy="true">
    <span class="sr">Loading</span>
    <div v-for="(h, i) in heights ?? [76, 320, 240]" :key="i" class="wait" :style="{ height: `${h}px` }" />
  </div>
</template>
