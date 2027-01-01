import { ref } from 'vue'

const root = document.documentElement
export const theme = ref(root.dataset.theme === 'dark' ? 'dark' : 'light')

export function setTheme(next: 'light' | 'dark', keep = true) {
  theme.value = next
  root.dataset.theme = next
  if (!keep) return
  try { localStorage.setItem('ops-theme', next) } catch { /* private window: it lasts until the tab closes */ }
}

// Paper is white, whatever the screen is.
let screen = theme.value
addEventListener('beforeprint', () => { screen = theme.value; root.dataset.theme = 'light' })
addEventListener('afterprint', () => { root.dataset.theme = screen })

// Until someone chooses, follow the computer.
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', (e) => {
  try { if (localStorage.getItem('ops-theme')) return } catch { return }
  setTheme(e.matches ? 'dark' : 'light', false)
})
