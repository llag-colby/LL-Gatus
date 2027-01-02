<template>
  <div>
    <!-- head -->
    <div class="flex flex-wrap items-start justify-between gap-3 mb-3">
      <div>
        <h2 class="text-lg font-bold tracking-tight text-gray-900 dark:text-gray-100">Ping targets</h2>
        <p class="text-xs text-gray-500 dark:text-gray-400 mt-0.5 max-w-prose leading-relaxed">
          Change, add or remove the addresses this wall pings. An address change applies on the
          next check. A new or removed row appears on the wall within a few seconds. Everything
          here is kept in /data, so it survives update.sh.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <div class="inline-flex rounded-lg border border-gray-200 dark:border-gray-700 p-0.5 text-xs font-semibold">
          <button v-for="v in VIEWS" :key="v.id" type="button" @click="view = v.id"
            class="px-2.5 py-1 rounded-md transition-colors"
            :class="view === v.id
              ? 'bg-gray-900 text-white dark:bg-gray-100 dark:text-gray-900'
              : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-100'">
            {{ v.label }}
          </button>
        </div>
        <span class="text-[11px] font-bold px-2 py-0.5 rounded-full"
          :class="canEdit
            ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
            : 'bg-gray-100 text-gray-500 dark:bg-gray-800 dark:text-gray-400'">
          {{ canEdit ? 'editing on' : (editingEnabled ? 'token needed' : 'editing off') }}
        </span>
      </div>
    </div>

    <!-- token -->
    <div v-if="editingEnabled && !token"
      class="mb-4 rounded-xl border border-amber-300 bg-amber-50 dark:border-amber-700/60 dark:bg-amber-950/30 p-3">
      <div class="flex items-center gap-2 text-sm font-semibold text-amber-900 dark:text-amber-200">
        <KeyRound class="h-4 w-4" />Paste the edit token once and this browser keeps it
      </div>
      <form class="mt-2 flex flex-wrap gap-2" @submit.prevent="holdToken">
        <input v-model="tokenInput" type="password" autocomplete="off" spellcheck="false"
          placeholder="edit token" :class="INPUT" class="font-mono flex-1 min-w-[14rem]" />
        <button type="submit" :class="BTN_PRIMARY" :disabled="!tokenInput.trim()">Save token</button>
      </form>
      <p class="mt-1.5 text-[11px] text-amber-800/80 dark:text-amber-300/80">
        On the box: <code class="font-mono">cat data/edit_token</code>
      </p>
    </div>
    <p v-else-if="!editingEnabled"
      class="mb-4 text-xs text-gray-500 dark:text-gray-400">
      The server has no edit token, so it refuses every change. Unset means off, not open.
    </p>

    <!-- add -->
    <form v-if="canEdit" @submit.prevent="submitAdd()"
      class="mb-4 rounded-xl border border-gray-200 dark:border-gray-700 bg-gray-50/70 dark:bg-gray-800/40 p-3">
      <div class="text-[11px] font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400 mb-2">
        Add a ping
      </div>
      <div class="grid gap-2 sm:grid-cols-[1.2fr_1.2fr_1fr_auto]">
        <input v-model="addForm.name" list="ping-cards" placeholder="Card (site), e.g. Decatur GMC"
          :class="INPUT" />
        <input v-model="addForm.group" list="ping-rows" placeholder="Row, e.g. WAN 2 (Comcast)"
          :class="INPUT" />
        <input ref="hostInput" v-model="addForm.host" placeholder="IP or hostname" :class="INPUT" class="font-mono"
          spellcheck="false" autocomplete="off" />
        <button type="submit" :class="BTN_PRIMARY" :disabled="adding || !addReady">
          <Plus class="h-3.5 w-3.5" />Add
        </button>
      </div>
      <p v-if="addForm.name.trim() && !cardNames.includes(addForm.name.trim())"
        class="mt-1.5 text-[11px] text-gray-500 dark:text-gray-400">
        No card called "{{ addForm.name.trim() }}" yet, so this creates a new one.
      </p>
      <datalist id="ping-cards"><option v-for="c in cardNames" :key="c" :value="c" /></datalist>
      <datalist id="ping-rows"><option v-for="r in rowNames" :key="r" :value="r" /></datalist>
    </form>

    <!-- filter -->
    <div class="mb-3 flex items-center gap-2">
      <div class="relative flex-1">
        <Search class="h-3.5 w-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-400 dark:text-gray-500" />
        <input v-model="filter" placeholder="Filter by site, row or address" :class="INPUT" class="w-full pl-8" />
      </div>
      <span class="text-xs text-gray-500 dark:text-gray-400 whitespace-nowrap tabular-nums">
        {{ shownCount }} {{ view === 'icmp' ? 'pings' : 'checks' }}
      </span>
    </div>

    <p v-if="!loaded" class="py-6 text-sm text-gray-500 dark:text-gray-400">Loading targets...</p>
    <p v-else-if="!cards.length" class="py-6 text-sm text-gray-500 dark:text-gray-400">
      {{ filter ? 'Nothing matches that.' : 'No checks of this kind.' }}
    </p>

    <!-- cards -->
    <div class="grid gap-3 xl:grid-cols-2">
      <section v-for="card in cards" :key="card.name"
        class="rounded-xl border border-gray-200 dark:border-gray-700 bg-white dark:bg-gray-900/60 overflow-hidden">
        <header class="flex items-center gap-2 px-3 py-2 border-b border-gray-100 dark:border-gray-800">
          <span class="font-semibold text-sm text-gray-900 dark:text-gray-100 truncate">{{ card.name }}</span>
          <span class="text-[11px] text-gray-400 dark:text-gray-500 tabular-nums">{{ card.rows.length }}</span>
          <button v-if="canEdit" type="button" @click="toggleRowForm(card.name)"
            class="ml-auto inline-flex items-center gap-1 text-[11px] font-semibold text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-100">
            <Plus class="h-3 w-3" />Row
          </button>
        </header>

        <ul class="divide-y divide-gray-100 dark:divide-gray-800">
          <li v-for="row in card.rows" :key="row.key" class="px-3 py-2"
            :class="pendingKeys.has(row.key) ? 'opacity-50' : ''">
            <div class="flex items-center gap-2">
              <span class="h-2 w-2 rounded-full shrink-0" :class="dotClass(row.key)"
                :title="dotTitle(row.key)" aria-hidden="true"></span>
              <span class="text-xs font-medium text-gray-700 dark:text-gray-300 w-40 shrink-0 truncate" :title="row.group">
                {{ row.group || '(no row name)' }}
              </span>
              <template v-if="row.editable">
                <input v-model="drafts[row.key]" :disabled="!canEdit || busy.has(row.key)"
                  @keydown.enter.prevent="save(row)" @keydown.esc="drafts[row.key] = shown(row)"
                  spellcheck="false" autocomplete="off"
                  :class="[INPUT, isDirty(row) ? 'ring-1 ring-amber-400 border-amber-400 dark:border-amber-500' : '']"
                  class="font-mono flex-1 min-w-0" />
              </template>
              <span v-else class="flex-1 text-xs italic text-gray-400 dark:text-gray-500">address hidden</span>

              <button v-if="isDirty(row)" type="button" :class="BTN_PRIMARY" class="!py-1"
                :disabled="busy.has(row.key)" @click="save(row)">Save</button>
              <button v-else-if="row.overridden && row.source !== 'dashboard'" type="button" :class="BTN"
                :disabled="!canEdit || busy.has(row.key)" @click="reset(row)"
                :title="`Back to ${row.configured}`">
                <RotateCcw class="h-3 w-3" />
              </button>
              <button v-if="canEdit" type="button" :disabled="busy.has(row.key)" @click="askRemove(row)"
                :class="confirmKey === row.key ? BTN_DANGER_ARMED : BTN"
                :title="confirmKey === row.key ? 'Click again to remove' : 'Remove this row'">
                <Trash2 class="h-3 w-3" /><span v-if="confirmKey === row.key">Remove?</span>
              </button>
            </div>
            <div v-if="row.overridden || row.source === 'dashboard' || pendingKeys.has(row.key)"
              class="pl-[11.5rem] mt-0.5 text-[11px] text-gray-400 dark:text-gray-500">
              <span v-if="pendingKeys.has(row.key)">removing...</span>
              <span v-else-if="row.source === 'dashboard'">added from the dashboard</span>
              <span v-else>config.yaml has <span class="font-mono line-through">{{ strip(row.configured) }}</span></span>
            </div>
          </li>
          <li v-for="p in pendingAddsFor(card.name)" :key="'p' + p.key" class="px-3 py-2 opacity-60">
            <div class="flex items-center gap-2 text-xs">
              <span class="h-2 w-2 rounded-full bg-gray-300 dark:bg-gray-600 animate-pulse"></span>
              <span class="w-40 font-medium text-gray-700 dark:text-gray-300 truncate">{{ p.group }}</span>
              <span class="font-mono text-gray-500 dark:text-gray-400">{{ strip(p.url) }}</span>
              <span class="ml-auto text-gray-400 dark:text-gray-500">adding...</span>
            </div>
          </li>
        </ul>

        <form v-if="rowFormFor === card.name" @submit.prevent="submitRow(card.name)"
          class="flex gap-2 px-3 py-2 border-t border-gray-100 dark:border-gray-800 bg-gray-50/70 dark:bg-gray-800/40">
          <input v-model="rowForm.group" list="ping-rows" placeholder="Row name" :class="INPUT" class="w-40" />
          <input v-model="rowForm.host" placeholder="IP or hostname" :class="INPUT" class="font-mono flex-1 min-w-0"
            spellcheck="false" autocomplete="off" />
          <button type="submit" :class="BTN_PRIMARY" :disabled="adding || !rowForm.group.trim() || !rowForm.host.trim()">Add</button>
          <button type="button" :class="BTN" @click="rowFormFor = ''">Cancel</button>
        </form>
      </section>
      <!-- brand-new cards still waiting on the reload -->
      <section v-for="name in pendingNewCards" :key="'new' + name"
        class="rounded-xl border border-dashed border-gray-300 dark:border-gray-600 p-3 opacity-70">
        <div class="font-semibold text-sm text-gray-900 dark:text-gray-100">{{ name }}</div>
        <div v-for="p in pendingAddsFor(name)" :key="p.key" class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ p.group }} <span class="font-mono">{{ strip(p.url) }}</span> adding...
        </div>
      </section>
    </div>

    <!-- removed -->
    <div v-if="removed.length" class="mt-5">
      <div class="text-[11px] font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400 mb-2">
        Removed from config.yaml rows ({{ removed.length }})
      </div>
      <ul class="rounded-xl border border-gray-200 dark:border-gray-700 divide-y divide-gray-100 dark:divide-gray-800">
        <li v-for="r in removed" :key="r.key" class="flex items-center gap-2 px-3 py-2 text-xs">
          <span class="font-semibold text-gray-700 dark:text-gray-300">{{ r.name }}</span>
          <span class="text-gray-500 dark:text-gray-400">{{ r.group }}</span>
          <span class="font-mono text-gray-400 dark:text-gray-500">{{ strip(r.url) }}</span>
          <button v-if="canEdit" type="button" :class="BTN" class="ml-auto"
            :disabled="busy.has(r.key)" @click="restore(r)">
            <Undo2 class="h-3 w-3" />{{ busy.has(r.key) ? 'Restoring...' : 'Restore' }}
          </button>
        </li>
      </ul>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive, computed, watch, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { KeyRound, Plus, Search, RotateCcw, Trash2, Undo2 } from 'lucide-vue-next'
