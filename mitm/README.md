# NetScope mitmproxy 采集模块

mitm 是代理采集层，只负责监听 mitmproxy HTTP 生命周期、构造和脱敏 Flow、关联设备信息，并通过独立 transport 上报给未来 Go Backend。

它不负责设备抓包启停、nftables、SQLite、Flow 查询 API、业务 WebSocket、用户权限或前端逻辑。设备启停和防火墙由 `host-agent/` 负责；未来 `backend/` 使用 Go 实现业务持久化和查询。

## 目录

```text
mitm/
├── Dockerfile
├── requirements.txt
├── config/config.example.yaml
├── netscope/
│   ├── addon/       # mitmproxy hooks、生命周期、Flow 上下文
│   ├── flow/        # UUIDv7、模型、连接元数据、序列化
│   ├── device/      # Host Agent IP→MAC 缓存
│   ├── transport/   # 有界队列、有限重试、HTTP 发送
│   ├── security/    # Header、Query、JSON/Form Body 脱敏
│   └── utils/       # 配置和日志
└── tests/
```

## Addon 生命周期

- `requestheaders`：创建稳定 UUIDv7，生成 `created` 事件。
- `responseheaders`：复用同一 ID，生成 `updated` 事件。
- `response`：补充 Body、状态和耗时，生成 `completed`，随后释放上下文。
- `error`：只对已经形成 HTTPFlow 的错误生成 `error` 事件。
- `http_connect`：如存在 HTTP CONNECT，提前建立 Flow 上下文。
- TLS 握手失败：记录连接日志，不伪造 HTTP 200 Flow。

设备解析通过 Host Agent `GET http://127.0.0.1:9080/devices` 建立带 TTL 的 IP→MAC 缓存。Host Agent 不可用或设备未知时仍保留 Flow，且不会阻断代理。

## Transport

捕获逻辑只调用 `FlowTransport.submit(document)`。HTTP URL、固定超时、有限重试次数、退避和队列容量均在 YAML 或环境变量中配置。队列满或 Backend 不可用时，失败只进入计数和日志，不抛回 mitmproxy 请求路径。

当前 Go Backend 尚未开发，因此默认禁用 transport：

```yaml
transport:
  enabled: false
```

未来 Backend 实现 Flow ingestion 后只需设置：

```sh
NETSCOPE_TRANSPORT_ENABLED=true
NETSCOPE_TRANSPORT_URL=http://127.0.0.1:9000/internal/v1/flows
NETSCOPE_TRANSPORT_TIMEOUT=0.5
NETSCOPE_TRANSPORT_RETRIES=1
```

如果以后改为 Unix Socket，只替换 `netscope/transport/`，不修改 Addon 和序列化器。

## Body 和隐私

- 单个 Body 默认最多采集 2 MiB。
- 二进制 Body 使用 base64 放入上报 JSON。
- 超限 JSON/Form Body 整体省略，避免截断后泄露无法完整脱敏的凭据。
- Authorization、Cookie、Set-Cookie、Proxy-Authorization、API key、token、password 等默认脱敏。
- 可用 `NETSCOPE_SENSITIVE_HEADERS`、`NETSCOPE_SENSITIVE_FIELDS` 添加业务字段。

## Docker 部署

保留已经验证的透明代理边界：host 网络、`0.0.0.0:8080`、原 CA volume 和原始 Flow volume。启动参数为：

```text
--mode transparent
--listen-host 0.0.0.0
--listen-port 8080
--showhost
--set confdir=/home/mitmproxy/.mitmproxy
--set termlog_verbosity=info
-w /data/flows/capture.mitm
-s /opt/netscope/netscope/addon/main.py
```

```sh
cd /mnt/data/projects/net-scope/
docker compose -f deploy/docker-compose.yml build mitmproxy
docker compose -f deploy/docker-compose.yml up -d mitmproxy
docker compose -f deploy/docker-compose.yml logs --tail=100 mitmproxy
```

这里的 `/mnt/data/projects/net-scope/` 是服务器宿主机项目目录。`/opt/netscope/netscope/addon/main.py` 是镜像内部的 Addon 路径，两者不需要保持一致。

## 测试

本地安装依赖后：

```sh
python3 -m pip install -r mitm/requirements.txt
cd mitm
python3 -m unittest discover -s tests -v
python3 -m compileall -q netscope tests
```

目标机验证：

1. 日志中出现 Addon 正常加载，且没有 import/hook 错误。
2. 启用指定设备抓包后访问 HTTP 和已信任 CA 的 HTTPS。
3. 确认 `/data/flows/capture.mitm` 持续增长。
4. transport 禁用时透明代理仍正常工作。
5. 未来 transport 启用后，停止 Backend 再访问网站，客户端仍应正常联网。

证书锁定或不信任 CA 的 HTTPS 可能无法解密；此时不得将 TLS 失败记为成功 HTTP Flow。
