# NetScope 单设备透明代理 PoC

本文只验证一台受控设备的 HTTP/HTTPS 透明代理。所有操作应在你有权管理的 OpenWrt 路由器和测试设备上执行。不要将 PoC 用于未授权设备或网络。

## 已实现与未验证边界

仓库已实现 mitmproxy Compose、Go Host Agent、受管理的 `inet netscope` 表、procd 服务和 firewall4 script include 恢复。Go 单元测试和 Linux amd64 交叉编译已通过，但当前开发机没有 Docker 或 OpenWrt，因此以下网络行为尚未在目标路由器执行，不能声称透明代理已经验证成功。必须完成本文的实机检查。

## 1. 检查目标环境

先记录实际 firewall4 布局。不要根据文档中的示例链名直接假设目标机相同。

```sh
ubus call system board
opkg list-installed | grep -E 'firewall4|nftables|kmod-nft'
uci show network.lan
ip -4 address show dev br-lan
fw4 print > /tmp/fw4-rendered.nft
nft -j list table inet fw4 > /tmp/fw4-runtime.json
nft list ruleset > /tmp/nft-before.txt
ss -lntp | grep -E ':(8080|9080) ' || true
```

确认运行中的 `inet fw4` 存在 `type nat hook prerouting` 基链。Agent 会读取 JSON 中的真实 `prio`；如果找不到或 NetScope 优先级没有早于它，Agent 会拒绝创建规则。默认 NetScope 优先级为 `-101`，目标机常见 firewall4 dstnat 优先级为 `-100`，但必须以目标机输出为准。

## 2. 启动 mitmproxy

服务器项目位于 `/mnt/data/projects/net-scope/`，从项目根目录启动：

```sh
cd /mnt/data/projects/net-scope/
docker compose -f deploy/docker-compose.yml build mitmproxy
docker compose -f deploy/docker-compose.yml up -d mitmproxy
docker compose -f deploy/docker-compose.yml ps
docker compose -f deploy/docker-compose.yml logs --tail=100 mitmproxy
ss -lntp | grep ':8080 '
```

确认 Docker volume 存在：

```sh
docker volume inspect netscope-ca netscope-flows netscope-logs
```

不要复制或通过 Web 暴露 `mitmproxy-ca.pem`。给客户端安装的只有公有证书 `mitmproxy-ca-cert.pem` 或 DER 文件。

## 3. 构建并安装 Host Agent

在有 Go 1.23+ 的开发机运行：

```sh
cd host-agent
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o bin/netscope-agent ./cmd/netscope-agent
```

复制 `host-agent` 到路由器后，先编辑 `openwrt/files/etc/config/netscope-agent`，使 `lan_interface`、`lan_prefixes`、`router_ips` 和 `hook_priority` 与步骤 1 的实际值一致，然后安装：

```sh
cd /mnt/data/projects/net-scope/host-agent/
sh openwrt/install.sh .
logread -e netscope-agent
curl -fsS http://127.0.0.1:9080/health
```

Agent 只监听 loopback。外部 LAN 客户端不应能访问 `9080`。

## 4. 验证初始规则

```sh
nft list table inet netscope
nft list set inet netscope capture_devices_v4
curl -fsS http://127.0.0.1:9080/devices
```

初始 `capture_devices_v4` 必须为空。规则必须包含：

- 仅匹配配置的 LAN 入接口。
- 仅匹配 `capture_devices_v4` 中的来源 IPv4。
- 在重定向前排除路由器地址和 LAN 网段。
- 只重定向 TCP 80、443 到 8080。

用差异确认 Agent 没有修改其他表：

```sh
nft list ruleset > /tmp/nft-after-init.txt
diff -u /tmp/nft-before.txt /tmp/nft-after-init.txt
```

预期只新增 `table inet netscope`。

## 5. 单设备开启抓包

