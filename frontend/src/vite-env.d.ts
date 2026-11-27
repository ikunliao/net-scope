/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_NETSCOPE_API_BASE_URL?: string
  readonly VITE_NETSCOPE_WS_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
