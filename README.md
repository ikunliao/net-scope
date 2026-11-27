# NetScope

局域网透明抓包管理平台。当前仓库按长期迭代边界拆分：

```text
netscope/
├── frontend/
├── backend/      # Go Backend：设备、Flow、持久化与实时事件
├── host-agent/   # OpenWrt Go Agent
├── mitm/         # 当前开发阶段：mitmproxy 采集层
├── deploy/
└── docs/
```

## 当前阶段

Go Backend 已实现基础服务、Host Agent Client、Flow Ingestion、SQLite 与 Body 持久化、Flow REST API 和 WebSocket。`docs/api/openapi.yaml` 是唯一 API 契约，Frontend 类型由该规范生成。

Compose 已包含 Frontend、Backend 与 mitmproxy。Frontend 在 `8088` 提供同源 Web UI 和 `/api` 反向代理，Backend 与 Host Agent 均保持回环访问边界。部署和 Docker 验收步骤见 `deploy/README.md`。

## 启动前端

```bash
cd frontend
npm install
npm run dev
```

OpenWrt/iStoreOS 正式部署后访问：

```text
http://<OpenWrt-LAN-IP>:8088/
```

前端内部依赖方向为：`pages/components -> stores/hooks -> services -> OpenAPI DTO`。详细说明见 `docs/architecture.md`。

mitm 构建、配置和测试见 `mitm/README.md`。
