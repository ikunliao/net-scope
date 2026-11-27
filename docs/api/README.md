# NetScope API Contract

`openapi.yaml` 是前端、Go Backend、Host Agent 和 MITM 适配层的数据契约唯一来源。任何字段或接口变更应先修改规范，再重新生成类型和服务端代码。

## 抓包状态语义

- `enabled` 表示用户期望状态。
- `applying` 表示后端正在应用防火墙规则或等待代理就绪。
- `active` 必须同时满足 `firewallRuleApplied=true` 和 `proxyReady=true`。
- `disabling` 表示正在撤销规则。
- `inactive` 表示流量已经不再进入代理。
- `failed` 表示状态收敛失败，`error` 提供原因。

开启和关闭接口采用收敛后响应。后端不得因为命令已经提交就返回 `active`。如果等待超时，应返回 `503 application/problem+json`，并在 `captureState` 中返回实际状态。

## 类型生成

前端执行：

```bash
npm run api:generate
```

生成文件不可手工编辑。Frontend 类型由该规范生成。Go Backend 当前保留手写边界 DTO，并由 `backend/internal/contract` 的自动化契约测试直接读取同一规范，校验公开路由、JSON 字段、required 声明和未实现接口行为。领域模型可以独立于传输模型。

修改公开 API 后必须运行 Backend 契约测试、`npm run api:generate` 和 `npm run api:check`。

## WebSocket

OpenAPI 本身没有完整的 WebSocket 描述能力，因此 `/ws` 使用 `x-websocket-events` 扩展声明事件联合类型。断线重连后，客户端必须通过 REST 重新获取快照，不能假设事件流完整。
