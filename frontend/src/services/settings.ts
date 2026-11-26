import type { AppSettings, OperationResult } from '../types/api'

let currentSettings: AppSettings | null = null

export async function saveSettings(settings: AppSettings): Promise<OperationResult> {
  await new Promise(resolve => window.setTimeout(resolve, 180))
  currentSettings = structuredClone(settings)
  return { success: true, message: '系统设置已保存到本地 Mock 服务' }
}

export async function getSettings(): Promise<AppSettings | null> {
  return currentSettings ? structuredClone(currentSettings) : null
}
