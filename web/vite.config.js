import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  base: '/hrms/',
  plugins: [vue()],
  server: {
    port: 5175,
    proxy: {
      '/hrms/api': {
        target: 'http://127.0.0.1:8087',
        changeOrigin: true
      }
    }
  },
  build: {
    outDir: 'dist',
    assetsDir: '',          // 产物扁平化，服务器复制到 /opt/hrms/web/
    sourcemap: false
  }
})
