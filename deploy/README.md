# Deployment

在 OpenWrt x86_64 且 Docker Compose 可用的目标机上，从项目根目录执行：

```sh
cd /mnt/data/projects/net-scope
uname -m
docker compose version
docker compose -f deploy/docker-compose.yml build backend mitmproxy
docker compose -f deploy/docker-compose.yml up -d backend mitmproxy
docker compose -f deploy/docker-compose.yml ps
```

`uname -m` 预期输出 `x86_64`。Backend 和 mitmproxy 都使用 `network_mode: host`。Backend 监听 `0.0.0.0:9000`，mitmproxy 监听 `0.0.0.0:8080`，Host Agent 仍只监听 `127.0.0.1:9080`。

Backend 固定使用 UID/GID `10001`，以非 root、只读根文件系统、全部 capability 删除和 `no-new-privileges` 模式运行。唯一可写持久化目录是 `/data`，对应 `netscope-backend-data` volume。

`netscope-ca` volume 保持不变。mitmproxy 继续以读写方式使用它生成并持久化 CA；Backend 仅将其只读挂载到 `/run/netscope-ca`。当前证书 API 尚未实现，所以 Backend 不会对外提供任何 CA 文件，更不会提供私钥。

mitm transport 已启用，并上报到：

```text
http://127.0.0.1:9000/internal/v1/flows
```

## 自动验收

容器启动后运行：

```sh
sh deploy/verify-backend.sh
```

脚本检查：

- 镜像操作系统和架构为 Linux/amd64。
- Backend 运行用户不是 root。
- 网络模式为 host。
- `/data` 是可写持久化挂载。
- CA 挂载存在且不可写。
- Docker 健康状态为 healthy。
- 容器内 `/healthz` 可以访问。

也可以手工检查：

```sh
docker inspect netscope-backend --format '{{.Config.User}} {{.HostConfig.NetworkMode}} {{.State.Health.Status}}'
docker inspect netscope-backend --format '{{range .Mounts}}{{println .Destination "rw=" .RW}}{{end}}'
wget -qO- http://127.0.0.1:9000/healthz
docker compose -f deploy/docker-compose.yml logs --tail=100 backend
```

健康响应应包含 `"status":"ok"`。`/healthz` 只表示 Backend 进程及其启动阶段的 SQLite、Body 存储初始化成功，不表示 Host Agent 或 mitmproxy 一定健康。

## 持久化验证

不要使用 `docker compose down -v`，其中的 `-v` 会删除命名卷。普通重建不会删除 Backend 数据：

```sh
docker compose -f deploy/docker-compose.yml restart backend
docker exec netscope-backend test -f /data/netscope.db
docker volume inspect netscope-backend-data
```

如果复用的是此前由 root 创建且没有需要保留数据的旧 volume，Backend 可能因 UID 10001 无法写入而启动失败。仅在确认 volume 可以删除时执行：

```sh
docker compose -f deploy/docker-compose.yml down
docker volume rm netscope-backend-data
docker compose -f deploy/docker-compose.yml up -d backend mitmproxy
```

上述命令会删除 Backend 数据。已有数据时不要执行。

详细透明代理验证步骤见 `mitm/README.md` 和 `docs/poc-transparent-proxy.md`。
