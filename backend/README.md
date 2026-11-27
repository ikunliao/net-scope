# NetScope Backend

## OpenAPI 一致性

`docs/api/openapi.yaml` 是唯一 API 规范。Backend 不维护副本；手写 Go 边界类型由 `internal/contract` 契约测试约束，Frontend 类型直接从同一规范生成。

```bash
go test ./internal/contract
cd ../frontend
npm run api:generate
npm run api:check
```

NetScope 的 Go 核心业务后端。当前已包含基础设施、Host Agent Client、Flow 持久化/API 与 WebSocket 实时增量；证书、系统状态和 Replay 等模块将在后续阶段按 `../docs/api/openapi.yaml` 实现。

传输层 DTO 和 Handler 必须以 `../docs/api/openapi.yaml` 为唯一契约源。Backend 内不维护第二份 OpenAPI 文档。领域模型可以独立设计，但进入或离开 HTTP/WebSocket 边界时必须转换为契约类型。

## 当前能力

- YAML 与环境变量配置，优先级为环境变量、YAML、默认值。
- JSON 结构化日志、请求 ID、访问日志和 panic 恢复。
- RFC 7807 错误响应基础类型。
- `GET /healthz` 进程健康检查。
- 独立 Host Agent Client，默认连接 `http://127.0.0.1:9080`，支持设备列表、健康检查和设备抓包启停。
- `/api/v1/devices` 设备列表、过滤和游标分页。
- `/api/v1/devices/{mac}/capture` 抓包启停，并保留 Host Agent 503 响应中的真实 `captureState`。
- `POST /internal/v1/flows` 接收现有 mitm schema v1 生命周期事件。接口只允许回环客户端。
- 根据 `Flow ID + phase` 幂等处理重复、乱序和缺少 `created` 的上报；冲突事件返回 409。
- 校验 UUIDv7、连接信息、阶段语义、Header/Query 类型、时间和受限 Base64 Body。
- `GET /api/v1/ws` 提供 `flow.created` 与 `capture.state_changed` 实时增量；每条事件具有唯一 `eventId` 和 UTC `occurredAt`。
- 每个 WebSocket 客户端使用独立有界队列；队列溢出时只断开该慢客户端，不阻塞 Ingestion。
- 服务端定时 Ping，客户端 Pong/断开由读循环处理并清理订阅。
- 收到 SIGINT 或 SIGTERM 后关闭实时订阅并执行有超时的优雅关闭。
- 多阶段、非 root Docker 镜像。

WebSocket 模块按职责拆分为：

~~~text
internal/websocket/
├── hub.go      # 广播、订阅和慢客户端淘汰
├── client.go   # 连接读写、Ping/Pong 和断开清理
└── event.go    # 事件契约、eventId、UTC 时间和 Flow 事件投影
~~~

`/healthz` 是部署探针，不属于公共 `/api/v1` 业务 API。

## 本地运行

要求 Go 1.23 或更高版本。

```sh
go run ./cmd/server
```

使用配置文件：

```sh
go run ./cmd/server -config ./configs/config.yaml.example
```

也可以设置 `NETSCOPE_CONFIG`。支持以下环境变量：

- `NETSCOPE_SERVER_ADDRESS`
- `NETSCOPE_SERVER_READ_TIMEOUT`
- `NETSCOPE_SERVER_WRITE_TIMEOUT`
- `NETSCOPE_SERVER_IDLE_TIMEOUT`
- `NETSCOPE_SERVER_SHUTDOWN_TIMEOUT`
- `NETSCOPE_LOG_LEVEL`
- `NETSCOPE_AGENT_BASE_URL`，仅允许回环地址。
- `NETSCOPE_AGENT_TIMEOUT`
- `NETSCOPE_INGESTION_MAX_REQUEST_BYTES`
- `NETSCOPE_INGESTION_MAX_BODY_BYTES`
- `NETSCOPE_DATABASE_PATH`
- `NETSCOPE_BODY_PATH`
- `NETSCOPE_WS_CLIENT_QUEUE_SIZE`
- `NETSCOPE_WS_PING_INTERVAL`
- `NETSCOPE_WS_WRITE_TIMEOUT`

## 验证

```sh
go build ./...
go test ./...
go vet ./...
```

容器运行时将在后续 Compose 阶段使用 host 网络，以便在不改变 Host Agent 回环访问限制的前提下连接 `127.0.0.1:9080`：

```sh
docker build -t netscope-backend ./backend
docker run --rm --network host \
  -v /mnt/data/projects/net-scope/data/backend:/data \
  netscope-backend
```

宿主机挂载目录需要允许容器内 `netscope` 用户写入。不要把数据库或 Body 保存在容器临时层。

Backend 启动时不会主动访问 Host Agent；设备 API 收到请求时才连接配置的 Agent 地址。Backend 启动时会打开 SQLite、执行迁移并检查 Body 目录。

阶段 2 的自动化验收使用本地 Mock Host Agent，覆盖 200、404、503、超时和不可达场景。实际 OpenWrt 联调尚未执行，部署后仍需使用真实 `127.0.0.1:9080` 完成验收。`/healthz` 只表示 Backend 进程存活；Host Agent 健康详情由 Client 提供给后续系统状态服务，Agent 临时离线不会让容器健康检查误判 Backend 进程。

## Flow Ingestion

现有 mitm 可将 transport URL 设置为：

```text
http://127.0.0.1:9000/internal/v1/flows
```

新事件返回 `202`，相同 `id + phase` 和内容的重复事件返回 `200`。同一阶段内容冲突或同一 Flow 出现两个不同终态时返回 `409`。错误响应不会回显 Header 或 Body。

阶段 4 已将幂等状态和 Flow 元数据迁移到 SQLite，并将 Request/Response Body 保存到本地文件系统。支持：

- `GET /api/v1/flows`：设备 MAC、Method、状态码类别、Host、时间范围筛选和游标分页。
- `GET /api/v1/flows/{id}`：Flow、Header、Query 和受限 Body 详情。
- `DELETE /api/v1/flows/{id}`：数据库记录和 Body 文件同步删除。

默认持久化位置是 `./data/netscope.db` 和 `./data/bodies`。部署时必须把整个 `data` 目录映射到持久化卷。SQLite 使用 WAL、外键、5 秒 busy timeout 和 `synchronous=NORMAL`。Body 路径完全由 Backend 生成，不接受客户端路径。

WebSocket 只传递增量事件，不承担历史补发。客户端首次连接或断线重连时，应先建立 `/api/v1/ws` 并缓冲收到的事件，再调用 REST Flow 列表获取权威快照，随后按 Flow ID 合并缓冲增量并用 `eventId` 去重；这样可覆盖建立快照期间产生的新 Flow。`flow.created.payload.id` 可直接与 REST Flow ID 合并。当前不伪造 `system.stats`，也不在没有可靠设备变化源时主动发布 `device.updated`。

真实 mitm/OpenWrt Docker volume 权限、持久化挂载和跨设备 WebSocket 联调尚未执行。
