<script setup lang="ts">
// How full something is, or how far along. `mark` is where it should be by now.
defineProps<{ value: number; tone?: 'ok' | 'warn' | 'err' | ''; mark?: number; label?: string }>()
</script>

<template>
  <div class="meter" role="img" :aria-label="label">
    <i :class="tone" :style="{ width: `${Math.min(100, Math.max(0, value))}%` }" />
    <u v-if="mark !== undefined" :style="{ left: `${Math.min(100, mark)}%` }" />
  </div>
</template>

<style scoped>
.meter { position: relative; height: 6px; border-radius: 3px; background: var(--panel-3); }
i { position: absolute; inset: 0 auto 0 0; border-radius: 3px; background: var(--accent); transition: width 0.24s ease-out; }
i.ok { background: var(--ok-edge); }
i.warn { background: var(--warn-edge); }
i.err { background: var(--err-fill); }
u { position: absolute; top: -3px; bottom: -3px; width: 2px; margin-left: -1px; border-radius: 1px; background: var(--ink); box-shadow: 0 0 0 2px var(--panel); }
</style>
