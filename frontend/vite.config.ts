import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig(({ mode }) => {
  const environment = loadEnv(mode, process.cwd(), '')
  const backendTarget = environment.NETSCOPE_BACKEND_TARGET?.trim()

  return {
    plugins: [react(), tailwindcss()],
    server: {
      host: '0.0.0.0',
      port: 5173,
      proxy: backendTarget ? {
        '/api': {
          target: backendTarget,
          changeOrigin: true,
          ws: true,
        },
      } : undefined,
    },
  }
})
