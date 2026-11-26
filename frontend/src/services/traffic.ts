import { initialFlows, makeFlow } from '../mock/flows'
import type { Flow } from '../types'
import type { OperationResult } from '../types/api'

const wait = (milliseconds = 100) => new Promise(resolve => window.setTimeout(resolve, milliseconds))

export async function getFlows(): Promise<Flow[]> {
  await wait()
  return structuredClone(initialFlows)
}

export async function getNextMockFlow(index: number): Promise<Flow> {
  const flow = makeFlow(index)
  return { ...flow, id: `live-${Date.now()}`, time: `${new Date().toLocaleTimeString('zh-CN', { hour12: false })}.000` }
}

export async function setGlobalCapture(enabled: boolean): Promise<OperationResult> {
  await wait()
  return { success: true, message: enabled ? '全局抓包已开始' : '全局抓包已停止' }
}

export async function clearFlows(): Promise<OperationResult> {
  await wait()
  return { success: true, message: '会话列表已清空' }
}

export async function deleteFlows(ids: string[]): Promise<OperationResult> {
  await wait()
  return { success: true, message: `已删除 ${ids.length} 条请求` }
}

export function createHarFile(flows: Flow[]): Blob {
  const entries = flows.map(flow => ({
    startedDateTime: flow.time,
    time: flow.duration,
    request: { method: flow.method, url: `https://${flow.host}${flow.path}`, headers: flow.requestHeaders },
    response: { status: flow.status, content: { mimeType: flow.contentType, text: flow.responseBody } },
  }))
  return new Blob([JSON.stringify({ log: { version: '1.2', creator: { name: 'LAN Capture', version: '0.1' }, entries } }, null, 2)], { type: 'application/json' })
}
