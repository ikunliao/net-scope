import type { ApiCaptureState } from './contracts'

// UI presentation models. Transport DTOs are generated from docs/api/openapi.yaml
// and live in types/generated/api.ts. Services own the DTO -> ViewModel mapping.
export type DeviceType = 'phone' | 'tablet' | 'windows' | 'mac' | 'linux' | 'unknown'

export interface DeviceViewModel {
  id: string
  name: string
  type: DeviceType
  ip: string
  mac: string
  online: boolean
  capturing: boolean
  captureStatus: ApiCaptureState['status']
  capture: ApiCaptureState
  capturePending: boolean
  captureError?: string
  lastActive: string
  upload: number
  download: number
  vendor: string
  domains: string[]
}

export type HttpMethod = 'GET' | 'HEAD' | 'POST' | 'PUT' | 'DELETE' | 'PATCH' | 'OPTIONS'

export interface FlowViewModel {
  id: string
  status: number | null
  method: HttpMethod
  host: string
  path: string
  url: string
  contentType: string | null
  requestSize: number
  responseSize: number | null
  duration: number | null
  deviceId: string
  deviceIp: string
  clientIp: string
  time: string
  startedAt: string | null
  completedAt: string | null
  protocol: string
  phase: 'created' | 'updated' | 'completed' | 'error'
  error: string | null
  requestHeaders: Record<string, string>
  responseHeaders: Record<string, string>
  query: Record<string, string>
  requestBody?: string
  responseBody: string
  detailLoaded: boolean
}

// Backwards-compatible aliases while page components migrate incrementally.
export type Device = DeviceViewModel
export type Flow = FlowViewModel
