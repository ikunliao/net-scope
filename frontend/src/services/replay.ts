import type { ReplayRequest, ReplayResponse } from '../types/api'
import type { OperationResult } from '../types/api'

export async function replayRequest(request: ReplayRequest): Promise<ReplayResponse> {
  await new Promise(resolve => window.setTimeout(resolve, 850))
  return {
    status: 200,
    statusText: 'OK',
    duration: 184,
    contentType: 'application/json',
    size: 1240,
    body: JSON.stringify({ data: { viewer: { login: 'lan-capture', name: 'LAN Capture Developer' } }, echo: { method: request.method, url: request.url } }, null, 2),
  }
}

export async function saveReplayRequest(request: ReplayRequest): Promise<OperationResult> {
  await new Promise(resolve => window.setTimeout(resolve, 120))
  localStorage.setItem('netscope:last-replay-request', JSON.stringify(request))
  return { success: true, message: '请求模板已保存' }
}
