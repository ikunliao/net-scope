# Backend

Go API 服务目录。后续负责设备、会话、设置、证书和系统指标 API。

传输层 DTO 和 Handler 必须以 `../docs/api/openapi.yaml` 为唯一契约源生成。领域模型可以独立设计，但进入或离开 HTTP/WebSocket 边界时必须转换为契约类型。
