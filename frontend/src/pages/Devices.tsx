import { useRef, useState } from 'react'
import { Activity, ArrowDown, ArrowUp, ChevronRight, CircleOff, Laptop, Pencil, RadioTower, Search, ShieldCheck, Smartphone, Tablet, Wifi } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { Badge, Button, PageTitle } from '../components/common/UI'
import { useApp } from '../stores/AppContext'
import type { DeviceType } from '../types'
import { deviceService } from '../services'
import type { Device } from '../types'

const deviceIcons: Record<DeviceType, typeof Smartphone> = { phone: Smartphone, tablet: Tablet, windows: Laptop, mac: Laptop, linux: Laptop, unknown: Wifi }

type FilterMode = 'all' | 'online' | 'capturing' | 'offline'
type SortMode = 'default' | 'name' | 'ip'

function ipToNum(ip: string): number {
  return ip.split('.').reduce((acc, n) => acc * 256 + Number(n), 0)
}

export function Devices({ policyMode = false }: { policyMode?: boolean }) {
  const { devices, toggleCapture, renameDevice, notify } = useApp()
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState<FilterMode>('all')
  const [sort, setSort] = useState<SortMode>('default')
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [allowlisted, setAllowlisted] = useState<Set<string>>(new Set())
  const navigate = useNavigate()
  const renameInputRef = useRef<HTMLInputElement>(null)

  const online = devices.filter(d => d.online).length
  const captured = devices.filter(d => d.captureStatus === 'active').length
  const offline = devices.length - online

  if (policyMode) return (
    <div>
      <PageTitle title="抓包策略" description="配置设备流量如何进入透明代理与解密流程" />
      <div className="policy-layout">
        <section className="panel policy-card">
          <div className="card-head"><div><h3>默认设备策略</h3><p>新发现设备默认只观察，不自动解密 HTTPS</p></div><Badge tone="blue">推荐</Badge></div>
          <div className="radio-options">
            <label><input type="radio" name="policy" defaultChecked /><span><b>仅监测</b><small>发现设备并统计流量，不进入透明代理</small></span></label>
            <label><input type="radio" name="policy" /><span><b>自动抓包</b><small>在线设备自动进入 HTTP/HTTPS 捕获流程</small></span></label>
            <label><input type="radio" name="policy" /><span><b>完全忽略</b><small>不记录新设备的任何会话或指标</small></span></label>
          </div>
        </section>
        <section className="panel policy-card">
          <div className="card-head"><div><h3>协议绕过</h3><p>减少不兼容协议对设备联网的影响</p></div></div>
          {['QUIC / HTTP3 自动降级', '绕过证书锁定失败域名', '忽略局域网广播与组播', '保留 WebSocket 长连接'].map((label, index) => (
            <div className="setting-row" key={label}>
              <span><b>{label}</b><small>{index === 0 ? '通过阻断 UDP/443 回退至 HTTPS' : '应用于所有已捕获设备'}</small></span>
              <label className="switch"><input type="checkbox" defaultChecked={index !== 1} /><i /></label>
            </div>
          ))}
        </section>
      </div>
    </div>
  )

  const filtered = devices.filter(d => {
    const term = search.toLowerCase()
    const matchSearch = !term || `${d.name} ${d.ip} ${d.mac}`.toLowerCase().includes(term)
    const matchFilter =
      filter === 'all' ? true :
      filter === 'online' ? d.online :
      filter === 'capturing' ? d.captureStatus === 'active' :
      !d.online
    return matchSearch && matchFilter
  })

  const sorted = [...filtered].sort((a, b) => {
    if (sort === 'name') return a.name.localeCompare(b.name, 'zh-CN')
    if (sort === 'ip') return ipToNum(a.ip) - ipToNum(b.ip)
    return b.lastActive.localeCompare(a.lastActive)
  })

  function startRename(device: Device) {
    setRenamingId(device.id)
    setRenameValue(device.name)
    setTimeout(() => renameInputRef.current?.focus(), 0)
  }

  function commitRename(device: Device) {
    const name = renameValue.trim() || device.name
    void renameDevice(device.id, name)
    setRenamingId(null)
  }

  function toggleAllowlist(device: Device) {
    setAllowlisted(prev => {
      const next = new Set(prev)
      if (next.has(device.id)) {
        next.delete(device.id)
        notify(`已移出白名单：${device.name}`)
      } else {
        next.add(device.id)
        void deviceService.addDeviceToAllowlist(device.id).then(r => notify(r.message))
      }
      return next
    })
  }

  const filterChips: { key: FilterMode; label: string; count: number }[] = [
    { key: 'all', label: '全部', count: devices.length },
    { key: 'online', label: '在线', count: online },
    { key: 'capturing', label: '抓包中', count: captured },
    { key: 'offline', label: '离线', count: offline },
  ]

  return (
    <div>
      <PageTitle
        title="设备列表"
        description={`${devices.length} 台局域网设备 · ${online} 台在线 · 逐行查看状态并直接接管抓包`}
        actions={<Button variant="primary" onClick={() => void deviceService.scanDevices().then(r => notify(r.message))}><Wifi size={15} />扫描新设备</Button>}
      />

      {/* Stats */}
      <div className="dl-summary">
        <div className="dl-stat m-green">
          <div className="dl-stat-ico"><Wifi size={17} /></div>
          <div className="dl-stat-body">
            <span>在线设备</span>
            <strong>{online}<small>/ {devices.length}</small></strong>
            <p>LAN 192.168.1.0/24</p>
          </div>
        </div>
        <div className="dl-stat m-blue">
          <div className="dl-stat-ico"><RadioTower size={17} /></div>
          <div className="dl-stat-body">
            <span>正在抓包</span>
            <strong>{captured}<small>台</small></strong>
            <p>透明代理已接管</p>
          </div>
        </div>
        <div className="dl-stat m-orange">
          <div className="dl-stat-ico"><CircleOff size={17} /></div>
          <div className="dl-stat-body">
            <span>离线设备</span>
            <strong>{offline}<small>台</small></strong>
            <p>过去 24 小时</p>
          </div>
        </div>
        <div className="dl-stat m-purple">
          <div className="dl-stat-ico"><Activity size={17} /></div>
          <div className="dl-stat-body">
            <span>已发现设备</span>
            <strong>{devices.length}<small>台</small></strong>
            <p>已识别厂商</p>
          </div>
        </div>
      </div>

      {/* Toolbar */}
      <div className="dl-toolbar">
        <label className="dl-search">
          <Search size={15} />
          <input value={search} onChange={e => setSearch(e.target.value)} placeholder="搜索设备名称、IP 或 MAC…" />
          <kbd>Ctrl K</kbd>
        </label>

        <div className="dl-chips">
          {filterChips.map(chip => (
            <button key={chip.key} className={`dl-chip${filter === chip.key ? ' active' : ''}`} onClick={() => setFilter(chip.key)}>
              {chip.key === 'online' && <i className="dl-dot on" />}
              {chip.key === 'capturing' && <i className="dl-dot cap" />}
              {chip.key === 'offline' && <i className="dl-dot" />}
              {chip.label} <b>{chip.count}</b>
            </button>
          ))}
        </div>

        <div className="dl-toolbar-right">
          <label className="dl-sort">
            <select value={sort} onChange={e => setSort(e.target.value as SortMode)}>
              <option value="default">最近活动优先</option>
              <option value="name">名称 A → Z</option>
              <option value="ip">IP 升序</option>
            </select>
          </label>
        </div>
      </div>

      {/* Rows */}
      <div className="dl-rows">
        {sorted.length === 0 && (
          <div className="dl-empty">
            <b>没有匹配的设备</b>
            试试更换关键词，或切换到「全部」筛选。
          </div>
        )}
        {sorted.map(device => {
          const Icon = deviceIcons[device.type]
          const isCapturing = device.captureStatus === 'active'
          const isBusy = device.captureStatus === 'applying' || device.captureStatus === 'disabling' || device.capturePending
          const isFailed = device.captureStatus === 'failed'
          const rowClass = ['dl-row', isCapturing ? 'is-capturing' : '', isBusy ? 'is-busy' : '', isFailed ? 'is-failed' : '', !device.online ? 'is-offline' : ''].filter(Boolean).join(' ')
          const isAllowlisted = allowlisted.has(device.id)

          return (
            <article className={rowClass} key={device.id}>
              {/* Device name + status */}
              <div className="dl-cell dl-dev">
                <span className="dl-dev-icon">
                  <Icon size={18} />
                  <span className={device.online ? 'on' : ''} />
                </span>
                <div className="dl-dev-text">
                  {renamingId === device.id
                    ? <input
                        ref={renameInputRef}
                        className="dl-rename-input"
                        value={renameValue}
                        maxLength={32}
                        onChange={e => setRenameValue(e.target.value)}
                        onBlur={() => commitRename(device)}
                        onKeyDown={e => {
                          if (e.key === 'Enter') { e.currentTarget.blur() }
                          else if (e.key === 'Escape') { setRenamingId(null) }
                        }}
                      />
                    : <b onDoubleClick={() => startRename(device)}>{device.name}</b>
                  }
                  <small><em className={device.online ? 'st-on' : 'st-off'}>{device.online ? '在线' : '离线'}</em> · {device.vendor}</small>
                </div>
              </div>

              {/* IP */}
              <div className="dl-cell dl-meta dl-ip">
                <span>IP 地址</span>
                <b className="mono" title={device.ip}>{device.ip}</b>
              </div>

              {/* MAC */}
              <div className="dl-cell dl-meta dl-mac">
                <span>MAC 地址</span>
                <b className="mono">{device.mac}</b>
              </div>

              {/* Capture */}
              <div className="dl-cell dl-cap">
                <span className="dl-cap-orb"><RadioTower size={16} /></span>
                <span className="dl-cap-text">
                  <b>{captureLabel(device.captureStatus, device.capturePending)}</b>
                  <small title={captureDetail(device)}>{captureDetail(device)}</small>
                </span>
                <label className="switch">
                  <input
                    type="checkbox"
                    checked={isCapturing}
                    disabled={!device.online || isBusy}
                    onChange={() => void toggleCapture(device.id)}
                  />
                  <i />
                </label>
              </div>

              {/* Traffic */}
              <div className="dl-cell dl-traffic">
                <div className="dl-tline">
                  <ArrowUp size={11} className="up" /><span>上传</span>
                  <b className="mono">{device.upload.toFixed(1)}</b><em>Mbps</em>
                </div>
                <div className="dl-tline">
                  <ArrowDown size={11} className="down" /><span>下载</span>
                  <b className="mono">{device.download.toFixed(1)}</b><em>Mbps</em>
                </div>
              </div>

              {/* Last active */}
              <div className="dl-cell dl-meta dl-last">
                <span>最近活动</span>
                <b className="mono">{device.lastActive}</b>
              </div>

              {/* Actions */}
              <div className="dl-cell dl-act">
                <button className="dl-ico" title="重命名" onClick={() => startRename(device)}>
                  <Pencil size={14} />
                </button>
                <button className={`dl-ico${isAllowlisted ? ' is-on' : ''}`} title={isAllowlisted ? '已在白名单，点击移出' : '加入白名单'} onClick={() => toggleAllowlist(device)}>
                  <ShieldCheck size={14} />
                </button>
                <button className="dl-detail" onClick={() => navigate(`/devices/${device.id}`)}>
                  详情<ChevronRight size={13} />
                </button>
              </div>
            </article>
          )
        })}
      </div>

      {/* Footer */}
      <div className="dl-foot">
        共 <b>{devices.length}</b> 台设备<span className="dl-sep">·</span>
        在线 <b>{online}</b><span className="dl-sep">·</span>
        抓包中 <b>{captured}</b>
        <div className="dl-foot-right">
          <span className="dl-live">自动刷新</span>
        </div>
      </div>
    </div>
  )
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
