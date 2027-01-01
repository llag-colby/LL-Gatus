import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'

// What the side panel shows lives in the address, so a link to a computer can
// be sent to someone and the back button closes it.

const kinds = ['machine', 'threat', 'app', 'cve'] as const
export type PanelKind = (typeof kinds)[number]

export function usePanel() {
  const route = useRoute(), router = useRouter()
  const without = () => {
    const q: LocationQueryRaw = { ...route.query }
    for (const k of kinds) delete q[k]
    return q
  }
  const to = (kind: PanelKind, name: string) => ({ path: route.path, query: { ...without(), [kind]: name } })
  return {
    to,
    open: (kind: PanelKind, name: string) => router.push(to(kind, name)),
    close: () => router.push({ path: route.path, query: without() }),
    current: () => {
      for (const k of kinds) {
        const v = route.query[k]
        if (typeof v === 'string' && v) return { kind: k, name: v }
      }
      return null
    },
  }
}
