import { useState } from 'react'
import { Clock3, Code2, RotateCcw, Save, Send } from 'lucide-react'
import { Badge, Button, PageTitle } from '../components/common/UI'
import { useApp } from '../stores/AppContext'
import { replayService } from '../services'
import type { HttpMethod } from '../types'
import type { ReplayResponse } from '../types/api'

export function Replay() {
  const { notify } = useApp()
  const [method, setMethod] = useState<HttpMethod>('POST'); const [url, setUrl] = useState('https://api.github.com/graphql'); const [body, setBody] = useState('{\n  "query": "{ viewer { login name } }"\n}'); const [headers, setHeaders] = useState('Accept: application/json\nContent-Type: application/json\nAuthorization: Bearer ••••••••••••'); const [sending, setSending] = useState(false); const [response, setResponse] = useState<ReplayResponse | null>(null)
  const send = async () => { setSending(true); setResponse(null); const result = await replayService.replayRequest({ method, url, protocol: 'HTTP/2', headers, body }); setSending(false); setResponse(result); notify('模拟请求已完成') }
  const request = { method, url, protocol: 'HTTP/2' as const, headers, body }
  return <div><PageTitle title="请求重放" description="编辑并重放 HTTP 请求，快速验证接口行为" actions={<><Button onClick={() => void replayService.saveReplayRequest(request).then(result => notify(result.message))}><Save size={15} />保存请求</Button><Button variant="primary" onClick={send} disabled={sending}><Send size={15} />{sending ? '发送中…' : '发送请求'}</Button></>} />
    <div className="composer-grid"><section className="panel composer"><div className="composer-url"><select value={method} onChange={e => setMethod(e.target.value as HttpMethod)}><option>GET</option><option>POST</option><option>PUT</option><option>PATCH</option><option>DELETE</option></select><input value={url} onChange={e => setUrl(e.target.value)} /><select defaultValue="HTTP/2"><option>HTTP/2</option><option>HTTP/1.1</option></select></div><div className="tabs"><button className="active">Headers</button><button>Query Params</button><button>Body</button><button>Auth</button></div><label className="editor-label">REQUEST HEADERS<textarea value={headers} onChange={e => setHeaders(e.target.value)} spellCheck={false} /></label><label className="editor-label">REQUEST BODY · JSON<textarea className="body-editor" value={body} onChange={e => setBody(e.target.value)} spellCheck={false} /></label><div className="composer-footer"><span>{body.length} bytes</span><Button onClick={() => { setMethod('GET'); setUrl(''); setBody(''); setResponse(null) }}><RotateCcw size={14} />Reset</Button></div></section><section className="panel response-panel"><div className="response-head"><div><h3>Response</h3>{response && <><Badge tone="success">{response.status} {response.statusText}</Badge><span><Clock3 size={14} />{response.duration} ms</span></>}</div><Code2 size={18} /></div>{sending ? <div className="response-loading"><i /><span>Waiting for response…</span></div> : response ? <><div className="response-meta"><span>HTTP/2</span><span>{response.contentType}</span><span>{(response.size / 1000).toFixed(2)} KB</span></div><pre className="code-block response-code">{response.body}</pre></> : <div className="response-empty"><Send size={28} /><h3>准备发送请求</h3><p>响应的状态、Headers 和 Body 将显示在这里。</p></div>}</section></div>
  </div>
}
