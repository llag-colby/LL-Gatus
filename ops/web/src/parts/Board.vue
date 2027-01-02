<script setup lang="ts">
import { computed, ref } from 'vue'
import { connection } from '../lib/live'
import { bestColumns, useWidth } from '../lib/size'
import type { Group, Site } from '../lib/types'
import GroupTile from './GroupTile.vue'
import SiteTile from './SiteTile.vue'

const props = defineProps<{ sites: Site[]; groups?: Group[] }>()
const box = ref<HTMLElement | null>(null)
const width = useWidth(box, 1000)
// Trouble first, then by name. A healthy site never jumps around.
const rank = { down: 0, warn: 1, stale: 1, none: 2, off: 2, ok: 2 }
const sorted = computed(() => [...props.sites].sort((a, b) => rank[a.state] - rank[b.state] || a.name.localeCompare(b.name)))
const cols = computed(() => bestColumns(props.sites.length + (props.groups?.length ?? 0), width.value, 212, 10))
</script>

<template>
  <div ref="box">
    <TransitionGroup tag="div" name="move" class="board" :class="{ old: connection === 'down' }" :style="{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }">
      <SiteTile v-for="s in sorted" :key="s.slug" :site="s" host />
      <GroupTile v-for="g in groups" :key="g.name" :group="g" />
    </TransitionGroup>
  </div>
</template>

<style scoped>
.board { display: grid; gap: 10px; font-size: 12.5px; }
/* No check has come in for a while, so the colors are not to be trusted. */
.old { filter: grayscale(0.85); }
.move-move { transition: transform 0.24s ease-out; }
</style>
