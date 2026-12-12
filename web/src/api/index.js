import axios from 'axios'

const TOKEN_KEY = 'hrms_token'
const USER_KEY = 'hrms_user'

const http = axios.create({
  baseURL: '/hrms/api/v1',
  timeout: 20000
})

http.interceptors.request.use((config) => {
  const token = localStorage.getItem(TOKEN_KEY)
  if (token) {
    config.headers.Authorization = 'Bearer ' + token
  }
  return config
})

http.interceptors.response.use(
  (resp) => resp.data,
  (err) => {
    const status = err && err.response && err.response.status
    if (status === 401) {
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem(USER_KEY)
      if (window.location.pathname !== '/hrms/login') {
        window.location.assign('/hrms/login')
      }
    }
    return Promise.reject(err)
  }
)

export function msg(err) {
  const data = err && err.response && err.response.data
  return (data && (data.error || data.message)) || (err && err.message) || '请求失败'
}

export const api = {
  health: () => http.get('/health'),
  authStatus: () => http.get('/auth/status'),
  login: (username, password) => http.post('/auth/login', { username, password }),
  logout: () => http.post('/auth/logout'),
  me: () => http.get('/auth/me'),
  dashboard: () => http.get('/dashboard'),
  employees: {
    list: (params) => http.get('/employees', { params: params || {} }),
    get: (id) => http.get('/employees/' + id),
    create: (data) => http.post('/employees', data),
    update: (id, data) => http.put('/employees/' + id, data),
    sync: (id) => http.post('/employees/' + id + '/sync')
  },
  ldap: {
    test: () => http.post('/ldap/test'),
    syncAll: () => http.post('/ldap/sync-all'),
    logs: (params) => http.get('/ldap/logs', { params: params || {} })
  }
}

export { http, TOKEN_KEY, USER_KEY }
