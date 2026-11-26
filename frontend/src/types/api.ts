import type { HttpMethod } from './index'

export interface ReplayRequest {
  method: HttpMethod
  url: string
  protocol: 'HTTP/1.1' | 'HTTP/2'
  headers: string
  body: string
}

export interface ReplayResponse {
  status: number
  statusText: string
  duration: number
  contentType: string
  size: number
  body: string
}

export interface AppSettings {
  capture: Record<string, unknown>
  data: Record<string, unknown>
  network: Record<string, unknown>
  security: Record<string, unknown>
}

export interface OperationResult {
  success: boolean
  message: string
}
