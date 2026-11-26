import { useState } from 'react'
import { Clock3, Copy, ExternalLink, Smartphone } from 'lucide-react'
import type { Flow } from '../../types'
import { useApp } from '../../stores/AppContext'
import { Badge, Button } from '../common/UI'

const tabs = ['Overview', 'Headers', 'Query Params', 'Request Body', 'Response Body', 'Cookies', 'Timing', 'Raw']
const Code = ({ value }: { value: string }) => <pre className="code-block"><code>{value}</code></pre>
const Kv = ({ values }: { values: Record<string, string> }) => <div className="kv-table">{Object.entries(values).length ? Object.entries(values).map(([key, value]) => <div key={key}><b>{key}</b><span>{value}</span></div>) : <div className="kv-empty">此请求没有相关数据</div>}</div>

export function Inspector({ flow }: { flow: Flow }) {
  const [tab, setTab] = useState('Overview')
  const { devices, notify } = useApp()
  const device = devices.find(item => item.id === flow.deviceId)
  const url = `https://${flow.host}${flow.path}`
  const raw = `${flow.method} ${flow.path} ${flow.protocol}\nHost: ${flow.host}\n${Object.entries(flow.requestHeaders).map(([k, v]) => `${k}: ${v}`).join('\n')}\n\n${flow.requestBody ?? ''}\n\n${flow.protocol} ${flow.status}\n${Object.entries(flow.responseHeaders).map(([k, v]) => `${k}: ${v}`).join('\n')}\n\n${flow.responseBody}`
  return <div className="inspector">
    <div className="inspector-head"><div><Badge tone="blue">{flow.method}</Badge><Badge tone={flow.status >= 500 ? 'danger' : flow.status >= 400 ? 'warning' : 'success'}>{flow.status}</Badge></div><h2>{flow.host}</h2><p>{flow.path}</p><Button variant="ghost" onClick={() => { navigator.clipboard?.writeText(url); notify('完整 URL 已复制') }}><Copy size={15} />复制 URL</Button></div>
    <div className="inspector-meta"><span><Clock3 size={14} />{flow.duration} ms</span><span><Smartphone size={14} />{device?.name}</span><span><ExternalLink size={14} />{flow.protocol}</span></div>
    <div className="tabs inspector-tabs">{tabs.map(item => <button className={tab === item ? 'active' : ''} key={item} onClick={() => setTab(item)}>{item}</button>)}</div>
    <div className="inspector-content">
      {tab === 'Overview' && <><h3>General</h3><Kv values={{ 'Request URL': url, Method: flow.method, Status: String(flow.status), Protocol: flow.protocol, 'Remote address': '142.250.71.202:443' }} /><h3>Transfer</h3><Kv values={{ 'Request size': `${flow.requestSize} B`, 'Response size': `${flow.responseSize} B`, Duration: `${flow.duration} ms`, 'Content type': flow.contentType }} /></>}
      {tab === 'Headers' && <><h3>Request Headers</h3><Kv values={flow.requestHeaders} /><h3>Response Headers</h3><Kv values={flow.responseHeaders} /></>}
      {tab === 'Query Params' && <Kv values={flow.query} />}
      {tab === 'Request Body' && <Code value={flow.requestBody ?? '// This request has no body'} />}
      {tab === 'Response Body' && <Code value={flow.responseBody} />}
      {tab === 'Cookies' && <Kv values={{ session_hint: '••••••••••••••••', locale: 'zh-CN', consent: 'granted' }} />}
      {tab === 'Timing' && <div className="timing-list">{[['Queueing', 4], ['DNS lookup', 12], ['TCP connection', 26], ['TLS handshake', 43], ['Waiting (TTFB)', Math.max(flow.duration - 112, 30)], ['Content download', 27]].map(([name, value]) => <div key={String(name)}><span>{name}</span><i><em style={{ width: `${Math.min(Number(value) / flow.duration * 100, 100)}%` }} /></i><b>{value} ms</b></div>)}</div>}
      {tab === 'Raw' && <Code value={raw} />}
    </div>
  </div>
}
