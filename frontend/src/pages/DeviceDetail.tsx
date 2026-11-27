import { ArrowLeft, Clock3, Globe2, RadioTower, Smartphone, Wifi } from 'lucide-react'
import { useNavigate, useParams } from 'react-router-dom'
import { Badge, Button, EmptyState, PageTitle } from '../components/common/UI'
import { useApp } from '../stores/AppContext'

export function DeviceDetail() {
  const { deviceId } = useParams(); const navigate = useNavigate(); const { devices, flows, toggleCapture } = useApp()
  const device = devices.find(item => item.id === deviceId)
  if (!device) return <EmptyState title="设备不存在" detail="该设备可能已从列表中移除。" />
  const related = flows.filter(flow => flow.deviceId === device.id).slice(0, 8)
  const captureBusy = device.capturePending || device.captureStatus === 'applying' || device.captureStatus === 'disabling'
  return <div><Button onClick={() => navigate('/devices')}><ArrowLeft size={15} />返回设备列表</Button><PageTitle title={device.name} description={`${device.ip} · ${device.mac}`} actions={<><Badge tone={device.online ? 'success' : 'neutral'}>{device.online ? '在线' : '离线'}</Badge><Button variant={device.captureStatus === 'active' ? 'danger' : 'primary'} disabled={!device.online || captureBusy} onClick={() => void toggleCapture(device.id)}><RadioTower size={15} />{captureBusy ? '处理中…' : device.captureStatus === 'active' ? '停止抓包' : '开始抓包'}</Button></>} />
    <div className="detail-grid"><section className="panel detail-card"><h3><Smartphone size={17} />基础信息</h3><div className="info-list">{[['设备名称', device.name], ['制造商', device.vendor], ['IP 地址', device.ip], ['MAC 地址', device.mac], ['连接接口', 'br-lan / Wi-Fi 6'], ['首次发现', '2026-11-21 09:42']].map(([k, v]) => <div key={k}><span>{k}</span><b>{v}</b></div>)}</div></section><section className="panel detail-card"><h3><Wifi size={17} />实时流量</h3><div className="big-throughput"><div><span>上传速率</span><strong>{device.upload.toFixed(1)}</strong><small>Mbps</small></div><div><span>下载速率</span><strong>{device.download.toFixed(1)}</strong><small>Mbps</small></div></div><div className="spark-bars">{[22, 36, 28, 51, 42, 64, 44, 71, 56, 86, 62, 72, 54, 88, 76, 95].map((v, i) => <i key={i} style={{ height: `${v}%` }} />)}</div></section></div>
    <div className="detail-grid"><section className="panel detail-card"><h3><Globe2 size={17} />最近访问域名</h3><div className="domain-list">{device.domains.map((domain, index) => <div key={domain}><span className="favicon-placeholder">{domain[0].toUpperCase()}</span><b>{domain}</b><span>{18 - index * 4} 个请求</span></div>)}</div></section><section className="panel detail-card"><h3><Clock3 size={17} />最近请求</h3><div className="mini-requests">{related.map(flow => <div key={flow.id}><Badge tone={flow.status !== null && flow.status >= 400 ? 'warning' : flow.status === null ? 'neutral' : 'success'}>{flow.status ?? flow.phase}</Badge><b>{flow.method}</b><span>{flow.host}{flow.path}</span><small>{flow.duration === null ? '—' : `${flow.duration}ms`}</small></div>)}</div></section></div>
  </div>
}
