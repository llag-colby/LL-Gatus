<script setup lang="ts">
import { useRoute } from 'vue-router'
import HoverNote from './parts/HoverNote.vue'
import Shell from './shell/Shell.vue'
const route = useRoute()
</script>

<template>
  <RouterView v-if="route.meta.bare" />
  <Shell v-else-if="route.matched.length" />
  <HoverNote />
</template>
