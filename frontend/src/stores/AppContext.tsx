import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { deviceService, trafficService } from '../services'
import type { Device, Flow } from '../types'

type Theme = 'dark' | 'light'
interface AppState {
  theme: Theme
  toggleTheme: () => void
  devices: Device[]
  toggleCapture: (id: string) => Promise<void>
  renameDevice: (id: string, name: string) => Promise<void>
  flows: Flow[]
  clearFlows: () => Promise<void>
  removeFlows: (ids: string[]) => Promise<void>
  live: boolean
  setLive: (value: boolean) => void
  capturing: boolean
  setCapturing: (value: boolean) => Promise<void>
  toast: string | null
  notify: (message: string) => void
}

const AppContext = createContext<AppState | null>(null)

export function AppProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>('dark')
  const [devices, setDevices] = useState<Device[]>([])
  const [flows, setFlows] = useState<Flow[]>([])
  const [live, setLive] = useState(true)
  const [capturing, setCapturing] = useState(true)
  const [toast, setToast] = useState<string | null>(null)
  const nextFlowIndex = useRef(104)

  useEffect(() => { document.documentElement.dataset.theme = theme }, [theme])
  useEffect(() => {
    void Promise.all([deviceService.getDevices(), trafficService.getFlows()]).then(([nextDevices, nextFlows]) => {
      setDevices(nextDevices)
      setFlows(nextFlows)
    })
  }, [])
  useEffect(() => {
    if (!live || !capturing) return
    const timer = window.setInterval(() => {
      void trafficService.getNextMockFlow(nextFlowIndex.current++).then(flow => {
        setFlows(current => [flow, ...current].slice(0, 120))
      })
    }, 4600)
    return () => window.clearInterval(timer)
  }, [live, capturing])

  const notify = (message: string) => {
    setToast(message)
    window.setTimeout(() => setToast(null), 2600)
  }
  const value = useMemo<AppState>(() => ({
    theme, toggleTheme: () => setTheme(value => value === 'dark' ? 'light' : 'dark'),
    devices,
    toggleCapture: async id => {
      const device = devices.find(item => item.id === id)
      if (!device) return
      try {
        const updated = await deviceService.setDeviceCapture(device, !device.capturing)
        setDevices(items => items.map(item => item.id === id ? updated : item))
      } catch (error) { notify(error instanceof Error ? error.message : '设备抓包状态更新失败') }
    },
    renameDevice: async (id, name) => {
      const device = devices.find(item => item.id === id)
      if (!device) return
      const updated = await deviceService.updateDeviceName(device, name)
      setDevices(items => items.map(item => item.id === id ? updated : item))
    },
    flows,
    clearFlows: async () => { const result = await trafficService.clearFlows(); setFlows([]); notify(result.message) },
    removeFlows: async ids => { const result = await trafficService.deleteFlows(ids); setFlows(items => items.filter(item => !ids.includes(item.id))); notify(result.message) },
    live, setLive, capturing,
    setCapturing: async enabled => { const result = await trafficService.setGlobalCapture(enabled); setCapturing(enabled); notify(result.message) },
    toast, notify,
  }), [theme, devices, flows, live, capturing, toast])

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>
}

// Context provider and its consumer hook intentionally share this module.
// eslint-disable-next-line react-refresh/only-export-components
export function useApp() {
  const state = useContext(AppContext)
  if (!state) throw new Error('useApp must be used inside AppProvider')
  return state
}
