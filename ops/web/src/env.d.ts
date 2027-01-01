import type { vNote } from './lib/note'

declare module 'vue' {
  export interface GlobalDirectives { vNote: typeof vNote }
}
declare module 'vue-router' {
  interface RouteMeta { title?: string; bare?: boolean }
}
export {}
