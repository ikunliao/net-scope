import { initialDevices } from '../mock/devices'
import type { Device } from '../types'
import type { OperationResult } from '../types/api'

const wait = (milliseconds = 120) => new Promise(resolve => window.setTimeout(resolve, milliseconds))

export async function getDevices(): Promise<Device[]> {
  await wait()
  return structuredClone(initialDevices)
}

export async function scanDevices(): Promise<OperationResult> {
  await wait(450)
  return { success: true, message: '设备扫描完成，未发现新设备' }
}

export async function setDeviceCapture(device: Device, enabled: boolean): Promise<Device> {
  await wait()
  if (!device.online) throw new Error('离线设备无法修改抓包状态')
  return { ...device, capturing: enabled }
}

export async function updateDeviceName(device: Device, name: string): Promise<Device> {
  await wait()
  return { ...device, name: name.trim() || device.name }
}

export async function addDeviceToAllowlist(deviceId: string): Promise<OperationResult> {
  await wait()
  return { success: true, message: `设备 ${deviceId} 已加入白名单` }
}
