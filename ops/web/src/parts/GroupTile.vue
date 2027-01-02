<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { now } from '../lib/live'
import { groupLines } from '../lib/boxes'
import type { Group } from '../lib/types'
import Block from './Block.vue'

// Servers, shares and apps, drawn like a site: a frame, and a box for each.
const props = defineProps<{ group: Group; bare?: boolean }>()
const router = useRouter()
const lines = computed(() => groupLines(props.group, now.value))
const cols = computed(() => Math.ceil(lines.value.length / 4))
</script>

<template>
  <section class="tile fill deep" :class="[group.state, { bare }]" @click="bare || router.push('/servers')">
    <header><RouterLink to="/servers" class="cut" @click.stop>{{ group.name }}</RouterLink></header>
    <div class="lines" :style="{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }">
      <div v-for="l in lines" :key="l[0].key" class="line" :class="{ pair: l.length > 1 }"><Block v-for="b in l" :key="b.key" :box="b" wide /></div>
    </div>
  </section>
</template>

<style scoped>
.tile { display: flex; flex-direction: column; gap: 0.3em; padding: 0.3em; border-radius: 0.8em; min-width: 0; box-shadow: var(--shadow-rest); cursor: pointer; transition: transform 0.1s; }
.tile.bare { cursor: inherit; }
.tile:not(.bare):hover { transform: translateY(-1px); box-shadow: var(--shadow-menu); }
header { padding: 0.2em 0.45em 0.1em; font-weight: 600; font-size: 1.14em; line-height: 1.4; white-space: nowrap; display: flex; }
.lines { flex: 1; display: grid; grid-auto-rows: minmax(0, 1fr); gap: 0.3em; }
.line { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 0.3em; }
.pair { grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr); }
</style>
