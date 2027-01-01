import { reactive, type Directive } from 'vue'

// Hover notes: one yellow note for the whole app. The first comes after
// 0.3 s; moving on to the next thing shows its note at once.

export const note = reactive({ text: '', x: 0, y: 0, below: false })
let timer = 0, warmUntil = 0
const texts = new WeakMap<Element, string>()

/** Puts the note over a point or a box, in window coordinates. */
export function showNote(text: string, r: { left: number; top: number; width: number; bottom: number }) {
  note.below = r.top < 48
  note.x = r.left + r.width / 2
  note.y = note.below ? r.bottom + 6 : r.top - 6
  note.text = text
}
export const hideNote = () => { note.text = '' }

function show(el: Element) {
  const text = texts.get(el)
  if (text) showNote(text, el.getBoundingClientRect())
}
function enter(e: Event) {
  const el = e.currentTarget as Element
  clearTimeout(timer)
  if (Date.now() < warmUntil) show(el)
  else timer = window.setTimeout(() => show(el), 300)
}
function leave() {
  clearTimeout(timer)
  if (note.text) warmUntil = Date.now() + 250
  note.text = ''
}

export const vNote: Directive<HTMLElement | SVGElement, string | undefined> = {
  mounted(el, { value }) {
    texts.set(el, value || '')
    el.addEventListener('pointerenter', enter)
    el.addEventListener('pointerleave', leave)
    el.addEventListener('focus', enter)
    el.addEventListener('blur', leave)
  },
  updated(el, { value }) { texts.set(el, value || '') },
  unmounted: leave,
}
