# mitm Flow 上报协议

本文描述 mitm 采集层发送给未来 Go Backend 的内部数据结构，不代表当前已经存在 Backend、数据库或查询 API。正式 Backend 开发时应以该结构和 `docs/api/openapi.yaml` 为输入，再确定 ingestion 接口和持久化模型。

## Envelope

每个事件包含：

- `schema_version`：当前为 `1`。
- `phase`：`created`、`updated`、`completed` 或 `error`。
- `id`：UUIDv7，同一个 mitmproxy HTTPFlow 的所有阶段保持一致。
- `connection_id`：mitmproxy 客户端连接 ID。
- `device`：Host Agent 识别到设备时包含 MAC、IP 和名称，否则为 `null`。
- `client_ip/client_port`、`server_ip/server_port`。
- `request`、可为空的 `response`、`timing`、`tls`、`is_websocket` 和 `error`。

时间均为 UTC RFC3339。Body 元数据包括原始大小、Content-Type、实际采集大小、截断/安全省略标记，以及可选的 base64 内容。

## 生命周期语义

- `created`：请求 Header 到达，不复制 Body 字节。
- `updated`：响应 Header 到达。
- `completed`：响应完成，采集受大小限制的 Request/Response Body。
- `error`：已经形成 HTTPFlow，但请求处理失败。

TLS 握手失败属于连接事件，不伪造成 HTTP Flow。

## 传输边界

mitm 当前提供可配置的 HTTP POST transport，但默认禁用，因为 Go Backend 尚未实现。Future Backend 应：

1. 根据 `id + phase` 幂等处理同一 Flow 的阶段更新。
2. 校验 `schema_version` 和字段大小。
3. 自行负责数据库、Body 存储、查询 API 和 WebSocket。
4. 返回 `200`、`202` 或 `204` 表示接收成功。

更换 HTTP 为 Unix Socket 时，只需替换 `mitm/netscope/transport/`，不改变捕获与序列化模块。

## 隐私与大小限制

Header、Cookie、常见 token/API key/password 查询字段和 JSON/Form 字段在 mitm 内脱敏后再进入 transport。超限结构化 Body 整体省略；二进制 Body 受固定大小限制并以 base64 表示。日志不得输出 Header 或 Body 内容。
