import { createRouter, createWebHistory } from 'vue-router'
import store from '../store'
import Login from '../views/Login.vue'
import Layout from '../views/Layout.vue'
import Dashboard from '../views/Dashboard.vue'
import Employees from '../views/Employees.vue'
import SyncLogs from '../views/SyncLogs.vue'

const router = createRouter({
  history: createWebHistory('/hrms/'),
  routes: [
    { path: '/login', name: 'login', component: Login, meta: { public: true } },
    {
      path: '/',
      component: Layout,
      redirect: '/dashboard',
      children: [
        { path: 'dashboard', name: 'dashboard', component: Dashboard, meta: { title: '概览' } },
        { path: 'employees', name: 'employees', component: Employees, meta: { title: '人员管理' } },
        { path: 'sync-logs', name: 'sync-logs', component: SyncLogs, meta: { title: 'LDAP 同步' } }
      ]
    }
  ]
})

router.beforeEach((to, from, next) => {
  if (to.meta.public || store.getters.isAuthenticated) {
    next()
  } else {
    next({ path: '/login', query: { redirect: to.fullPath } })
  }
})

export default router
