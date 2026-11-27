import type { ApiRealtimeEvent } from '../types/contracts'

export type RealtimeConnectionState = 'connecting' | 'connected' | 'reconnecting' | 'disconnected'

export interface RealtimeHandlers {
  onEvent: (event: ApiRealtimeEvent) => void
  onOpen?: (reconnected: boolean) => void
  onStateChange?: (state: RealtimeConnectionState) => void
}

const MAX_REMEMBERED_EVENTS = 4096
const MIN_RECONNECT_DELAY_MS = 1000
const MAX_RECONNECT_DELAY_MS = 30_000

export class RealtimeClient {
  private socket?: WebSocket
  private handlers?: RealtimeHandlers
  private reconnectTimer?: number
  private reconnectAttempts = 0
  private openedBefore = false
  private stopped = true
  private state: RealtimeConnectionState = 'disconnected'
  private readonly seenEventIds = new Set<string>()
  private readonly eventIdOrder: string[] = []

  constructor(private readonly url = getRealtimeUrl()) {}

  start(handlers: RealtimeHandlers) {
    this.stop()
    this.handlers = handlers
    this.stopped = false
    this.openedBefore = false
    this.reconnectAttempts = 0
    this.seenEventIds.clear()
    this.eventIdOrder.length = 0
    this.connect()
  }

  stop() {
    this.stopped = true
    if (this.reconnectTimer !== undefined) {
      window.clearTimeout(this.reconnectTimer)
      this.reconnectTimer = undefined
    }
    const socket = this.socket
    this.socket = undefined
    if (socket) {
      socket.onopen = null
      socket.onmessage = null
      socket.onerror = null
      socket.onclose = null
      if (socket.readyState === WebSocket.CONNECTING || socket.readyState === WebSocket.OPEN) {
        socket.close(1000, 'client stopped')
      }
    }
    this.setState('disconnected')
  }

  private connect() {
    if (this.stopped) return
    this.setState(this.openedBefore ? 'reconnecting' : 'connecting')

    let socket: WebSocket
    try {
      socket = new WebSocket(this.url)
    } catch {
      this.scheduleReconnect()
      return
    }
    this.socket = socket

    socket.onopen = () => {
      if (this.socket !== socket || this.stopped) return
      const reconnected = this.openedBefore
      this.openedBefore = true
      this.reconnectAttempts = 0
      this.setState('connected')
      this.handlers?.onOpen?.(reconnected)
    }
    socket.onmessage = message => {
      if (this.socket !== socket || typeof message.data !== 'string') return
      const event = parseRealtimeEvent(message.data)
      if (!event || this.seenEventIds.has(event.eventId)) return
      this.remember(event.eventId)
      this.handlers?.onEvent(event)
    }
    socket.onerror = () => {
      // The close event owns reconnect scheduling. Browsers do not expose
      // protocol Ping/Pong frames; they answer server Ping frames automatically.
    }
    socket.onclose = () => {
      if (this.socket !== socket) return
      this.socket = undefined
      if (this.stopped) {
        this.setState('disconnected')
        return
      }
      this.scheduleReconnect()
    }
  }

  private scheduleReconnect() {
    if (this.stopped || this.reconnectTimer !== undefined) return
    this.setState('reconnecting')
    const exponent = Math.min(this.reconnectAttempts++, 5)
    const baseDelay = Math.min(MIN_RECONNECT_DELAY_MS * 2 ** exponent, MAX_RECONNECT_DELAY_MS)
    const delay = Math.round(baseDelay * (0.8 + Math.random() * 0.4))
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = undefined
      this.connect()
    }, delay)
  }

  private remember(eventId: string) {
    this.seenEventIds.add(eventId)
    this.eventIdOrder.push(eventId)
    if (this.eventIdOrder.length <= MAX_REMEMBERED_EVENTS) return
    const expired = this.eventIdOrder.shift()
    if (expired) this.seenEventIds.delete(expired)
  }

  private setState(state: RealtimeConnectionState) {
    if (this.state === state) return
    this.state = state
    this.handlers?.onStateChange?.(state)
  }
}

export function createRealtimeClient(url?: string) {
  return new RealtimeClient(url)
}

export function getRealtimeUrl() {
  const configured = import.meta.env.VITE_NETSCOPE_WS_URL?.trim()
  if (configured) {
    if (!/^wss?:\/\//i.test(configured)) throw new Error('VITE_NETSCOPE_WS_URL must start with ws:// or wss://')
    return configured
  }

  const apiBase = import.meta.env.VITE_NETSCOPE_API_BASE_URL?.trim() || '/api/v1'
  const apiUrl = new URL(apiBase.replace(/\/+$/, '') + '/ws', window.location.origin)
  apiUrl.protocol = apiUrl.protocol === 'https:' ? 'wss:' : 'ws:'
  return apiUrl.toString()
}

export function parseRealtimeEvent(value: string): ApiRealtimeEvent | null {
  let parsed: unknown
  try {
    parsed = JSON.parse(value)
  } catch {
    return null
  }
  if (!isRecord(parsed) || typeof parsed.eventId !== 'string' || typeof parsed.occurredAt !== 'string' || !isRecord(parsed.payload)) return null
  if (Number.isNaN(Date.parse(parsed.occurredAt))) return null

  switch (parsed.type) {
    case 'flow.created':
      return typeof parsed.payload.id === 'string' ? parsed as ApiRealtimeEvent : null
    case 'device.updated':
      return typeof parsed.payload.mac === 'string' ? parsed as ApiRealtimeEvent : null
    case 'capture.state_changed':
      return typeof parsed.payload.mac === 'string' && typeof parsed.payload.status === 'string' ? parsed as ApiRealtimeEvent : null
    case 'system.stats':
      return typeof parsed.payload.sampledAt === 'string' ? parsed as ApiRealtimeEvent : null
    default:
      return null
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}
