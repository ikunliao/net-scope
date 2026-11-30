import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { deviceService, isApiError, realtimeService, trafficService } from '../services'
import { applyCaptureState, toDeviceViewModel } from '../services/adapters/device'
import { toFlowViewModel } from '../services/adapters/flow'
import type { Device, Flow } from '../types'
import type { ApiRealtimeEvent, ApiSystemStats } from '../types/contracts'
import type { FlowPage, FlowQuery } from '../types/service'
import type { RealtimeConnectionState } from '../services/realtime'

type Theme = 'dark' | 'light'
interface AppState {
  theme: Theme
  toggleTheme: () => void
  devices: Device[]
  toggleCapture: (id: string) => Promise<void>
  renameDevice: (id: string, name: string) => Promise<void>
  flows: Flow[]
  clearFlows: () => Promise<void>
  clearLocalFlows: () => void
  removeFlows: (ids: string[]) => Promise<void>
  refreshFlows: (query: FlowQuery, signal?: AbortSignal) => Promise<FlowPage<Flow>>
  appendFlows: (items: Flow[]) => void
  snapshotRevision: number
  live: boolean
  setLive: (value: boolean) => void
  realtimeState: RealtimeConnectionState
  systemStats: ApiSystemStats | null
  capturing: boolean
  toast: string | null
  notify: (message: string) => void
}

const AppContext = createContext<AppState | null>(null)

export function AppProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>('dark')
  const [devices, setDevices] = useState<Device[]>([])
  const [flows, setFlows] = useState<Flow[]>([])
  const [live, setLive] = useState(true)
  const [snapshotRevision, setSnapshotRevision] = useState(-1)
  const [realtimeState, setRealtimeState] = useState<RealtimeConnectionState>('disconnected')
  const [systemStats, setSystemStats] = useState<ApiSystemStats | null>(null)
  const [toast, setToast] = useState<string | null>(null)
  const liveRef = useRef(true)
  const activeFlowQueryRef = useRef<FlowQuery>({ limit: 50 })
  const flowSyncGenerationRef = useRef(0)
  const flowSyncingRef = useRef(false)
  const bufferedFlowsRef = useRef(new Map<string, Flow>())
  const deviceSyncGenerationRef = useRef(0)
  const notify = useCallback((message: string) => {
    setToast(message)
    window.setTimeout(() => setToast(null), 2600)
  }, [])
  const appendFlows = useCallback((items: Flow[]) => setFlows(current => [...current, ...items.filter(item => !current.some(existing => existing.id === item.id))]), [])
  const requestFlowSnapshot = useCallback(() => {
    flowSyncGenerationRef.current++
    flowSyncingRef.current = true
    setSnapshotRevision(value => value + 1)
  }, [])
  const refreshDevices = useCallback(async (signal?: AbortSignal) => {
    const generation = ++deviceSyncGenerationRef.current
    try {
      const items = await deviceService.getDevices(signal)
      if (generation === deviceSyncGenerationRef.current) setDevices(items)
    } catch (error) {
      const cancelled = signal?.aborted || (isApiError(error) && error.kind === 'aborted')
      if (generation === deviceSyncGenerationRef.current && !cancelled) {
        notify(error instanceof Error ? error.message : '设备列表加载失败')
      }
    }
  }, [notify])
  const refreshFlows = useCallback(async (query: FlowQuery, signal?: AbortSignal) => {
    activeFlowQueryRef.current = query
    const generation = ++flowSyncGenerationRef.current
    flowSyncingRef.current = true
    try {
      const page = await trafficService.listFlows(query, signal)
      if (generation !== flowSyncGenerationRef.current) return page

      const buffered = [...bufferedFlowsRef.current.values()]
      bufferedFlowsRef.current.clear()
      flowSyncingRef.current = false
      setFlows(mergeSnapshotAndRealtime(page.items, buffered, query))
      return page
    } catch (error) {
      if (generation === flowSyncGenerationRef.current) {
        flowSyncingRef.current = false
        const buffered = [...bufferedFlowsRef.current.values()]
        bufferedFlowsRef.current.clear()
        setFlows(current => mergeRealtimeFlows(current, buffered, query))
      }
      throw error
    }
  }, [])
  const handleRealtimeEvent = useCallback((event: ApiRealtimeEvent) => {
    switch (event.type) {
      case 'flow.created': {
        if (!liveRef.current) return
        const flow = toFlowViewModel(event.payload)
        if (flowSyncingRef.current) {
          bufferedFlowsRef.current.set(flow.id, flow)
          while (bufferedFlowsRef.current.size > 512) {
            const oldest = bufferedFlowsRef.current.keys().next().value
            if (oldest === undefined) break
            bufferedFlowsRef.current.delete(oldest)
          }
          return
        }
        const query = activeFlowQueryRef.current
        if (matchesFlowQuery(flow, query)) setFlows(current => upsertRealtimeFlow(current, flow, query.limit ?? 50))
        return
      }
      case 'device.updated': {
        const device = toDeviceViewModel(event.payload)
        setDevices(current => current.some(item => item.mac.toUpperCase() === device.mac.toUpperCase())
          ? current.map(item => item.mac.toUpperCase() === device.mac.toUpperCase() ? device : item)
          : [device, ...current])
        return
      }
      case 'capture.state_changed':
        setDevices(current => current.map(device => device.mac.toUpperCase() === event.payload.mac.toUpperCase() ? applyCaptureState(device, event.payload) : device))
        return
      case 'system.stats':
        setSystemStats(event.payload)
    }
  }, [])
  const setLiveMode = useCallback((value: boolean) => {
    liveRef.current = value
    setLive(value)
    if (value) {
      requestFlowSnapshot()
    } else {
      flowSyncGenerationRef.current++
      flowSyncingRef.current = false
      bufferedFlowsRef.current.clear()
    }
  }, [requestFlowSnapshot])

  useEffect(() => { document.documentElement.dataset.theme = theme }, [theme])
  useEffect(() => {
    let active = true
    let opened = false
    const controller = new AbortController()
    const client = realtimeService.createRealtimeClient()
    const refreshSnapshots = () => {
      void refreshDevices(controller.signal)
      if (liveRef.current) requestFlowSnapshot()
    }
    const fallback = window.setTimeout(() => {
      if (active && !opened) refreshSnapshots()
    }, 1500)

    client.start({
      onEvent: event => { if (active) handleRealtimeEvent(event) },
      onOpen: () => { if (active) { opened = true; refreshSnapshots() } },
      onStateChange: state => { if (active) setRealtimeState(state) },
    })
    return () => {
      active = false
      window.clearTimeout(fallback)
      controller.abort()
      client.stop()
    }
  }, [handleRealtimeEvent, refreshDevices, requestFlowSnapshot])

  const value = useMemo<AppState>(() => ({
    theme, toggleTheme: () => setTheme(value => value === 'dark' ? 'light' : 'dark'),
    devices,
    toggleCapture: async id => {
      const device = devices.find(item => item.id === id)
      if (!device || device.capturePending) return
      setDevices(items => items.map(item => item.id === id ? { ...item, capturePending: true } : item))
      try {
        const updated = await deviceService.setDeviceCapture(device, !device.capturing)
        setDevices(items => items.map(item => item.id === id ? updated : item))
        if (updated.captureStatus === 'active') notify(`${updated.name} 已开始抓包`)
        else if (updated.captureStatus === 'inactive') notify(`${updated.name} 已停止抓包`)
        else notify(`${updated.name} 当前状态：${updated.captureStatus}`)
      } catch (error) {
        if (deviceService.isDeviceCaptureError(error)) {
          setDevices(items => items.map(item => item.id === id ? error.device : item))
        } else {
          setDevices(items => items.map(item => item.id === id ? { ...item, capturePending: false } : item))
        }
        notify(error instanceof Error ? error.message : '设备抓包状态更新失败')
      }
    },
    renameDevice: async (id, name) => {
      const device = devices.find(item => item.id === id)
      if (!device) return
      const updated = await deviceService.updateDeviceName(device, name)
      setDevices(items => items.map(item => item.id === id ? updated : item))
    },
    flows,
    clearFlows: async () => { try { const result = await trafficService.clearFlows(); setFlows([]); notify(result.message) } catch (error) { notify(error instanceof Error ? error.message : '清空会话失败') } },
    clearLocalFlows: () => { setFlows([]); notify('实时会话已清空') },
    removeFlows: async ids => { try { const result = await trafficService.deleteFlows(ids); setFlows(items => items.filter(item => !ids.includes(item.id))); notify(result.message) } catch (error) { notify(error instanceof Error ? error.message : '删除会话失败') } },
    refreshFlows, appendFlows, snapshotRevision,
    live, setLive: setLiveMode, capturing: devices.some(device => device.captureStatus === 'active'),
    realtimeState, systemStats,
    toast, notify,
  }), [theme, devices, flows, live, snapshotRevision, realtimeState, systemStats, toast, notify, refreshFlows, appendFlows, setLiveMode])

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>
}

