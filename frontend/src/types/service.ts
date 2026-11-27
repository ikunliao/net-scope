import type { ApiCaptureProblem, ApiCaptureState, ApiProblem } from './contracts'

export type ApiErrorKind = 'http' | 'network' | 'timeout' | 'aborted' | 'parse'
export type ApiProblemPayload = ApiProblem | ApiCaptureProblem
export type ApiResponseType = 'json' | 'text' | 'blob' | 'arrayBuffer' | 'none'
export type ApiQueryValue = string | number | boolean | Date | null | undefined

export interface ApiRequestOptions<TBody = unknown> extends Omit<RequestInit, 'body' | 'method' | 'signal'> {
  method?: string
  body?: TBody
  signal?: AbortSignal
  timeoutMs?: number
  responseType?: ApiResponseType
}

export interface HttpClientConfig {
  baseUrl?: string
  timeoutMs?: number
  fetch?: typeof fetch
}

export interface ApiErrorDetails {
  kind: ApiErrorKind
  method: string
  url: string
  status?: number
  statusText?: string
  problem?: ApiProblemPayload
  captureState?: ApiCaptureState
  cause?: unknown
}

export interface FlowQuery {
  cursor?: string
  limit?: number
  deviceMac?: string
  method?: string
  host?: string
  statusClass?: 2 | 3 | 4 | 5
  from?: Date | string
  to?: Date | string
}

export interface FlowPage<T> { items: T[]; nextCursor?: string; hasMore: boolean }
