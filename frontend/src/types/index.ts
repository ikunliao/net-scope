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
  lastActive: string
  upload: number
  download: number
  vendor: string
  domains: string[]
}

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH' | 'OPTIONS'

export interface FlowViewModel {
  id: string
  status: number
  method: HttpMethod
  host: string
  path: string
  contentType: string
  requestSize: number
  responseSize: number
  duration: number
  deviceId: string
  time: string
  protocol: string
  requestHeaders: Record<string, string>
  responseHeaders: Record<string, string>
  query: Record<string, string>
  requestBody?: string
  responseBody: string
}

// Backwards-compatible aliases while page components migrate incrementally.
export type Device = DeviceViewModel
export type Flow = FlowViewModel
