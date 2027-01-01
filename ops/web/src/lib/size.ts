import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

/** The width an element really has, so charts are drawn in real pixels and stay sharp. */
export function useWidth(el: Ref<HTMLElement | null>, first = 600) {
  const width = ref(first)
  const watcher = new ResizeObserver(([entry]) => { width.value = Math.max(40, Math.floor(entry.contentRect.width)) })
  onMounted(() => { if (el.value) { width.value = Math.max(40, el.value.clientWidth); watcher.observe(el.value) } })
  onBeforeUnmount(() => watcher.disconnect())
  return width
}
