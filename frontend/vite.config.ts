import { defineConfig } from 'vite'

// 本机开发/浏览器回归把 /api 代理到 18081 的 api；生产由 nginx 代理，不经过 Vite。
export default defineConfig({
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:18081', changeOrigin: false },
    },
  },
})