import {
  endpointTargets, removedTargets, targetEditingEnabled, targetsLoaded, refreshEndpointTargets,
  editToken, setEditToken, setEndpointTarget, clearEndpointTarget,
  addPingTarget, removePingTarget, restorePingTarget, addToast,
} from '@/store'

const props = defineProps({
  // Latest result per endpoint ({ key, last }), for the status dots. Optional.
  statuses: { type: Array, default: () => [] },
})

const VIEWS = [{ id: 'icmp', label: 'Pings' }, { id: 'all', label: 'All checks' }]
const INPUT = 'text-xs px-2.5 py-1.5 rounded-lg border border-gray-200 bg-white text-gray-900 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-blue-500 dark:border-gray-700 dark:bg-gray-950 dark:text-gray-100 dark:placeholder-gray-500 disabled:opacity-60'
const BTN = 'inline-flex items-center gap-1 text-xs font-semibold px-2 py-1.5 rounded-lg border border-gray-200 text-gray-600 hover:bg-gray-100 hover:text-gray-900 disabled:opacity-40 disabled:cursor-not-allowed dark:border-gray-700 dark:text-gray-300 dark:hover:bg-gray-800 dark:hover:text-gray-100'
const BTN_PRIMARY = 'inline-flex items-center justify-center gap-1 text-xs font-semibold px-3 py-1.5 rounded-lg bg-gray-900 text-white hover:bg-gray-700 disabled:opacity-40 disabled:cursor-not-allowed dark:bg-gray-100 dark:text-gray-900 dark:hover:bg-white'
const BTN_DANGER_ARMED = 'inline-flex items-center gap-1 text-xs font-semibold px-2 py-1.5 rounded-lg border border-red-500 bg-red-600 text-white hover:bg-red-700 dark:border-red-500 dark:bg-red-600'
// Row names already used on the wall, so new rows read the same as old ones.
const COMMON_ROWS = ['WAN 1', 'WAN 2', 'Modem 1', 'Modem 2', 'Gateway', 'Core Switch', 'Controller']

