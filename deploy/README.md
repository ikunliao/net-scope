# Deployment

在 OpenWrt x86_64 且 Docker Compose 可用的目标机上：

```sh
cd /mnt/data/projects/net-scope
docker compose -f deploy/docker-compose.yml build mitmproxy
docker compose -f deploy/docker-compose.yml up -d mitmproxy
docker compose -f deploy/docker-compose.yml logs -f --tail=100 mitmproxy
```

Compose 继续使用 `network_mode: host`，mitmproxy 监听 `0.0.0.0:8080`。`netscope-ca`、`netscope-flows` 和 `netscope-logs` 三个既有 volume 保持不变，原始 Flow 写入 `/data/flows/capture.mitm`。

当前没有 Backend 服务。mitm transport 默认禁用；未来 Go Backend 提供 Flow ingestion 接口后再设置：

```yaml
NETSCOPE_TRANSPORT_ENABLED: "true"
NETSCOPE_TRANSPORT_URL: http://127.0.0.1:9000/internal/v1/flows
```

详细验证步骤见 `mitm/README.md` 和 `docs/poc-transparent-proxy.md`。
