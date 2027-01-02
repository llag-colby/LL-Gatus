<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { PhBugBeetle } from '@phosphor-icons/vue'
import { now } from '../lib/live'
import { firewallBox, linkBox, modemBoxes, networkBox, otherBoxes, phoneBox, type Box } from '../lib/boxes'
import type { Site } from '../lib/types'
import Block from './Block.vue'

// A site as one box in its own color, and in it a box for everything it needs
// to work. Each kind is always in the same place, so a wall of these is read by
// position: internet on top, then firewall, network, phones.
const props = defineProps<{ site: Site; host?: boolean; bare?: boolean }>()
const router = useRouter()
const rows = computed<Box[][]>(() => {
  const s = props.site, t = now.value
  const rest = [firewallBox(s, t), networkBox(s, t), s.phones ? phoneBox(s.phones, t) : { key: `${s.slug}-ph`, label: 'Phones', value: 'None', state: 'unset' as const, note: `No phones are watched at ${s.name}` }]
  return [s.links.map((l) => linkBox(l, t)), modemBoxes(s, t), props.bare ? rest.filter((b) => b.state !== 'unset') : rest, otherBoxes(s, t)].filter((r) => r.length)
})
const word = computed(() => ({ down: 'Offline', warn: '', stale: '', off: 'Paused', none: '', ok: '' })[props.site.state])
const go = () => { if (!props.bare) router.push(`/sites/${props.site.slug}`) }
</script>

<template>
  <section class="tile fill deep" :class="[site.state, { bare }]" @click="go">
    <header><RouterLink :to="`/sites/${site.slug}`" class="cut" @click.stop>{{ site.name }}</RouterLink>
      <span v-if="site.machines?.act" v-note="`${site.machines.act} with a threat to act on`" class="bug"><PhBugBeetle size="1em" weight="fill" />{{ site.machines.act }}</span><i>{{ word }}</i></header>
    <div v-for="(r, i) in rows" :key="i" class="row"><Block v-for="b in r" :key="b.key" :box="b" :site="site.name" :host="host && i === 0" /></div>
  </section>
</template>

<style scoped>
.tile { display: flex; flex-direction: column; gap: 0.3em; padding: 0.3em; border-radius: 0.8em; min-width: 0; box-shadow: var(--shadow-rest); cursor: pointer; transition: transform 0.1s; }
.tile.bare { cursor: inherit; }
.tile:not(.bare):hover { transform: translateY(-1px); box-shadow: var(--shadow-menu); }
header { display: flex; align-items: center; gap: 0.5em; padding: 0.2em 0.45em 0.1em; font-weight: 600; font-size: 1.14em; line-height: 1.4; white-space: nowrap; }
header i { font-style: normal; margin-left: auto; }
.bug { display: inline-flex; align-items: center; gap: 0.2em; font-size: 0.86em; padding: 0 0.5em; border-radius: 1em; background: var(--panel); color: var(--err); }
.row { flex: 1 1 auto; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 0.3em; }
</style>
