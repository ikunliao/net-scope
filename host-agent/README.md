# netscope-agent

OpenWrt 宿主机上的最小 Go 服务，负责设备发现、NetScope 自有 nftables 表、mitmproxy 健康检查和 fail-open 恢复。

## 能力

- `device`: 合并 `/tmp/dhcp.leases` 与 `/proc/net/arp`，MAC 是稳定设备标识。
- `firewall`: 只管理 `table inet netscope`，捕获设备使用 IPv4 set 动态启停。
- `health`: 检查 mitmproxy TCP 监听和 NetScope 表。
- `recovery`: 持久化期望 MAC 集合，代理失败时清空实际捕获集合，恢复后重新协调。

安装脚本会注册一个 firewall4 官方 `type script` include。`fw4 start/reload` 成功后脚本只向 Agent 发送 HUP；Agent 随后检查运行时 `inet fw4` 的 prerouting NAT 基链及实际优先级，再恢复 `inet netscope`。

## HTTP API

只监听 `127.0.0.1:9080`：

- `GET /devices`
- `GET /health`
- `POST /devices/{mac}/capture`
- `DELETE /devices/{mac}/capture`

开启接口只有在 nftables 集合元素已存在且 mitmproxy 端口健康时返回 `200 active`。否则返回 `503` 和当前 `captureState`。

## 构建

```sh
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o bin/netscope-agent ./cmd/netscope-agent
```

本目录不执行 `sh -c`，所有外部命令使用固定的 `nft` 二进制和参数数组。MAC、IPv4、接口名和 CIDR 均在进入命令前验证。
