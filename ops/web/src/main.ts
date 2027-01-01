import '@fontsource-variable/roboto/wght.css'
import './style.css'
import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import { startLive } from './lib/live'
import { vNote } from './lib/note'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: () => import('./pages/Now.vue'), meta: { title: 'Now' } },
    { path: '/sites', component: () => import('./pages/Sites.vue'), meta: { title: 'Sites' } },
    { path: '/sites/:slug', component: () => import('./pages/SiteDetail.vue'), meta: { title: 'Site' } },
    { path: '/security/:tab(threats|computers|vulnerabilities)?', component: () => import('./pages/Security.vue'), meta: { title: 'Security' } },
    { path: '/desk', component: () => import('./pages/DeskPage.vue'), meta: { title: 'Service desk' } },
    { path: '/servers', component: () => import('./pages/Servers.vue'), meta: { title: 'Servers and apps' } },
    { path: '/report', component: () => import('./pages/ReportPage.vue'), meta: { title: 'Report' } },
    { path: '/wall/:screen(overview|security|desk)?', component: () => import('./pages/Wall.vue'), meta: { title: 'Wall', bare: true } },
    { path: '/:rest(.*)*', component: () => import('./pages/Missing.vue'), meta: { title: 'Not found' } },
  ],
})
router.afterEach((to) => { document.title = `${to.meta.title}, Long-Lewis Ops` })

startLive()
createApp(App).directive('note', vNote).use(router).mount('#app')
