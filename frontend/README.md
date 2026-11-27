# NetScope Frontend

NetScope 的 React + TypeScript Web 管理界面。设备、Flow REST 与 WebSocket 已接入 Go Backend；证书、Replay、系统设置与部分 Dashboard 指标仍保留原型边界。

## 启动

```bash
npm install
npm run dev
```

生产构建与类型检查：

```bash
npm run build
```

## Docker 正式部署

`frontend/Dockerfile` 使用 Node 多阶段构建和非 root Nginx 运行时。Compose 中 Frontend 使用 host 网络监听 `8088`，将同源 `/api`（包括 `/api/v1/ws` WebSocket Upgrade）转发到只监听 `127.0.0.1:9000` 的 Backend。生产构建不需要设置路由器 IP：浏览器始终使用当前页面的 Origin。

```sh
cd /mnt/data/projects/net-scope
docker compose -f deploy/docker-compose.yml build frontend
docker compose -f deploy/docker-compose.yml up -d frontend
```

访问 `http://<OpenWrt-LAN-IP>:8088/`。完整部署与验收见 `deploy/README.md`。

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

当前 `src/stores/AppContext.tsx` 管理 UI 状态，页面和 Store 统一调用 `src/services`。OpenAPI 生成类型位于 `src/types/generated/api.ts`，页面和组件不直接依赖传输 DTO。当前真实接入范围：

- `GET /api/v1/devices`、`POST/DELETE /api/v1/devices/{mac}/capture`
- `GET /api/v1/flows`、`GET /api/v1/flows/{id}`、`DELETE /api/v1/flows/{id}`、`WS /api/v1/ws`

证书、Replay、系统设置与部分 Dashboard 指标尚未接入真实 Backend，相关页面仍属于原型范围，不应视为成功的后端操作。

Flow 列表使用 Backend 游标分页，详情按需加载，删除使用单条 DELETE 并限制并发。
WebSocket 由 `src/services/realtime.ts` 独立管理，支持 `eventId` 去重、指数退避重连和未知事件忽略。
连接或重连成功后，前端会重新获取 REST 权威快照，并合并快照期间缓冲的实时 Flow；浏览器会自动响应 Backend 的协议级 Ping。
