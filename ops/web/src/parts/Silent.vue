<script setup lang="ts">
import { PhPlugs } from '@phosphor-icons/vue'
import type { Silence } from '../lib/sources'
// Stands where a source's numbers would be when it has never answered.
defineProps<{ why: Silence; wall?: boolean }>()
</script>

<template>
  <div class="empty plain" :class="{ wall }"><PhPlugs :size="wall ? '5em' : 28" /><b>{{ why.title }}</b><span>{{ why.text }}</span></div>
</template>

<style scoped>
.wall { flex: 1; justify-content: center; gap: 0.5em; font-size: 1em; }
.wall b { font-size: 2.2em; line-height: 1.3; }
.wall span { font-size: 1.4em; line-height: 1.4; max-width: 40em; }
</style>
