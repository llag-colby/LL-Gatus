<script setup lang="ts">
import { PhPlus, PhWarning, PhWarningOctagon } from '@phosphor-icons/vue'
import { oldUrl, type Box } from '../lib/boxes'

// One thing, as one box filled red, yellow or green. Trouble also has a sign,
// for eyes that do not tell the colors apart.
defineProps<{ box: Box; site?: string; wide?: boolean; host?: boolean }>()
</script>

<template>
  <a v-if="box.add && site" v-note="box.note" class="block fill unset" :class="{ wide }" :href="oldUrl(`/pings?card=${encodeURIComponent(site)}&row=${encodeURIComponent(box.add)}`)" target="_blank" rel="noopener" @click.stop>
    <span class="name">{{ box.label }}</span><b><PhPlus size="0.95em" weight="bold" />{{ box.value }}</b>
  </a>
  <span v-else v-note="box.note" class="block fill" :class="[box.state, { wide, mid: box.value.length === 7, long: box.value.length > 7 }]">
    <span class="name">{{ box.label }}</span>
    <b><PhWarningOctagon v-if="box.state === 'down'" size="1.1em" weight="fill" /><PhWarning v-else-if="box.state === 'warn' || box.state === 'stale'" size="1.1em" weight="fill" />{{ box.value }}</b>
    <small v-if="host && box.host">{{ box.host }}</small>
  </span>
</template>

<style scoped>
/* Sized in em, so the same box works on a desk and across a room. */
.block { display: flex; flex-direction: column; justify-content: center; min-width: 0; padding: 0.42em 0.6em; border-radius: 0.45em; line-height: 1.3; white-space: nowrap; overflow: hidden; }
.name { font-size: 0.92em; overflow: hidden; text-overflow: ellipsis; }
b { font-weight: 600; font-size: 1.08em; display: flex; align-items: center; gap: 0.3em; font-variant-numeric: tabular-nums; }
small { font-size: 0.86em; font-variant-numeric: tabular-nums; }
.wide { flex-direction: row; align-items: center; justify-content: space-between; gap: 0.6em; }
.wide small { order: 1; margin-right: auto; }
.wide b { order: 2; }
/* No room for both: the words and the color stay, the sign goes. */
.block { container-type: inline-size; }
@container (max-width: 4.8em) { .block:not(.wide) b svg { display: none; } }
@container (max-width: 5.4em) { .mid:not(.wide) b svg { display: none; } }
@container (max-width: 6.2em) { .long:not(.wide) b svg { display: none; } }
@container (max-width: 9em) { .wide b svg { display: none; } }
a.block:hover { background: var(--accent); color: var(--accent-ink); }
a.block b { font-weight: 500; }
</style>
