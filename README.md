# NetScope

局域网透明抓包管理平台。当前仓库按长期迭代边界拆分：

```text
netscope/
├── frontend/
├── backend/      # 未来 Go Backend，目前只有说明文件
├── host-agent/   # OpenWrt Go Agent
├── mitm/         # 当前开发阶段：mitmproxy 采集层
├── deploy/
└── docs/
```

## 当前阶段

当前只开发 `mitm/`：监听 mitmproxy HTTP 生命周期、生成 Flow ID、关联 Host Agent 设备信息、脱敏并序列化 Flow，通过可配置 transport 发送给未来 Go Backend。mitm 不提供 SQLite、查询 REST API 或业务 WebSocket。

Go Backend 尚未实现，因此 Compose 默认设置 `NETSCOPE_TRANSPORT_ENABLED=false`。透明代理和原始 `capture.mitm` 持久化可以独立运行。

## 启动前端

```bash
cd frontend
npm install
npm run dev
```

前端内部依赖方向为：`pages/components -> stores/hooks -> services -> mock 或真实 API`。详细说明见 `docs/architecture.md`。

mitm 构建、配置和测试见 `mitm/README.md`。
