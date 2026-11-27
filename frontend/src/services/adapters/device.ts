import type { ApiCaptureState, ApiDevice } from '../../types/contracts'
import type { Device } from '../../types'

export function toDeviceViewModel(device: ApiDevice): Device {
  return {
    id: device.mac,
    name: device.name,
    type: device.type,
    ip: device.ip,
    mac: device.mac,
    online: device.online,
    capturing: device.capture.status === 'active',
    captureStatus: device.capture.status,
    capture: device.capture,
    capturePending: false,
    captureError: device.capture.error ?? undefined,
    lastActive: formatLastSeen(device.lastSeenAt),
    upload: device.uploadBps ?? 0,
    download: device.downloadBps ?? 0,
    vendor: device.vendor ?? '未知厂商',
    domains: [],
  }
}

export function applyCaptureState(device: Device, capture: ApiCaptureState): Device {
  return {
    ...device,
    ip: capture.ip || device.ip,
    capturing: capture.status === 'active',
    captureStatus: capture.status,
    capture,
    capturePending: false,
    captureError: capture.error ?? undefined,
  }
}

function formatLastSeen(value: string | undefined) {
  if (!value) return '未知'
  const timestamp = new Date(value)
  if (Number.isNaN(timestamp.getTime())) return value
  return timestamp.toLocaleString('zh-CN', { hour12: false })
}