从 `/devices` 找到测试设备 MAC。第一版只有完整 ARP 邻居项存在时才报告 `online=true`；如果测试设备刚加入网络但未出现，可先从设备产生一次流量后重新查询。MAC 放入 URL 时保留冒号：

```sh
TEST_MAC='AA:BB:CC:11:22:33'
curl -i -X POST "http://127.0.0.1:9080/devices/$TEST_MAC/capture"
nft list set inet netscope capture_devices_v4
```

只有以下条件全部满足时接口才应返回 HTTP 200：

```json
{
  "enabled": true,
  "status": "active",
  "firewallRuleApplied": true,
  "proxyReady": true
}
```

代理未监听或规则未生效时必须返回 503，而不是模拟成功。

## 6. 安装 CA 并测试 HTTPS

从 CA volume 中只导出客户端证书：

```sh
docker run --rm -v netscope-ca:/ca:ro busybox \
  cat /ca/mitmproxy-ca-cert.pem > /tmp/mitmproxy-ca-cert.pem
```

通过你控制的安全渠道把 `/tmp/mitmproxy-ca-cert.pem` 安装到测试设备。不要导出 `/ca/mitmproxy-ca.pem`，其中包含私钥。

在测试设备上访问：

```text
http://example.com/
https://example.com/
```

在路由器观察：

```sh
cd /mnt/data/projects/net-scope/
docker compose -f deploy/docker-compose.yml logs -f --tail=100 mitmproxy
nft -a list chain inet netscope prerouting_redirect
```

预期规则计数器增加，mitmproxy 日志出现测试设备请求。证书锁定应用可能失败，这是预期限制。

## 7. 关闭抓包

```sh
curl -i -X DELETE "http://127.0.0.1:9080/devices/$TEST_MAC/capture"
nft list set inet netscope capture_devices_v4
```

成功响应必须为 `inactive` 且 `firewallRuleApplied=false`。测试设备随后应正常直连。

## 8. 故障恢复与 fail-open 验证

先开启测试设备抓包，再停止代理：

```sh
cd /mnt/data/projects/net-scope/
docker compose -f deploy/docker-compose.yml stop mitmproxy
sleep 6
nft list set inet netscope capture_devices_v4
curl -i http://127.0.0.1:9080/health
```

集合必须自动清空，测试设备必须恢复正常上网。期望状态仍保存在 `/etc/netscope/desired-state.json`。恢复代理后，Agent 会重新协调：

```sh
docker compose -f deploy/docker-compose.yml start mitmproxy
sleep 6
nft list set inet netscope capture_devices_v4
```

验证 firewall4 重载恢复：

```sh
/etc/init.d/firewall reload
sleep 3
nft list table inet netscope
nft list set inet netscope capture_devices_v4
```

恢复通知通过 `/etc/config/firewall` 中名为 `netscope_agent` 的 firewall4 兼容 script include 触发。可以用以下命令核对：

```sh
uci show firewall.netscope_agent
```

## 9. 安全卸载

```sh
/etc/init.d/netscope-agent stop
/etc/init.d/netscope-agent disable
uci -q delete firewall.netscope_agent
uci commit firewall
nft list set inet netscope capture_devices_v4
nft delete table inet netscope
cd /mnt/data/projects/net-scope/
docker compose -f deploy/docker-compose.yml down
```

停止 Agent 会先清空捕获集合。最后一个删除命令只删除 NetScope 自有表，不得运行 `nft flush ruleset`。保留 Docker volume 可保留 CA 和 Flow；是否删除应单独、明确决定。

## 参考依据

- OpenWrt firewall4 官方源码镜像：<https://github.com/openwrt/firewall4>
- firewall4 ruleset 模板：<https://github.com/openwrt/firewall4/blob/master/root/usr/share/firewall4/templates/ruleset.uc>
- mitmproxy 透明模式文档：<https://docs.mitmproxy.org/stable/howto/transparent/>
