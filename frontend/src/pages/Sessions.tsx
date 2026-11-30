import { useEffect, useMemo, useRef, useState } from 'react'
import { Check, ChevronDown, CircleStop, Copy, Download, Filter, Pause, Play, Search, Trash2, X } from 'lucide-react'
import { useApp } from '../stores/AppContext'
import type { Flow, HttpMethod } from '../types'
import { Badge, Button, Drawer, EmptyState, PageTitle } from '../components/common/UI'
import { Inspector } from '../components/inspector/Inspector'
import { isApiError, trafficService } from '../services'

const formatBytes = (value: number) => value > 1024 ? `${(value / 1024).toFixed(value > 10240 ? 0 : 1)} KB` : `${value} B`
const methodClass: Record<HttpMethod, string> = { GET: 'method-get', HEAD: 'method-get', POST: 'method-post', PUT: 'method-put', DELETE: 'method-delete', PATCH: 'method-patch', OPTIONS: 'method-options' }

export function Sessions({ historyMode = false }: { historyMode?: boolean }) {
  const { flows, devices, live, setLive, capturing, removeFlows, refreshFlows, appendFlows, snapshotRevision, realtimeState, notify, clearLocalFlows } = useApp()
  const [search, setSearch] = useState('')
  const [method, setMethod] = useState('ALL')
  const [status, setStatus] = useState('ALL')
  const [nextCursor, setNextCursor] = useState<string | undefined>()
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const requestVersion = useRef(0)
  const [selectedDevices, setSelectedDevices] = useState<string[]>([])
  const [deviceOpen, setDeviceOpen] = useState(false)
  const [selected, setSelected] = useState<string[]>([])
  const [inspecting, setInspecting] = useState<Flow | null>(null)
  const query = useMemo(() => ({ deviceMac: selectedDevices.length === 1 ? selectedDevices[0] : undefined, method: method === 'ALL' ? undefined : method, host: search.trim() || undefined, statusClass: status === 'ALL' ? undefined : Number(status) as 2 | 3 | 4 | 5, limit: 50 }), [method, search, selectedDevices, status])
  useEffect(() => { if(snapshotRevision < 0)return; const version=++requestVersion.current; const controller=new AbortController(); const timer=window.setTimeout(() => { setLoading(true); void refreshFlows(query,controller.signal).then(page => { if(version!==requestVersion.current)return; setNextCursor(page.nextCursor); setHasMore(page.hasMore) }).catch(error => { if(version===requestVersion.current && (!isApiError(error)||error.kind!=='aborted')) notify(error instanceof Error?error.message:'Flow 列表加载失败') }).finally(() => { if(version===requestVersion.current)setLoading(false) }) },250); return () => { window.clearTimeout(timer); controller.abort() } }, [notify,query,refreshFlows,snapshotRevision])
  const filtered = useMemo(() => selectedDevices.length === 0 ? flows : flows.filter(flow => selectedDevices.includes(flow.deviceId)), [flows, selectedDevices])
  const counts = useMemo(() => ({ all: flows.length, s2: flows.filter(f => f.status !== null && f.status < 300).length, s3: flows.filter(f => f.status !== null && f.status >= 300 && f.status < 400).length, s4: flows.filter(f => f.status !== null && f.status >= 400 && f.status < 500).length, s5: flows.filter(f => f.status !== null && f.status >= 500).length }), [flows])
  const toggleDevice = (id: string) => setSelectedDevices(items => items[0] === id ? [] : [id])
  const loadMore = async () => { if (!hasMore || !nextCursor || loadingMore) return; setLoadingMore(true); try { const page=await trafficService.listFlows({ ...query, cursor: nextCursor }); appendFlows(page.items); setNextCursor(page.nextCursor); setHasMore(page.hasMore) } catch(error) { notify(error instanceof Error?error.message:'加载更多 Flow 失败') } finally { setLoadingMore(false) } }
  const inspectFlow = async (flow: Flow) => { setInspecting(flow); if(flow.detailLoaded)return; try { setInspecting(await trafficService.getFlow(flow.id)) } catch(error) { notify(error instanceof Error?error.message:'Flow 详情加载失败') } }
  const exportHar = () => {
    const blob = trafficService.createHarFile(filtered)
    const link = document.createElement('a'); link.href = URL.createObjectURL(blob); link.download = 'lan-capture.har'; link.click(); URL.revokeObjectURL(link.href); notify('HAR 文件已导出')
  }
  return <div className="sessions-page">
    <PageTitle title={historyMode ? '请求历史' : '实时会话'} description={historyMode ? '浏览已持久化的网络请求记录' : '检查局域网设备的 HTTP / HTTPS 流量'} actions={<><Badge tone={capturing ? 'success' : 'neutral'}><span className={`signal ${capturing ? 'online' : ''}`} />{capturing ? '设备抓包中' : '无活跃抓包'}</Badge><span className="capture-time">REST 快照</span></>} />
    <div className="session-toolbar panel">
      <div className="toolbar-group"><Button variant={capturing ? 'danger' : 'primary'} disabled title="请在设备列表中控制单台设备的抓包状态">{capturing ? <><CircleStop size={16} />设备抓包中</> : <><Play size={16} />开始抓包</>}</Button><Button onClick={() => setLive(!live)}>{live ? <Pause size={16} /> : <Play size={16} />}{live ? '暂停更新' : '恢复更新'}</Button><Button disabled={historyMode} onClick={() => { if (!historyMode) clearLocalFlows() }}><Trash2 size={16} />清空</Button></div>
      <div className="search-field grow"><Search size={16} /><input value={search} onChange={event => setSearch(event.target.value)} placeholder="搜索 Host…" />{search && <button onClick={() => setSearch('')}><X size={14} /></button>}</div>
      <Button><Filter size={16} />高级过滤</Button><Button onClick={exportHar}><Download size={16} />导出 HAR</Button>
    </div>
    <div className="filter-row">
      <div className="device-select"><button onClick={() => setDeviceOpen(value => !value)}><span><span className="device-stack">{selectedDevices.length || '∞'}</span>{selectedDevices.length ? `已选择 ${selectedDevices.length} 台设备` : '全部设备'}</span><ChevronDown size={16} /></button>{deviceOpen && <div className="device-menu"><div className="device-menu-head"><b>筛选来源设备</b><button onClick={() => setSelectedDevices([])}>全部清除</button></div>{devices.filter(device => device.captureStatus === 'active').map(device => <button key={device.id} onClick={() => toggleDevice(device.id)}><span className={`device-dot ${device.online ? 'online' : ''}`} /><span><b>{device.name}</b><small>{device.ip}</small></span><Badge tone="success">CAPTURE</Badge>{selectedDevices.includes(device.id) && <Check size={16} />}</button>)}</div>}</div>
      <select value={method} onChange={event => setMethod(event.target.value)}><option value="ALL">所有 Method</option>{['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'].map(item => <option key={item}>{item}</option>)}</select>
      <select value={status} onChange={event => setStatus(event.target.value)}><option value="ALL">所有状态码</option><option value="2">2xx 成功</option><option value="3">3xx 重定向</option><option value="4">4xx 客户端错误</option><option value="5">5xx 服务端错误</option></select>
      <div className="active-filters">{selectedDevices.map(id => <button key={id} onClick={() => toggleDevice(id)}>{devices.find(d => d.id === id)?.name}<X size={12} /></button>)}</div>
    </div>
    <div className="session-stats"><div><span>当前页请求</span><strong>{counts.all.toLocaleString()}</strong></div><div className="stat-green"><span>2xx 成功</span><strong>{counts.s2}</strong><small>{counts.all ? Math.round(counts.s2 / counts.all * 100) : 0}%</small></div><div className="stat-blue"><span>3xx 重定向</span><strong>{counts.s3}</strong></div><div className="stat-orange"><span>4xx 客户端错误</span><strong>{counts.s4}</strong></div><div className="stat-red"><span>5xx 服务端错误</span><strong>{counts.s5}</strong></div><div><span>分页状态</span><strong>{hasMore ? 'MORE' : 'END'}</strong></div></div>
    <div className="traffic-table-wrap panel">
      {selected.length > 0 && <div className="selection-bar"><b>已选择 {selected.length} 项</b><Button onClick={() => { void removeFlows(selected); setSelected([]) }}><Trash2 size={14} />删除</Button><Button onClick={() => { const flow = flows.find(f => f.id === selected[0]); if (flow) navigator.clipboard?.writeText(`https://${flow.host}${flow.path}`); notify('URL 已复制') }}><Copy size={14} />复制 URL</Button></div>}
      <div className="traffic-scroll"><table className="traffic-table"><thead><tr><th><input type="checkbox" checked={selected.length === filtered.length && filtered.length > 0} onChange={event => setSelected(event.target.checked ? filtered.map(f => f.id) : [])} /></th><th>#</th><th>状态</th><th>方法</th><th>HOST</th><th>URL / PATH</th><th>CONTENT TYPE</th><th>请求</th><th>响应</th><th>耗时</th><th>来源设备</th><th>时间 ↓</th></tr></thead><tbody>{filtered.map((flow, index) => { const device = devices.find(item => item.id === flow.deviceId); return <tr key={flow.id} className={inspecting?.id === flow.id ? 'active-row' : ''} onDoubleClick={() => void inspectFlow(flow)}><td onClick={event => event.stopPropagation()}><input type="checkbox" checked={selected.includes(flow.id)} onChange={() => setSelected(items => items.includes(flow.id) ? items.filter(id => id !== flow.id) : [...items, flow.id])} /></td><td className="muted">{String(index + 1).padStart(3, '0')}</td><td><span className={`status-code ${flow.status === null ? '' : `status-${Math.floor(flow.status / 100)}`}`}>{flow.status ?? flow.phase}</span></td><td><span className={`method ${methodClass[flow.method]}`}>{flow.method}</span></td><td className="host" onClick={() => void inspectFlow(flow)}>{flow.host}</td><td className="path" onClick={() => void inspectFlow(flow)} title={flow.path}>{flow.path}</td><td className="content-type">{flow.contentType ?? '—'}</td><td>{formatBytes(flow.requestSize)}</td><td>{flow.responseSize === null ? '—' : formatBytes(flow.responseSize)}</td><td className={flow.duration !== null && flow.duration > 1000 ? 'slow' : ''}>{flow.duration === null ? '—' : `${flow.duration} ms`}</td><td><span className="device-cell"><span className={`device-dot ${device?.online ? 'online' : ''}`} />{device?.name}</span></td><td className="time">{flow.time}</td></tr>})}</tbody></table>{filtered.length === 0 && <EmptyState title="没有匹配的请求" detail="调整筛选条件，或等待新的网络请求进入。" />}</div>
      <div className="table-footer"><span>已加载 <b>{filtered.length}</b> 条请求</span><Button onClick={() => void loadMore()} disabled={!hasMore || loadingMore}>{loadingMore ? '加载中…' : hasMore ? '加载更多' : '已加载全部'}</Button><span className={realtimeState === 'connected' && live ? 'live-pulse' : ''}>{loading ? '正在恢复快照' : !live ? '实时更新已暂停' : realtimeState === 'connected' ? '实时连接正常' : realtimeState === 'reconnecting' ? '实时连接重试中' : '实时连接中'}</span></div>
    </div>
    <Drawer open={Boolean(inspecting)} onClose={() => setInspecting(null)}>{inspecting && <Inspector flow={inspecting} />}</Drawer>
  </div>
}
