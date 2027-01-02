import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

/** The width an element really has, so charts are drawn in real pixels and stay sharp. */
export function useWidth(el: Ref<HTMLElement | null>, first = 600) {
  const width = ref(first)
  const watcher = new ResizeObserver(([entry]) => { width.value = Math.max(40, Math.floor(entry.contentRect.width)) })
  onMounted(() => { if (el.value) { width.value = Math.max(40, el.value.clientWidth); watcher.observe(el.value) } })
  onBeforeUnmount(() => watcher.disconnect())
  return width
}

/** How many columns suit n boxes: as many as fit, but fewer when that saves a
    last row that is mostly holes. */
export function bestColumns(n: number, width: number, least: number, gap: number) {
  const most = Math.max(1, Math.min(n || 1, Math.floor((width + gap) / (least + gap))))
  const cost = (c: number) => ((c - (n % c)) % c) / Math.max(1, n) + (most - c) / most
  let best = most
  for (let c = most; c >= 1; c--) if (cost(c) < cost(best)) best = c
  return best
}
