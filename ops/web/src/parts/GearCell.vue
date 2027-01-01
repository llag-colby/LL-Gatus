<script setup lang="ts">
import { computed } from 'vue'
import { PhShieldCheck, PhShieldWarning, PhWifiHigh, PhWifiX } from '@phosphor-icons/vue'
import { sinceText } from '../lib/format'
import { now } from '../lib/live'
import type { Check } from '../lib/types'

// The gateway and the access points, for the sites that have them watched.
const props = defineProps<{ firewall?: Check; wifi?: Check }>()

const bad = (c?: Check) => !!c && c.state !== 'ok' && c.state !== 'off' && c.state !== 'none'
const tell = (what: string, c: Check, fine: string) =>
  bad(c) ? `${what}: ${c.reason || 'in trouble'}${c.since ? `, for ${sinceText(c, now.value)}` : ''}` : `${what}: ${fine}`
const aps = computed(() => {
  const n = props.wifi?.counts ?? {}, total = n.apsCountedTotal ?? n.apsTotal ?? 0
  return { total, off: total - (n.apsCountedOnline ?? n.apsOnline ?? total) }
})
</script>

<template>
  <span class="gear">
    <span v-if="firewall" v-note="tell('Firewall', firewall, 'online')" :class="firewall.state">
      <component :is="bad(firewall) ? PhShieldWarning : PhShieldCheck" :size="16" /><template v-if="bad(firewall)">{{ firewall.state === 'down' ? 'Down' : 'Look' }}</template>
    </span>
    <span v-if="wifi" v-note="tell('Wi-Fi', wifi, `${aps.total} access points online`)" :class="wifi.state">
      <component :is="bad(wifi) ? PhWifiX : PhWifiHigh" :size="16" />{{ wifi.state === 'down' ? 'Down' : aps.off > 0 ? `${aps.off} off` : aps.total || '' }}
    </span>
  </span>
</template>

<style scoped>
.gear { display: flex; gap: 4px; margin: 0 -6px; white-space: nowrap; font-variant-numeric: tabular-nums; }
.gear > span { display: inline-flex; align-items: center; gap: 5px; height: 26px; padding: 0 6px; border-radius: 7px; }
.ok svg { color: var(--ok-edge); }
.down { background: var(--err-soft); color: var(--err); font-weight: 500; }
.warn { background: var(--warn-soft); color: var(--warn); font-weight: 500; }
.stale { background: var(--info-soft); color: var(--ink-2); }
</style>