function mergeSnapshotAndRealtime(snapshot: Flow[], realtime: Flow[], query: FlowQuery) {
  const snapshotIds = new Set(snapshot.map(flow => flow.id))
  const additions = realtime.filter(flow => !snapshotIds.has(flow.id) && matchesFlowQuery(flow, query))
  return [...additions.reverse(), ...snapshot]
}

function mergeRealtimeFlows(current: Flow[], realtime: Flow[], query: FlowQuery) {
  return realtime.reduce((items, flow) => matchesFlowQuery(flow, query) ? upsertRealtimeFlow(items, flow, query.limit ?? 50) : items, current)
}

function upsertRealtimeFlow(current: Flow[], flow: Flow, minimumSize: number) {
  const existing = current.find(item => item.id === flow.id)
  if (existing) return current.map(item => item.id === flow.id ? { ...item, ...flow } : item)
  const maximumSize = Math.max(current.length, minimumSize)
  return [flow, ...current].slice(0, maximumSize)
}

function matchesFlowQuery(flow: Flow, query: FlowQuery) {
  if (query.deviceMac && flow.deviceId.toUpperCase() !== query.deviceMac.toUpperCase()) return false
  if (query.method && flow.method !== query.method) return false
  if (query.host && !flow.host.toLowerCase().includes(query.host.toLowerCase())) return false
  if (query.statusClass && (flow.status === null || Math.floor(flow.status / 100) !== query.statusClass)) return false
  const timestamp = flow.startedAt ?? flow.completedAt
  if (query.from && (!timestamp || new Date(timestamp) < new Date(query.from))) return false
  if (query.to && (!timestamp || new Date(timestamp) > new Date(query.to))) return false
  return true
}

// Context provider and its consumer hook intentionally share this module.
// eslint-disable-next-line react-refresh/only-export-components
export function useApp() {
  const state = useContext(AppContext)
  if (!state) throw new Error('useApp must be used inside AppProvider')
  return state
}
