# NetScope Architecture

## Frontend dependency direction

`pages/components -> stores/hooks -> services -> mock or Go API`

页面和组件不得直接导入 `src/mock`。Mock 数据只由服务层读取。接入真实 Go API 时，保持服务函数签名不变，将 `services` 内部实现替换为 HTTP 或 WebSocket 调用。

## API contract

`docs/api/openapi.yaml` 是传输数据模型的唯一来源。前端使用 `openapi-typescript` 生成 `frontend/src/types/generated/api.ts`，并从 `src/types/contracts.ts` 导出有业务名称的 DTO。页面使用的 `DeviceViewModel`、`FlowViewModel` 只负责展示，由 service 完成 DTO 转换，不能作为后端 API 契约。

## Planned runtime boundary

- Frontend：展示、筛选和用户操作。
- Backend：统一 HTTP/WebSocket API、持久化和权限控制。
- Host Agent：受限地管理 OpenWrt 网络规则与系统资源。
- MITM：捕获并标准化 HTTP/HTTPS 会话。
