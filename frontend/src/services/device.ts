import type { ApiCaptureState, ApiDeviceList } from '../types/contracts'
import type { Device } from '../types'
import type { OperationResult } from '../types/api'
import {
  ApiError,
  CAPTURE_REQUEST_TIMEOUT_MS,
  httpClient,
  isApiError,
  withQuery,
} from './http'
import { applyCaptureState, toDeviceViewModel } from './adapters/device'

const wait = (milliseconds = 120) => new Promise(resolve => window.setTimeout(resolve, milliseconds))
const DEVICE_PAGE_LIMIT = 200
const CAPTURE_WAIT_TIMEOUT_MS = 30_000

export class DeviceCaptureError extends Error {
  readonly device: Device
  readonly apiError: ApiError

  constructor(apiError: ApiError, device: Device) {
    super(apiError.message)
    this.name = 'DeviceCaptureError'
    this.device = device
    this.apiError = apiError
  }
}

export function isDeviceCaptureError(error: unknown): error is DeviceCaptureError {
  return error instanceof DeviceCaptureError
}

export async function getDevices(signal?: AbortSignal): Promise<Device[]> {
  const devices: Device[] = []
  const visitedCursors = new Set<string>()
  let cursor: string | undefined

  while (true) {
    const page = await httpClient.get<ApiDeviceList>(withQuery('/devices', {
      limit: DEVICE_PAGE_LIMIT,
      cursor,
    }), { signal })
    devices.push(...page.items.map(toDeviceViewModel))

    if (!page.page.hasMore) break
    const nextCursor = page.page.nextCursor ?? undefined
    if (!nextCursor) throw new Error('Device pagination did not return nextCursor')
    if (visitedCursors.has(nextCursor)) throw new Error('Device pagination returned a repeated cursor')
    visitedCursors.add(nextCursor)
    cursor = nextCursor
  }

  return devices
}

export async function scanDevices(): Promise<OperationResult> {
  await wait(450)
  return { success: true, message: '设备扫描完成，未发现新设备' }
}

export async function setDeviceCapture(device: Device, enabled: boolean): Promise<Device> {
  if (!device.online) throw new Error('离线设备无法修改抓包状态')
  const path = `/devices/${encodeURIComponent(device.mac.toUpperCase())}/capture`
  try {
    const capture = enabled
      ? await httpClient.post<ApiCaptureState, { waitTimeoutMs: number }>(
          path,
          { waitTimeoutMs: CAPTURE_WAIT_TIMEOUT_MS },
          { timeoutMs: CAPTURE_REQUEST_TIMEOUT_MS },
        )
      : await httpClient.delete<ApiCaptureState>(path, { timeoutMs: CAPTURE_REQUEST_TIMEOUT_MS })
    return applyCaptureState(device, capture)
  } catch (error) {
    if (isApiError(error) && error.captureState) {
      const updated = applyCaptureState(device, error.captureState)
      throw new DeviceCaptureError(error, {
        ...updated,
        captureError: updated.captureError ?? error.message,
      })
    }
    throw error
  }
}

export async function updateDeviceName(device: Device, name: string): Promise<Device> {
  await wait()
  return { ...device, name: name.trim() || device.name }
}

export async function addDeviceToAllowlist(deviceId: string): Promise<OperationResult> {
  await wait()
  return { success: true, message: `设备 ${deviceId} 已加入白名单` }
}
