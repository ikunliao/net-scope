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

当前 `src/stores/AppContext.tsx` 管理 UI 状态，页面和 Store 统一调用 `src/services`。`src/mock` 只作为服务层的数据源，页面和组件不直接依赖 Mock。接入后端时，只需替换服务函数内部实现：

- `GET /api/v1/devices`、`PATCH /api/v1/devices/:id/capture`
- `GET /api/v1/flows`、`WS /api/v1/flows/stream`
- `GET /api/v1/flows/:id`、`POST /api/v1/replay`
- `GET /api/v1/certificates/ca`、`POST /api/v1/certificates/regenerate`
- `GET /api/v1/system/metrics`、`GET/PATCH /api/v1/settings`

mitmproxy 的流量事件建议由 Go 服务标准化后通过 WebSocket 推送，前端不要直接连接抓包引擎。
