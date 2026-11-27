import type { ApiFlowDetail, ApiFlowList } from '../types/contracts'
import type { Flow } from '../types'
import type { FlowPage, FlowQuery } from '../types/service'
import type { OperationResult } from '../types/api'
import { httpClient, withQuery } from './http'
import { toFlowDetailViewModel, toFlowViewModel } from './adapters/flow'

export async function listFlows(query: FlowQuery = {}, signal?: AbortSignal): Promise<FlowPage<Flow>> {
  const response = await httpClient.get<ApiFlowList>(withQuery('/flows', { cursor: query.cursor, limit: query.limit ?? 50, deviceMac: query.deviceMac, method: query.method, host: query.host, statusClass: query.statusClass, from: query.from, to: query.to }), { signal })
  return { items: response.items.map(toFlowViewModel), nextCursor: response.page.nextCursor ?? undefined, hasMore: response.page.hasMore }
}
export async function getFlows(): Promise<Flow[]> { return (await listFlows()).items }
export async function getFlow(id: string, signal?: AbortSignal): Promise<Flow> { return toFlowDetailViewModel(await httpClient.get<ApiFlowDetail>('/flows/' + encodeURIComponent(id), { signal })) }
export async function setGlobalCapture(enabled: boolean): Promise<OperationResult> {
  void enabled
  throw new Error('Backend 暂未提供全局抓包接口')
}
export async function clearFlows(): Promise<OperationResult> { throw new Error('Backend 暂未提供清空全部 Flow 接口') }
export async function deleteFlows(ids: string[]): Promise<OperationResult> {
  const unique = [...new Set(ids)]; let cursor = 0; const workers = Array.from({ length: Math.min(4, unique.length) }, async () => { while (cursor < unique.length) { const id = unique[cursor++]; await httpClient.delete('/flows/' + encodeURIComponent(id), { responseType: 'none' }) } }); await Promise.all(workers); return { success: true, message: '已删除 ' + unique.length + ' 条请求' }
}
export function createHarFile(flows: Flow[]): Blob { const entries = flows.map(flow => ({ startedDateTime: flow.startedAt ?? new Date(0).toISOString(), time: flow.duration ?? 0, request: { method: flow.method, url: flow.url, headers: Object.entries(flow.requestHeaders).map(([name,value]) => ({name,value})) }, response: { status: flow.status ?? 0, headers: Object.entries(flow.responseHeaders).map(([name,value]) => ({name,value})), content: { mimeType: flow.contentType ?? '', text: flow.responseBody } } })); return new Blob([JSON.stringify({ log: { version: '1.2', creator: { name: 'NetScope', version: '0.1' }, entries } }, null, 2)], { type: 'application/json' }) }
