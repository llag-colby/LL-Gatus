<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import { PhArrowElbowDownLeft, PhBug, PhBuildings, PhDesktop, PhFile, PhMagnifyingGlass, PhPackage, PhTicket } from '@phosphor-icons/vue'
import { state } from '../lib/live'
import { useLoad } from '../lib/load'
import { userName } from '../lib/format'
import type { Desk, Machine, Security } from '../lib/types'

const emit = defineEmits<{ close: [] }>()
const router = useRouter()
const machines = useLoad<Machine[]>('/api/security/machines', 60_000)
const security = useLoad<Security>('/api/security')
const desk = useLoad<Desk>('/api/desk')

const text = ref(''), at = ref(0)
const field = ref<HTMLInputElement | null>(null), list = ref<HTMLElement | null>(null)
const before = document.activeElement as HTMLElement | null
onMounted(() => field.value?.focus())

interface Hit { icon: unknown; title: string; hint: string; to?: RouteLocationRaw; href?: string; mono?: boolean; find: string }
const pages: Hit[] = [
  ['Now', '/'], ['Sites', '/sites'], ['Security', '/security'], ['Threats', '/security/threats'], ['Computers', '/security/computers'], ['Vulnerabilities', '/security/vulnerabilities'],
  ['Service desk', '/desk'], ['Servers and apps', '/servers'], ['Report', '/report'], ['TV wall', '/wall'],
].map(([title, to]) => ({ icon: PhFile, title, hint: 'Page', to, find: title }))

const names = computed(() => Object.fromEntries((state.value?.sites ?? []).map((s) => [s.slug, s.name])))
const groups = computed<[string, Hit[]][]>(() => [
  ['Sites', (state.value?.sites ?? []).map((s) => ({ icon: PhBuildings, title: s.name, hint: s.links.map((l) => l.host).filter(Boolean).join('  '), to: `/sites/${s.slug}`, find: `${s.name} ${s.links.map((l) => `${l.isp} ${l.host}`).join(' ')}` }))],
  ['Pages', pages],
  ['Computers', (machines.data.value ?? []).map((m) => ({ icon: PhDesktop, title: m.name, mono: true, hint: [userName(m.user), names.value[m.site ?? '']].filter(Boolean).join(', '), to: { path: '/security/computers', query: { machine: m.name } }, find: `${m.name} ${m.user} ${m.localIp} ${m.serial}` }))],
  ['Tickets', (desk.data.value?.projects ?? []).flatMap((p) => p.tickets).map((t) => ({ icon: PhTicket, title: `${t.key}  ${t.summary}`, hint: t.assignee || 'Nobody', href: `${desk.data.value?.summary.baseUrl}/browse/${t.key}`, find: `${t.key} ${t.summary} ${t.assignee}` }))],
  ['Software', (security.data.value?.vulns?.apps ?? []).map((a) => ({ icon: PhPackage, title: a.name, hint: `${a.cves.length} known vulnerabilities`, to: { path: '/security/vulnerabilities', query: { app: a.name } }, find: `${a.name} ${a.vendor}` }))],
  ['Vulnerabilities', (security.data.value?.vulns?.list ?? []).map((c) => ({ icon: PhBug, title: c.id, hint: c.app, to: { path: '/security/vulnerabilities', query: { cve: c.id } }, find: c.id }))],
])
const shown = computed<[string, Hit[]][]>(() => {
  const words = text.value.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return groups.value.slice(0, 2)
  return groups.value.map(([name, hits]): [string, Hit[]] => [name, hits.filter((h) => { const f = h.find.toLowerCase(); return words.every((w) => f.includes(w)) }).slice(0, 6)]).filter(([, h]) => h.length)
})
const flat = computed(() => shown.value.flatMap(([, h]) => h))
watch(text, () => { at.value = 0 })

function go(h?: Hit) {
  if (!h) return
  emit('close')
  if (h.href) window.open(h.href, '_blank', 'noopener')
  else if (h.to) router.push(h.to)
}
async function keys(e: KeyboardEvent) {
  if (e.key === 'ArrowDown') at.value = Math.min(flat.value.length - 1, at.value + 1)
  else if (e.key === 'ArrowUp') at.value = Math.max(0, at.value - 1)
  else if (e.key === 'Enter') return go(flat.value[at.value])
  else if (e.key === 'Escape') { emit('close'); before?.focus?.(); return }
  else return
  e.preventDefault()
  await nextTick()
  list.value?.querySelector('.on')?.scrollIntoView({ block: 'nearest' })
}
</script>

<template>
  <div class="veil" @pointerdown.self="emit('close')">
    <div class="box" role="dialog" aria-modal="true" aria-label="Search" @keydown="keys">
      <label><PhMagnifyingGlass :size="18" /><input ref="field" v-model="text" placeholder="A site, an address, a computer, a person, a ticket" spellcheck="false" autocomplete="off" aria-label="Search for" /></label>
      <div ref="list" class="list">
        <template v-for="[name, hits] in shown" :key="name">
          <h3>{{ name }}</h3>
          <button v-for="h in hits" :key="h.title" :class="{ on: flat[at] === h }" tabindex="-1" @pointermove="at = flat.indexOf(h)" @click="go(h)">
            <component :is="h.icon" :size="16" /><span class="cut" :class="{ mono: h.mono }">{{ h.title }}</span><span class="hint cut">{{ h.hint }}</span>
            <PhArrowElbowDownLeft v-if="flat[at] === h" :size="14" />
          </button>
        </template>
        <p v-if="!flat.length">Nothing matches "{{ text }}".</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.veil { position: fixed; inset: 0; z-index: 40; background: rgba(20, 28, 48, 0.28); display: flex; justify-content: center; align-items: flex-start; padding: 9vh 12px 12px; animation: in 0.14s; }
@keyframes in { from { opacity: 0; } }
.box { width: 620px; max-width: 100%; background: var(--panel); border-radius: 14px; box-shadow: var(--shadow-modal); overflow: hidden; }
label { display: flex; align-items: center; gap: 10px; padding: 0 16px; height: 48px; border-bottom: 1px solid var(--line); color: var(--ink-3); }
input { flex: 1; border: 0; outline: 0; background: none; font-size: 15px; min-width: 0; }
input::placeholder { color: var(--ink-3); opacity: 1; }
.list { max-height: min(60vh, 520px); overflow-y: auto; padding: 4px 6px 8px; }
h3 { font-size: 11px; font-weight: 500; color: var(--ink-3); padding: 8px 10px 3px; }
.list button { display: flex; align-items: center; gap: 10px; width: 100%; height: 32px; padding: 0 10px; border-radius: 8px; color: var(--ink); }
.list button svg { color: var(--ink-3); }
.list button.on { background: var(--panel-3); }
.hint { margin-left: auto; font-size: 12px; color: var(--ink-3); max-width: 46%; }
.list p { padding: 22px 12px; color: var(--ink-3); text-align: center; }
</style>
