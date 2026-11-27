import type { ApiFlowDetail, ApiFlowSummary } from '../../types/contracts'
import type { Flow } from '../../types'

export function toFlowViewModel(flow: ApiFlowSummary): Flow {
  return {
    id: flow.id, status: flow.statusCode, method: flow.method, host: flow.host, path: flow.path, url: flow.url,
    contentType: flow.contentType, requestSize: flow.requestSize, responseSize: flow.responseSize, duration: flow.durationMs,
    deviceId: flow.deviceMac ?? '', deviceIp: flow.deviceIp, clientIp: flow.clientIp,
    time: formatTime(flow.startedAt ?? flow.completedAt), startedAt: flow.startedAt, completedAt: flow.completedAt,
    protocol: flow.protocol, phase: flow.phase, error: flow.error, requestHeaders: {}, responseHeaders: {}, query: {},
    responseBody: '', detailLoaded: false,
  }
}

export function toFlowDetailViewModel(flow: ApiFlowDetail): Flow {
  return { ...toFlowViewModel(flow), requestHeaders: flatten(flow.request.headers), responseHeaders: flatten(flow.response?.headers ?? {}),
    query: flatten(flow.request.query), requestBody: bodyText(flow.request.body), responseBody: bodyText(flow.response?.body), detailLoaded: true }
}

function flatten(values: Record<string, string | string[]>) {
  return Object.fromEntries(Object.entries(values).map(([key, value]) => [key, Array.isArray(value) ? value.join('\n') : value]))
}
function bodyText(body: ApiFlowDetail['request']['body'] | undefined) {
  if (!body) return ''
  if (body.encoding === 'omitted') return '[Body omitted for safety]'

  let value = body.value ?? ''
  if (body.encoding === 'base64') {
    try {
      const binary = window.atob(value)
      value = new TextDecoder('utf-8', { fatal: true }).decode(Uint8Array.from(binary, character => character.charCodeAt(0)))
    } catch {
      value = '[Binary body, base64]\n' + value
    }
  }
  return body.truncated ? '[Body truncated]\n' + value : value
}
function formatTime(value: string | null | undefined) { if (!value) return '—'; const d = new Date(value); return Number.isNaN(d.getTime()) ? value : d.toLocaleTimeString('zh-CN', { hour12: false }) }
