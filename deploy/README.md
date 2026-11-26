# Deployment

在 OpenWrt x86_64 且 Docker Compose 可用的目标机上：

```sh
cd /opt/netscope/deploy
docker compose build mitmproxy
docker compose up -d mitmproxy
docker compose logs -f --tail=100 mitmproxy
```

Compose 使用 `network_mode: host`。启动前确认 `8080/tcp` 未被占用。详细 PoC 验证步骤见 `docs/poc-transparent-proxy.md`。