const view = ref('icmp')
const filter = ref('')
const token = editToken
const tokenInput = ref('')
const editingEnabled = targetEditingEnabled
const loaded = targetsLoaded
const canEdit = computed(() => editingEnabled.value && !!token.value)
const removed = computed(() => removedTargets.value || [])

const busy = reactive(new Set())
const drafts = reactive({})
const confirmKey = ref('')
let confirmTimer = null

const holdToken = () => {
  setEditToken(tokenInput.value)
  tokenInput.value = ''
  addToast('Edit token saved in this browser', 'success')
}

// --- display ----------------------------------------------------------------
const strip = (url) => (url || '').replace(/^icmp:\/\//i, '')
const shown = (row) => (row.kind === 'icmp' ? strip(row.effective) : (row.effective || ''))
const isDirty = (row) => row.editable && drafts[row.key] !== undefined && drafts[row.key].trim() !== shown(row)

const all = computed(() => Object.values(endpointTargets.value || {}).filter(Boolean))

// Keep each input's draft in step with the server, except one being edited:
// a draft that still equals what the server last said follows the server.
const seen = {}
watch(all, (list) => {
  for (const row of list) {
    const value = shown(row)
    if (drafts[row.key] === undefined || drafts[row.key] === seen[row.key]) drafts[row.key] = value
    seen[row.key] = value
  }
}, { immediate: true })

const cardNames = computed(() => [...new Set(all.value.map((r) => r.name))].sort((a, b) => a.localeCompare(b)))
const rowNames = computed(() => {
  const used = new Set(COMMON_ROWS)
  for (const r of all.value) if (r.kind === 'icmp' && r.group) used.add(r.group)
  return [...used].sort((a, b) => a.localeCompare(b))
})

const cards = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const groups = new Map()
  for (const row of all.value) {
    if (view.value === 'icmp' && row.kind !== 'icmp') continue
    if (q && !`${row.name} ${row.group} ${row.effective} ${row.configured}`.toLowerCase().includes(q)) continue
    if (!groups.has(row.name)) groups.set(row.name, [])
    groups.get(row.name).push(row)
  }
  return [...groups.entries()]
    .map(([name, rows]) => ({ name, rows: rows.sort((a, b) => (a.group || '').localeCompare(b.group || '', undefined, { numeric: true })) }))
    .sort((a, b) => a.name.localeCompare(b.name))
})
const shownCount = computed(() => cards.value.reduce((n, c) => n + c.rows.length, 0))

