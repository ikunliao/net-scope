import type { ApiCaptureState } from '../types/contracts'
import type {
  ApiErrorDetails,
  ApiErrorKind,
  ApiProblemPayload,
  ApiQueryValue,
  ApiRequestOptions,
  ApiResponseType,
  HttpClientConfig,
} from '../types/service'

export const DEFAULT_API_BASE_URL = '/api/v1'
export const DEFAULT_REQUEST_TIMEOUT_MS = 10_000
export const CAPTURE_REQUEST_TIMEOUT_MS = 35_000

export class ApiError extends Error {
  readonly kind: ApiErrorKind
  readonly method: string
  readonly url: string
  readonly status?: number
  readonly statusText?: string
  readonly problem?: ApiProblemPayload
  readonly captureState?: ApiCaptureState
  override readonly cause?: unknown

  constructor(message: string, details: ApiErrorDetails) {
    super(message)
    this.name = 'ApiError'
    this.kind = details.kind
    this.method = details.method
    this.url = details.url
    this.status = details.status
    this.statusText = details.statusText
    this.problem = details.problem
    this.captureState = details.captureState
    this.cause = details.cause
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError
}

export class HttpClient {
  private readonly baseUrl: string
  private readonly timeoutMs: number
  private readonly fetchImplementation: typeof fetch

  constructor(config: HttpClientConfig = {}) {
    this.baseUrl = normalizeBaseUrl(config.baseUrl ?? getConfiguredApiBaseUrl())
    this.timeoutMs = config.timeoutMs ?? DEFAULT_REQUEST_TIMEOUT_MS
    this.fetchImplementation = config.fetch ?? globalThis.fetch.bind(globalThis)
  }

  get<TResponse>(path: string, options: Omit<ApiRequestOptions<never>, 'body' | 'method'> = {}) {
    return this.request<TResponse>(path, { ...options, method: 'GET' })
  }

  post<TResponse, TBody = unknown>(
    path: string,
    body?: TBody,
    options: Omit<ApiRequestOptions<TBody>, 'body' | 'method'> = {},
  ) {
    return this.request<TResponse, TBody>(path, { ...options, method: 'POST', body })
  }

  delete<TResponse = void>(path: string, options: Omit<ApiRequestOptions<never>, 'body' | 'method'> = {}) {
    return this.request<TResponse>(path, { ...options, method: 'DELETE' })
  }

