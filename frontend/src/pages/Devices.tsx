import { useState } from 'react'
import { Activity, ArrowDown, ArrowUp, ChevronRight, CircleOff, Laptop, MoreHorizontal, Pencil, RadioTower, Search, ShieldCheck, Smartphone, Tablet, Wifi } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { Badge, Button, PageTitle, StatCard } from '../components/common/UI'
import { useApp } from '../stores/AppContext'
import type { DeviceType } from '../types'
import { deviceService } from '../services'
import type { Device } from '../types'

const deviceIcons: Record<DeviceType, typeof Smartphone> = { phone: Smartphone, tablet: Tablet, windows: Laptop, mac: Laptop, linux: Laptop, unknown: Wifi }

export function Devices({ policyMode = false }: { policyMode?: boolean }) {
  const { devices, toggleCapture, renameDevice, notify } = useApp()
  const [search, setSearch] = useState('')
  const [renameId, setRenameId] = useState<string | null>(null)
  const navigate = useNavigate()
  const visible = devices.filter(device => `${device.name} ${device.ip} ${device.mac}`.toLowerCase().includes(search.toLowerCase()))
  const online = devices.filter(device => device.online).length
  const captured = devices.filter(device => device.captureStatus === 'active').length
  if (policyMode) return <div><PageTitle title="抓包策略" description="配置设备流量如何进入透明代理与解密流程" /><div className="policy-layout"><section className="panel policy-card"><div className="card-head"><div><h3>默认设备策略</h3><p>新发现设备默认只观察，不自动解密 HTTPS</p></div><Badge tone="blue">推荐</Badge></div><div className="radio-options"><label><input type="radio" name="policy" defaultChecked /><span><b>仅监测</b><small>发现设备并统计流量，不进入透明代理</small></span></label><label><input type="radio" name="policy" /><span><b>自动抓包</b><small>在线设备自动进入 HTTP/HTTPS 捕获流程</small></span></label><label><input type="radio" name="policy" /><span><b>完全忽略</b><small>不记录新设备的任何会话或指标</small></span></label></div></section><section className="panel policy-card"><div className="card-head"><div><h3>协议绕过</h3><p>减少不兼容协议对设备联网的影响</p></div></div>{['QUIC / HTTP3 自动降级', '绕过证书锁定失败域名', '忽略局域网广播与组播', '保留 WebSocket 长连接'].map((label, index) => <div className="setting-row" key={label}><span><b>{label}</b><small>{index === 0 ? '通过阻断 UDP/443 回退至 HTTPS' : '应用于所有已捕获设备'}</small></span><label className="switch"><input type="checkbox" defaultChecked={index !== 1} /><i /></label></div>)}</section></div></div>
  return <div>
    <PageTitle title="设备管理" description="选择局域网设备，立即开始透明流量捕获" actions={<Button variant="primary" onClick={() => void deviceService.scanDevices().then(result => notify(result.message))}><Wifi size={16} />扫描新设备</Button>} />
    <div className="device-stats"><StatCard label="在线设备" value={online} detail="LAN 192.168.100.0/24" tone="green" icon={<Wifi />} /><StatCard label="正在抓包" value={captured} detail="透明代理已接管" tone="blue" icon={<RadioTower />} /><StatCard label="离线设备" value={devices.length - online} detail="过去 24 小时" tone="orange" icon={<CircleOff />} /><StatCard label="已发现设备" value={devices.length} detail="4 个已识别厂商" tone="purple" icon={<Activity />} /></div>
    <div className="device-toolbar"><div className="search-field"><Search size={16} /><input value={search} onChange={e => setSearch(e.target.value)} placeholder="搜索设备名称、IP 或 MAC…" /></div><div className="device-legend"><span><i className="online" />在线</span><span><i />离线</span><span><i className="capturing" />抓包中</span></div></div>
    <div className="device-grid">{visible.map(device => { const Icon = deviceIcons[device.type]; return <article className={`device-card panel ${device.capturing ? 'is-capturing' : ''} ${!device.online ? 'is-offline' : ''}`} key={device.id}>
      <div className="device-card-top"><div className="device-icon"><Icon size={24} /><span className={device.online ? 'online' : ''} /></div><div className="device-identity">{renameId === device.id ? <input autoFocus defaultValue={device.name} onBlur={event => { renameDevice(device.id, event.target.value || device.name); setRenameId(null) }} onKeyDown={event => { if (event.key === 'Enter') event.currentTarget.blur() }} /> : <h3>{device.name}</h3>}<p>{device.vendor}</p></div><Button variant="ghost"><MoreHorizontal size={18} /></Button></div>
      <div className="device-address"><div><span>IP 地址</span><b>{device.ip}</b></div><div><span>MAC 地址</span><b>{device.mac}</b></div></div>
      <div className="capture-control"><div><span className={`capture-orb ${device.captureStatus === 'active' ? 'active' : ''}`}><RadioTower size={18} /></span><span><b>{captureLabel(device.captureStatus, device.capturePending)}</b><small>{captureDetail(device)}</small></span></div><label className="switch capture-switch"><input type="checkbox" checked={device.captureStatus === 'active'} disabled={!device.online || device.capturePending || device.captureStatus === 'applying' || device.captureStatus === 'disabling'} onChange={() => void toggleCapture(device.id)} /><i /></label></div>
      <div className="device-throughput"><div><ArrowUp size={14} /><span>上传</span><b>{device.upload.toFixed(1)} Mbps</b></div><div><ArrowDown size={14} /><span>下载</span><b>{device.download.toFixed(1)} Mbps</b></div><div><span>最近活动</span><b>{device.lastActive}</b></div></div>
      <div className="device-actions"><Button onClick={() => setRenameId(device.id)}><Pencil size={14} />重命名</Button><Button onClick={() => void deviceService.addDeviceToAllowlist(device.id).then(result => notify(result.message))}><ShieldCheck size={14} />白名单</Button><button className="details-link" onClick={() => navigate(`/devices/${device.id}`)}>设备详情<ChevronRight size={15} /></button></div>
    </article> })}</div>
  </div>
}

function captureLabel(status: Device['captureStatus'], pending: boolean) {
  if (pending) return '正在提交…'
  return { inactive: '抓包已关闭', applying: '正在开启…', active: '正在抓包', disabling: '正在关闭…', failed: '抓包失败' }[status]
}

function captureDetail(device: Device) {
  if (!device.online) return '设备当前不在线'
  if (device.captureError) return device.captureError
  if (device.capturePending) return '等待 Backend 返回实际生效状态'
  if (device.captureStatus === 'active') return '防火墙规则与代理服务均已就绪'
  if (device.captureStatus === 'applying') return '正在等待防火墙规则和代理就绪'
  if (device.captureStatus === 'disabling') return '正在撤销透明代理规则'
  if (device.captureStatus === 'failed') return '请检查 Host Agent 与 mitmproxy 状态'
  return '设备流量将直接转发'
}
