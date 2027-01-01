import { computed, reactive, ref, shallowRef } from 'vue'
import type { State } from './types'

// The live picture, pushed by the server. One stream per browser tab.

export const state = shallowRef<State | null>(null)
/** The server's clock, so "2 h ago" is right on a screen whose own clock is not. */
export const now = ref(Date.now())

const link = reactive({ heardAt: 0, open: false })
let offset = 0
let source: EventSource | null = null

/** live: fresh. behind: nothing heard for 30 s. down: the checks themselves are not arriving. */
export const connection = computed<'starting' | 'live' | 'behind' | 'down'>(() => {
  if (!state.value) return now.value - started < 8000 ? 'starting' : 'behind'
  if (!link.open && now.value - link.heardAt > 30_000) return 'behind'
  return state.value.engine.ok ? 'live' : 'down'
})
export const heardAt = computed(() => link.heardAt)

const started = Date.now()

function heard(serverNow: number) {
  offset = serverNow - Date.now()
  now.value = serverNow
  link.heardAt = serverNow
  link.open = true
}

function connect() {
  source?.close()
  source = new EventSource('/api/live')
  source.addEventListener('state', (e) => {
    const next = JSON.parse((e as MessageEvent).data) as State
    state.value = next
    heard(next.now)
  })
  source.addEventListener('beat', (e) => heard(JSON.parse((e as MessageEvent).data).now))
  source.onerror = () => {
    link.open = false
    // A browser gives up for good on some errors. Start over when it does.
    if (source?.readyState === EventSource.CLOSED) setTimeout(connect, 5000)
  }
}

export function startLive() {
  connect()
  setInterval(() => {
    now.value = Date.now() + offset
    // A stream that is open but silent is dead: three beats missed.
    if (link.open && now.value - link.heardAt > 35_000) {
      link.open = false
      connect()
    }
  }, 1000)
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && now.value - link.heardAt > 15_000) connect()
  })
}
