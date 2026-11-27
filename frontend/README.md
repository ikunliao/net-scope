# NetScope Frontend

LAN Capture 的高保真前端原型。项目使用 React、TypeScript、Vite、Tailwind CSS、Lucide、Recharts 和本地 Mock 数据，不连接真实 OpenWrt、Go API 或 mitmproxy。

## 启动

```bash
npm install
npm run dev
```

生产构建与类型检查：

```bash
npm run build
```

## 页面

- 实时会话、请求历史与 Inspector
- 设备管理、设备详情与抓包策略
- 请求重放 Composer
- CA 证书与安装指南
- 系统概览与存储管理
- 系统设置

## 后端接入边界

统一 HTTP Client 位于 `src/services/http.ts`。默认使用同源 `/api/v1`，可通过
`VITE_NETSCOPE_API_BASE_URL` 覆盖。Client 统一处理请求超时、主动取消、
Problem 响应、Capture 503 中的 `captureState`、204 以及 JSON、文本和二进制响应。
页面和组件不得直接调用 `fetch`。开发环境可在 `.env.local` 设置 `NETSCOPE_BACKEND_TARGET=http://路由器地址:9000`，由 Vite 同源代理 `/api` 和 WebSocket。

当前 `src/stores/AppContext.tsx` 管理 UI 状态，页面和 Store 统一调用 `src/services`。`src/mock` 只作为服务层的数据源，页面和组件不直接依赖 Mock。接入后端时，只需替换服务函数内部实现：

- `GET /api/v1/devices`、`POST/DELETE /api/v1/devices/{mac}/capture`
- `GET /api/v1/flows`、`GET /api/v1/flows/{id}`、`DELETE /api/v1/flows/{id}`、`WS /api/v1/ws`
- `GET /api/v1/flows/:id`、`POST /api/v1/replay`
- `GET /api/v1/certificates/ca`、`POST /api/v1/certificates/regenerate`
- `GET /api/v1/system/metrics`、`GET/PATCH /api/v1/settings`

Flow 列表使用 Backend 游标分页，详情按需加载，删除使用单条 DELETE 并限制并发。
WebSocket 由 `src/services/realtime.ts` 独立管理，支持 `eventId` 去重、指数退避重连和未知事件忽略。
连接或重连成功后，前端会重新获取 REST 权威快照，并合并快照期间缓冲的实时 Flow；浏览器会自动响应 Backend 的协议级 Ping。
