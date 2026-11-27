# mitm Flow 上报协议

本文描述 mitm 采集层发送给 Go Backend 的内部数据结构。正式契约位于 `docs/api/openapi.yaml` 的 `POST /internal/v1/flows`；当前 Backend 已实现校验、SQLite 幂等接收、Body 文件存储和 Flow 查询/删除 API。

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

mitm 当前提供可配置的 HTTP POST transport，Backend 接收地址为 `http://127.0.0.1:9000/internal/v1/flows`。该接口只允许回环客户端。Backend 会：

1. 根据 `id + phase` 幂等处理同一 Flow 的阶段更新。
2. 接受重复、乱序和缺少 `created` 的事件。
3. 校验 `schema_version`、UUIDv7、阶段语义、字段和 Body 大小。
4. 新事件返回 `202`，完全相同的重复事件返回 `200`，冲突事件返回 `409`。
5. SQLite 保存 Flow 元数据和阶段摘要，Body 内容保存到本地文件系统。
6. `GET /api/v1/flows`、`GET /api/v1/flows/{id}` 和 `DELETE /api/v1/flows/{id}` 提供查询与删除。某个 Flow 首次成功提交后，`GET /api/v1/ws` 发布一次 `flow.created`；重复阶段不会重复发布。事件包含唯一 `eventId`、UTC `occurredAt` 和与 REST 可合并的 Flow Summary payload。客户端应先建立 WebSocket 并缓冲事件，再获取 REST 权威快照，然后按 Flow ID 合并缓冲增量并用 `eventId` 去重；断线重连后重复该流程。每个客户端使用独立有界队列，慢客户端队列溢出只会断开自身，不会阻塞采集。服务端通过 Ping/Pong 检测连接并在断开时清理订阅。

更换 HTTP 为 Unix Socket 时，只需替换 `mitm/netscope/transport/`，不改变捕获与序列化模块。

## 隐私与大小限制

Header、Cookie、常见 token/API key/password 查询字段和 JSON/Form 字段在 mitm 内脱敏后再进入 transport。超限结构化 Body 整体省略；二进制 Body 受固定大小限制并以 base64 表示。日志不得输出 Header 或 Body 内容。