const statusByKey = computed(() => {
  const m = {}
  for (const s of props.statuses || []) m[s.key] = s
  return m
})
const dotClass = (key) => {
  const s = statusByKey.value[key]
  if (!s || !s.last) return 'bg-gray-300 dark:bg-gray-600'
  return s.last.success ? 'bg-emerald-500' : 'bg-red-500'
}
const dotTitle = (key) => {
  const s = statusByKey.value[key]
  if (!s || !s.last) return 'no result yet'
  return s.last.success ? 'answering' : (s.err || 'not answering')
}

// --- edits ------------------------------------------------------------------
const save = async (row) => {
  if (!isDirty(row) || busy.has(row.key)) return
  let next = drafts[row.key].trim()
  if (row.kind === 'icmp' && !/^icmp:\/\//i.test(next)) next = `icmp://${next}`
  busy.add(row.key)
  try {
    const result = await setEndpointTarget(row.key, next)
    if (result.ok) {
      addToast(`${row.name} ${row.group}: now ${strip(next)}`, 'success')
      drafts[row.key] = strip(next)
    } else {
      addToast(result.message || 'Could not save that address', 'error')
    }
  } finally {
    busy.delete(row.key)
  }
}

const reset = async (row) => {
  busy.add(row.key)
  try {
    const result = await clearEndpointTarget(row.key)
    if (result.ok) {
      drafts[row.key] = row.kind === 'icmp' ? strip(row.configured) : row.configured
      addToast(`${row.name} ${row.group}: back to config.yaml`, 'success')
    } else {
      addToast(result.message || 'Could not reset that address', 'error')
    }
  } finally {
    busy.delete(row.key)
  }
}

const askRemove = async (row) => {
  if (confirmKey.value !== row.key) {
    confirmKey.value = row.key
    clearTimeout(confirmTimer)
    confirmTimer = setTimeout(() => { confirmKey.value = '' }, 4000)
    return
  }
  confirmKey.value = ''
  busy.add(row.key)
  try {
    const result = await removePingTarget(row.key)
    if (result.ok) {
      pendingKeys.add(row.key)
      addToast(`Removing ${row.name} ${row.group}`, 'success')
      watchReload()
    } else {
      addToast(result.message || 'Could not remove that row', 'error')
    }
  } finally {
    busy.delete(row.key)
  }
}

const restore = async (r) => {
  busy.add(r.key)
  try {
    const result = await restorePingTarget(r.key)
    if (result.ok) {
      addToast(`Restoring ${r.name} ${r.group}`, 'success')
      watchReload()
    } else {
      addToast(result.message || 'Could not restore that row', 'error')
    }
  } finally {
    busy.delete(r.key)
  }
}

// --- adding -----------------------------------------------------------------
// The new dashboard links here from an empty box with the site and the row
// filled in (/pings?card=Cullman&row=Gateway), so only the address is left.
const route = useRoute()
const asked = (key) => String(route.query[key] || '').slice(0, 80)
const addForm = reactive({ name: asked('card'), group: asked('row'), host: '' })
const hostInput = ref(null)
// The form only exists once there is a token, which may be pasted after arriving.
watch(hostInput, (el) => { if (el && addForm.name && addForm.group) el.focus() }, { flush: 'post' })
const rowForm = reactive({ group: '', host: '' })
const rowFormFor = ref('')
const adding = ref(false)
const addReady = computed(() => addForm.name.trim() && addForm.group.trim() && addForm.host.trim())
const pendingAdds = ref([])

const toggleRowForm = (name) => {
  rowFormFor.value = rowFormFor.value === name ? '' : name
  rowForm.group = ''
  rowForm.host = ''
}

const doAdd = async (name, group, host) => {
  adding.value = true
  try {
    const result = await addPingTarget(name.trim(), group.trim(), host.trim())
    if (!result.ok) {
      addToast(result.message || 'Could not add that ping', 'error')
      return false
    }
    pendingAdds.value = [...pendingAdds.value, result.data]
    addToast(`Added ${result.data.name} ${result.data.group}`, 'success')
    watchReload()
    return true
  } finally {
    adding.value = false
  }
}
const submitAdd = async () => {
  if (!addReady.value) return
  if (await doAdd(addForm.name, addForm.group, addForm.host)) {
    addForm.group = ''
    addForm.host = ''
  }
}
const submitRow = async (name) => {
  if (await doAdd(name, rowForm.group, rowForm.host)) toggleRowForm('')
}

const pendingAddsFor = (name) => pendingAdds.value.filter((p) => p.name === name)
const pendingNewCards = computed(() =>
  [...new Set(pendingAdds.value.map((p) => p.name))].filter((n) => !cardNames.value.includes(n)))

// --- reload tracking ----------------------------------------------------------
// Adds and removes land through a server-side config reload a few seconds
// later. Re-read until every pending change shows up, then stop.
const pendingKeys = reactive(new Set())
let reloadTimer = null
let reloadTries = 0
const settle = () => {
  const present = endpointTargets.value || {}
  pendingAdds.value = pendingAdds.value.filter((p) => !present[p.key])
  for (const k of [...pendingKeys]) if (!present[k]) pendingKeys.delete(k)
}
const watchReload = () => {
  reloadTries = 0
  clearInterval(reloadTimer)
  reloadTimer = setInterval(async () => {
    reloadTries++
    await refreshEndpointTargets()
    settle()
    if ((!pendingAdds.value.length && !pendingKeys.size) || reloadTries >= 15) {
      clearInterval(reloadTimer)
      if (reloadTries >= 15 && (pendingAdds.value.length || pendingKeys.size)) {
        addToast('The change is saved but has not shown up yet. Check the server log.', 'error', 6000)
        pendingAdds.value = []
        pendingKeys.clear()
      }
    }
  }, 2000)
}

onUnmounted(() => {
  clearInterval(reloadTimer)
  clearTimeout(confirmTimer)
})
</script>
