import type { OperationResult } from '../types/api'

const wait = () => new Promise(resolve => window.setTimeout(resolve, 150))

export async function downloadCaCertificate(): Promise<OperationResult> {
  await wait()
  return { success: true, message: 'CA 证书下载已模拟开始' }
}

export async function regenerateCaCertificate(): Promise<OperationResult> {
  await wait()
  return { success: true, message: '证书重新生成是模拟操作，原证书未改变' }
}