  async request<TResponse, TBody = unknown>(path: string, options: ApiRequestOptions<TBody> = {}): Promise<TResponse> {
    const {
      method: requestedMethod = 'GET',
      body: requestBody,
      signal: externalSignal,
      timeoutMs = this.timeoutMs,
      responseType = 'json',
      headers: inputHeaders,
      ...requestOptions
    } = options
    const method = requestedMethod.toUpperCase()
    const url = resolveApiUrl(this.baseUrl, path)
    const requestControl = createRequestSignal(externalSignal, timeoutMs)
    const headers = new Headers(inputHeaders)
    if (!headers.has('Accept')) headers.set('Accept', 'application/json, application/problem+json')

    const body = serializeRequestBody(requestBody, headers)
    try {
      const response = await this.fetchImplementation(url, {
        ...requestOptions,
        method,
        headers,
        body,
        signal: requestControl.signal,
      })

      if (!response.ok) {
        const payload = await readErrorPayload(response)
        const problem = isProblemPayload(payload) ? payload : undefined
        const captureState = problem && 'captureState' in problem && isCaptureState(problem.captureState)
          ? problem.captureState
          : undefined
        const message = problem?.detail || problem?.title || response.statusText || `HTTP ${response.status}`
        throw new ApiError(message, {
          kind: 'http',
          method,
          url,
          status: response.status,
          statusText: response.statusText,
          problem,
          captureState,
        })
      }

      try {
        return await readSuccessPayload<TResponse>(response, responseType)
      } catch (error) {
        throw new ApiError('Response body could not be decoded', {
          kind: 'parse',
          method,
          url,
          status: response.status,
          statusText: response.statusText,
          cause: error,
        })
      }
    } catch (error) {
      if (isApiError(error)) throw error
      if (requestControl.timedOut()) {
        throw new ApiError(`Request timed out after ${timeoutMs}ms`, {
          kind: 'timeout', method, url, cause: error,
        })
      }
      if (externalSignal?.aborted) {
        throw new ApiError('Request was cancelled', {
          kind: 'aborted', method, url, cause: error,
        })
      }
      throw new ApiError('Network request failed', {
        kind: 'network', method, url, cause: error,
      })
    } finally {
      requestControl.cleanup()
    }
  }
}

export function createHttpClient(config: HttpClientConfig = {}) {
  return new HttpClient(config)
}

export const httpClient = createHttpClient()

export function withQuery(path: string, query: Record<string, ApiQueryValue | ApiQueryValue[]>): string {
  const parameters = new URLSearchParams()
  for (const [name, rawValue] of Object.entries(query)) {
    const values = Array.isArray(rawValue) ? rawValue : [rawValue]
    for (const value of values) {
      if (value === undefined || value === null || value === '') continue
      parameters.append(name, value instanceof Date ? value.toISOString() : String(value))
    }
  }
  const encoded = parameters.toString()
  return encoded ? `${path}${path.includes('?') ? '&' : '?'}${encoded}` : path
}

function getConfiguredApiBaseUrl() {
  const configured = import.meta.env.VITE_NETSCOPE_API_BASE_URL?.trim()
  return configured || DEFAULT_API_BASE_URL
}

function normalizeBaseUrl(baseUrl: string) {
  const normalized = baseUrl.trim().replace(/\/+$/, '')
  if (!normalized) return ''
  if (!normalized.startsWith('/') && !/^https?:\/\//i.test(normalized)) {
    throw new Error('API base URL must be absolute or start with /')
  }
  return normalized
}

function resolveApiUrl(baseUrl: string, path: string) {
  if (/^https?:\/\//i.test(path)) throw new Error('API request path must not be an absolute URL')
  const normalizedPath = path.trim().replace(/^\/+/, '')
  if (!normalizedPath) return baseUrl || '/'
  return `${baseUrl}/${normalizedPath}`
}

function serializeRequestBody(body: unknown, headers: Headers): BodyInit | undefined {
  if (body === undefined || body === null) return undefined
  if (isBodyInit(body)) return body
  if (!headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  return JSON.stringify(body)
}

function isBodyInit(value: unknown): value is BodyInit {
  return typeof value === 'string'
    || value instanceof Blob
    || value instanceof FormData
    || value instanceof URLSearchParams
    || value instanceof ArrayBuffer
    || ArrayBuffer.isView(value)
    || (typeof ReadableStream !== 'undefined' && value instanceof ReadableStream)
}

function createRequestSignal(externalSignal: AbortSignal | undefined, timeoutMs: number) {
  if (!Number.isFinite(timeoutMs) || timeoutMs <= 0) throw new Error('timeoutMs must be greater than zero')
  const controller = new AbortController()
  let timeoutTriggered = false
  const abortFromExternal = () => controller.abort(externalSignal?.reason)

  if (externalSignal?.aborted) abortFromExternal()
  else externalSignal?.addEventListener('abort', abortFromExternal, { once: true })

  const timer = globalThis.setTimeout(() => {
    timeoutTriggered = true
    controller.abort(new DOMException('Request timed out', 'TimeoutError'))
  }, timeoutMs)

  return {
    signal: controller.signal,
    timedOut: () => timeoutTriggered,
    cleanup: () => {
      globalThis.clearTimeout(timer)
      externalSignal?.removeEventListener('abort', abortFromExternal)
    },
  }
}

async function readErrorPayload(response: Response): Promise<unknown> {
  const text = await response.text()
  if (!text) return undefined
  if (isJsonContentType(response.headers.get('Content-Type'))) {
    try {
      return JSON.parse(text)
    } catch {
      return text
    }
  }
  return text
}

async function readSuccessPayload<TResponse>(response: Response, responseType: ApiResponseType): Promise<TResponse> {
  if (response.status === 204 || responseType === 'none') return undefined as TResponse
  if (responseType === 'blob') return await response.blob() as TResponse
  if (responseType === 'arrayBuffer') return await response.arrayBuffer() as TResponse
  if (responseType === 'text') return await response.text() as TResponse
  const text = await response.text()
  if (!text) return undefined as TResponse
  return JSON.parse(text) as TResponse
}

function isJsonContentType(contentType: string | null) {
  if (!contentType) return false
  const normalized = contentType.split(';', 1)[0].trim().toLowerCase()
  return normalized === 'application/json'
    || normalized === 'application/problem+json'
    || normalized.endsWith('+json')
}

function isProblemPayload(value: unknown): value is ApiProblemPayload {
  if (!value || typeof value !== 'object') return false
  const candidate = value as Record<string, unknown>
  return typeof candidate.title === 'string' && typeof candidate.status === 'number'
}

function isCaptureState(value: unknown): value is ApiCaptureState {
  if (!value || typeof value !== 'object') return false
  const candidate = value as Record<string, unknown>
  return typeof candidate.mac === 'string'
    && typeof candidate.ip === 'string'
    && typeof candidate.enabled === 'boolean'
    && isCaptureStatus(candidate.status)
    && typeof candidate.firewallRuleApplied === 'boolean'
    && typeof candidate.proxyReady === 'boolean'
    && typeof candidate.updatedAt === 'string'
}

function isCaptureStatus(value: unknown): value is ApiCaptureState['status'] {
  return value === 'inactive'
    || value === 'applying'
    || value === 'active'
    || value === 'disabling'
    || value === 'failed'
}
