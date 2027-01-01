import { onScopeDispose, ref, shallowRef, toValue, watch, type MaybeRefOrGetter, type Ref, type ShallowRef } from 'vue'

interface Shared {
  data: ShallowRef<unknown>
  error: Ref<string>
  users: number
  timer: number
  load: () => Promise<void>
}
const shared = new Map<string, Shared>()

async function read(url: string) {
  const res = await fetch(url)
  const body = await res.json().catch(() => null)
  if (!res.ok) throw new Error(body?.error || `The server answered ${res.status}.`)
  return body
}

function open(url: string, every: number): Shared {
  const had = shared.get(url)
  if (had) return had
  const entry: Shared = {
    data: shallowRef(null), error: ref(''), users: 0, timer: 0,
    async load() {
      try {
        entry.data.value = await read(url)
        entry.error.value = ''
      } catch (e) {
        entry.error.value = e instanceof TypeError ? 'The server could not be reached.' : (e as Error).message
      }
    },
  }
  shared.set(url, entry)
  entry.load()
  entry.timer = window.setInterval(() => { if (!document.hidden) entry.load() }, every)
  return entry
}

/**
 * Reads an address and keeps it fresh while something on screen uses it. Parts
 * that use the same address share one request, and the last good answer stays
 * up while a new one loads or fails.
 */
export function useLoad<T>(url: MaybeRefOrGetter<string>, every = 20_000) {
  const data = shallowRef<T | null>(null)
  const error = ref('')
  let current: Shared | null = null, name = '', stop = () => {}
  const drop = () => {
    stop()
    if (current && --current.users === 0) {
      clearInterval(current.timer)
      shared.delete(name)
    }
    current = null
  }
  watch(() => toValue(url), (next) => {
    drop()
    data.value = null
    error.value = ''
    if (!next) return
    name = next
    const entry = (current = open(next, every))
    entry.users++
    stop = watch([entry.data, entry.error], () => {
      data.value = entry.data.value as T | null
      error.value = entry.error.value
    }, { immediate: true })
  }, { immediate: true })
  onScopeDispose(drop)
  return { data, error, reload: () => current?.load() }
}
