import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'

/** A filter that lives in the address, so a filtered list can be sent as a link. */
export function useQuery(key: string, first = '') {
  const route = useRoute(), router = useRouter()
  return computed<string>({
    get: () => (typeof route.query[key] === 'string' ? (route.query[key] as string) : first),
    set: (v) => {
      const q = { ...route.query }
      if (v === first) delete q[key]
      else q[key] = v
      router.replace({ path: route.path, query: q })
    },
  })
}
