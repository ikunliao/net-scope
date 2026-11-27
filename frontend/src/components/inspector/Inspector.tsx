import { useState } from 'react'
import { Clock3, Copy, ExternalLink, Smartphone } from 'lucide-react'
import type { Flow } from '../../types'
import { useApp } from '../../stores/AppContext'
import { Badge, Button } from '../common/UI'

const tabs = ['Overview', 'Headers', 'Query Params', 'Request Body', 'Response Body', 'Timing', 'Raw']
const Code = ({ value }: { value: string }) => <pre className="code-block"><code>{value}</code></pre>
const Kv = ({ values }: { values: Record<string, string> }) => <div className="kv-table">{Object.entries(values).length ? Object.entries(values).map(([key, value]) => <div key={key}><b>{key}</b><span>{value}</span></div>) : <div className="kv-empty">此请求没有相关数据</div>}</div>

export function Inspector({ flow }: { flow: Flow }) {
  const [tab, setTab] = useState('Overview')
  const { devices, notify } = useApp()
  const device = devices.find(item => item.id === flow.deviceId)
  const url = flow.url
  const statusLabel = flow.status === null ? flow.phase : String(flow.status)
  const durationLabel = flow.duration === null ? '—' : `${flow.duration} ms`
  const timingDuration = flow.duration ?? 0
  const raw = `${flow.method} ${flow.path} ${flow.protocol}\nHost: ${flow.host}\n${Object.entries(flow.requestHeaders).map(([k, v]) => `${k}: ${v}`).join('\n')}\n\n${flow.requestBody ?? ''}\n\n${flow.protocol} ${statusLabel}\n${Object.entries(flow.responseHeaders).map(([k, v]) => `${k}: ${v}`).join('\n')}\n\n${flow.responseBody}`
  return <div className="inspector">
    <div className="inspector-head"><div><Badge tone="blue">{flow.method}</Badge><Badge tone={flow.status === null ? 'neutral' : flow.status >= 500 ? 'danger' : flow.status >= 400 ? 'warning' : 'success'}>{flow.status ?? flow.phase}</Badge></div><h2>{flow.host}</h2><p>{flow.path}</p><Button variant="ghost" onClick={() => { navigator.clipboard?.writeText(url); notify('完整 URL 已复制') }}><Copy size={15} />复制 URL</Button></div>
    <div className="inspector-meta"><span><Clock3 size={14} />{durationLabel}</span><span><Smartphone size={14} />{device?.name ?? flow.deviceIp}</span><span><ExternalLink size={14} />{flow.protocol}</span></div>
    <div className="tabs inspector-tabs">{tabs.map(item => <button className={tab === item ? 'active' : ''} key={item} onClick={() => setTab(item)}>{item}</button>)}</div>
    <div className="inspector-content">
      {tab === 'Overview' && <><h3>General</h3><Kv values={{ 'Request URL': url, Method: flow.method, Status: statusLabel, Protocol: flow.protocol, 'Client address': flow.clientIp }} /><h3>Transfer</h3><Kv values={{ 'Request size': `${flow.requestSize} B`, 'Response size': flow.responseSize === null ? '—' : `${flow.responseSize} B`, Duration: durationLabel, 'Content type': flow.contentType ?? '—' }} /></>}
      {tab === 'Headers' && <><h3>Request Headers</h3><Kv values={flow.requestHeaders} /><h3>Response Headers</h3><Kv values={flow.responseHeaders} /></>}
      {tab === 'Query Params' && <Kv values={flow.query} />}
      {tab === 'Request Body' && <Code value={flow.requestBody ?? '// This request has no body'} />}
      {tab === 'Response Body' && <Code value={flow.responseBody} />}
      {tab === 'Timing' && (timingDuration > 0 ? <div className="timing-list">{[['Total', timingDuration]].map(([name, value]) => <div key={String(name)}><span>{name}</span><i><em style={{ width: '100%' }} /></i><b>{value} ms</b></div>)}</div> : <div className="kv-empty">当前 Flow 没有耗时数据</div>)}
      {tab === 'Raw' && <Code value={raw} />}
    </div>
  </div>
}
