import type { Flow, HttpMethod } from '../types'

const hosts = [
  ['api.github.com', '/repos/openai/openai-node/issues?state=open', 'application/json'],
  ['github.com', '/assets/app-shell-9d281.css', 'text/css'],
  ['www.googleapis.com', '/discovery/v1/apis?name=drive', 'application/json'],
  ['firebaseinstallations.googleapis.com', '/v1/projects/lan-capture/installations', 'application/json'],
  ['accounts.google.com', '/o/oauth2/v2/auth?client_id=web', 'text/html'],
  ['example.com', '/api/v2/profile', 'application/json'],
  ['api.lan-capture.dev', '/v1/devices/status', 'application/json'],
  ['cdn.jsdelivr.net', '/npm/lucide-static@0.468/icons/activity.svg', 'image/svg+xml'],
  ['avatars.githubusercontent.com', '/u/9919?v=4', 'image/png'],
  ['www.google.com', '/generate_204', 'text/plain'],
  ['clientservices.googleapis.com', '/chromiumsync/v1/get_updates', 'application/json'],
  ['api.example.net', '/orders/849201/confirm', 'application/json'],
] as const
const methods: HttpMethod[] = ['GET', 'GET', 'POST', 'GET', 'PUT', 'PATCH', 'DELETE', 'OPTIONS']
const statuses = [200, 200, 201, 204, 301, 304, 400, 401, 403, 404, 429, 500, 502]

const responseFor = (status: number, index: number) => status >= 400
  ? JSON.stringify({ error: status === 401 ? 'Unauthorized' : status === 404 ? 'Resource not found' : 'Upstream request failed', status, requestId: `req_${index.toString(16)}` }, null, 2)
  : JSON.stringify({ ok: true, data: { id: index + 1, name: `resource-${index + 1}`, synchronized: true }, meta: { cached: status === 304 } }, null, 2)

export const makeFlow = (index: number): Flow => {
  const [host, path, contentType] = hosts[index % hosts.length]
  const status = statuses[(index * 5 + 2) % statuses.length]
  const method = methods[(index * 3) % methods.length]
  const deviceId = ['d1', 'd3', 'd1', 'd2'][index % 4]
  const seconds = (index * 7) % 60
  return {
    id: `flow-${index + 1}`, status, method, host, path, contentType,
    requestSize: 320 + ((index * 811) % 9200), responseSize: 840 + ((index * 3491) % 104000),
    duration: 28 + ((index * 137) % 1850), deviceId, protocol: index % 3 === 0 ? 'HTTP/2' : 'HTTP/1.1',
    time: `14:${String(39 - Math.floor(index / 8)).padStart(2, '0')}:${String(59 - seconds).padStart(2, '0')}.${String((index * 37) % 999).padStart(3, '0')}`,
    requestHeaders: { Accept: contentType.includes('json') ? 'application/json' : '*/*', 'User-Agent': deviceId === 'd3' ? 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)' : 'okhttp/4.12.0', Host: host, 'Accept-Encoding': 'gzip, br' },
    responseHeaders: { 'Content-Type': contentType, 'Cache-Control': index % 2 ? 'private, max-age=0' : 'public, max-age=3600', Server: index % 3 ? 'cloudflare' : 'Google Frontend', 'X-Request-Id': `req_${(index + 8842).toString(16)}` },
    query: path.includes('?') ? Object.fromEntries(new URLSearchParams(path.split('?')[1])) : {},
    requestBody: ['POST', 'PUT', 'PATCH'].includes(method) ? JSON.stringify({ deviceId, action: 'synchronize', timestamp: '2026-11-26T06:39:22.129Z' }, null, 2) : undefined,
    responseBody: contentType === 'text/html' ? '<!doctype html>\n<html><head><title>Example</title></head><body>Request completed</body></html>' : responseFor(status, index),
  }
}

export const initialFlows: Flow[] = Array.from({ length: 44 }, (_, index) => makeFlow(index))
