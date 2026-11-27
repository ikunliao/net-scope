import type { Device } from '../types'
import type { ApiCaptureState } from '../types/contracts'

const legacyDevices: Array<Omit<Device, 'capture' | 'captureStatus' | 'capturePending' | 'captureError'>> = [
  { id: 'd1', name: 'Samsung S24 Ultra', type: 'phone', ip: '192.168.100.105', mac: 'AA:BB:CC:11:22:33', online: true, capturing: true, lastActive: '刚刚', upload: 1.8, download: 8.4, vendor: 'Samsung Electronics', domains: ['googleapis.com', 'api.github.com', 'firebaseinstallations.googleapis.com'] },
  { id: 'd2', name: 'Samsung Tab', type: 'tablet', ip: '192.168.100.106', mac: 'AA:BB:CC:11:22:44', online: true, capturing: false, lastActive: '12 秒前', upload: 0.3, download: 2.1, vendor: 'Samsung Electronics', domains: ['youtube.com', 'google.com', 'gstatic.com'] },
  { id: 'd3', name: 'Windows PC', type: 'windows', ip: '192.168.100.107', mac: 'AA:BB:CC:11:22:55', online: true, capturing: true, lastActive: '2 秒前', upload: 4.2, download: 12.7, vendor: 'Intel Corporate', domains: ['github.com', 'api.github.com', 'cdn.jsdelivr.net'] },
  { id: 'd4', name: 'iPhone', type: 'phone', ip: '192.168.100.108', mac: 'AA:BB:CC:11:22:66', online: false, capturing: false, lastActive: '2 小时前', upload: 0, download: 0, vendor: 'Apple, Inc.', domains: ['icloud.com', 'apple.com', 'mzstatic.com'] },
]

export const initialDevices: Device[] = legacyDevices.map(device => {
  const status: ApiCaptureState['status'] = device.capturing ? 'active' : 'inactive'
  const capture: ApiCaptureState = {
    mac: device.mac,
    ip: device.ip,
    enabled: device.capturing,
    status,
    firewallRuleApplied: device.capturing,
    proxyReady: device.capturing,
    updatedAt: new Date(0).toISOString(),
  }
  return { ...device, capture, captureStatus: status, capturePending: false }
})
