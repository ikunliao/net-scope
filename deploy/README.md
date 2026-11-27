# Deployment

在 OpenWrt x86_64 且 Docker Compose 可用的目标机上，从项目根目录执行：

```sh
cd /mnt/data/projects/net-scope
uname -m
docker compose version
docker compose -f deploy/docker-compose.yml build frontend backend mitmproxy
docker compose -f deploy/docker-compose.yml up -d frontend backend mitmproxy
docker compose -f deploy/docker-compose.yml ps
```

`uname -m` 预期输出 `x86_64`。三个容器都使用 `network_mode: host`。Frontend Nginx 在 `0.0.0.0:8088` 提供 Web UI；Backend 只监听 `127.0.0.1:9000`，通过 Frontend 的同源 `/api` 反向代理访问；mitmproxy 监听 `0.0.0.0:8080`；Host Agent 仍只监听 `127.0.0.1:9080`。

浏览器访问：

```text
http://<OpenWrt-LAN-IP>:8088/
```

例如路由器 LAN 地址为 `192.168.100.1`，则访问 `http://192.168.100.1:8088/`。Compose 使用 host 网络，因此 `docker compose ps` 的 `PORTS` 列为空是正常现象。无需也不能再写 Docker `ports` 映射。Frontend 将 `/api/v1/*` 转发到回环 Backend，并保留 WebSocket Upgrade；REST 与 WebSocket 都与页面同源，不需要 CORS。

Frontend 使用 Node 多阶段构建，最终镜像仅包含静态文件和非 root Nginx。运行用户为 `101:101`，根文件系统只读，所有 capability 被删除。首次在资源较小的路由器上构建会下载 Node/npm 依赖并可能占用较多内存；也可以在其他 amd64 Linux 主机预先构建镜像后导入。

Backend 固定使用 UID/GID `10001`，以非 root、只读根文件系统、全部 capability 删除和 `no-new-privileges` 模式运行。唯一可写持久化目录是 `/data`，对应 `netscope-backend-data` volume。

`netscope-ca` volume 保持不变。mitmproxy 继续以读写方式使用它生成并持久化 CA；Backend 仅将其只读挂载到 `/run/netscope-ca`。当前证书 API 尚未实现，所以 Backend 不会对外提供任何 CA 文件，更不会提供私钥。

Compose 中的 `mitm-volume-init` 是一次性权限初始化服务。它只调整 `netscope-ca`、`netscope-flows` 和 `netscope-logs` 三个命名卷的所有者与访问模式，不删除、覆盖或重新生成 CA。CA 私钥文件保持仅 mitmproxy 用户可读；只有 `mitmproxy-ca-cert.pem` 和 `mitmproxy-ca-cert.cer` 两个公开证书允许 Backend 读取。mitmproxy 必须等该服务成功结束后才会启动。

mitm transport 已启用，并上报到：

```text
http://127.0.0.1:9000/internal/v1/flows
```

## 自动验收

容器启动后运行：

```sh
sh deploy/verify-backend.sh
sh deploy/verify-stack.sh
```

脚本检查：

- 镜像操作系统和架构为 Linux/amd64。
- Backend 运行用户不是 root。
- 网络模式为 host。
- `/data` 是可写持久化挂载。
- CA 挂载存在且不可写。
- Docker 健康状态为 healthy。
- 容器内 `/healthz` 可以访问。

`verify-stack.sh` 会先执行 Backend 验收，然后检查 Frontend 的 Linux/amd64 架构、非 root 用户、host 网络、只读根文件系统、Nginx 配置、页面入口、同源 REST 代理，以及目标机存在 `curl` 时的 WebSocket `101 Switching Protocols`。
它还会等待 mitmproxy 健康检查通过，确认 mitmproxy 使用非 root 用户、三个持久化卷可写、公开 CA 可读，并拒绝把处于重启循环中的代理误报为整套服务可用。

如果旧环境中的命名卷曾由 root 创建，更新 Compose 后执行：

```sh
docker compose -f deploy/docker-compose.yml stop mitmproxy
docker compose -f deploy/docker-compose.yml up --build mitm-volume-init
docker compose -f deploy/docker-compose.yml up -d backend mitmproxy frontend
```

不要使用 `docker compose down -v`，也不要删除 `netscope-ca`。权限初始化不会改变现有 CA 内容，因此客户端已经安装的证书仍然有效。

也可以手工检查：

```sh
docker inspect netscope-backend --format '{{.Config.User}} {{.HostConfig.NetworkMode}} {{.State.Health.Status}}'
docker inspect netscope-backend --format '{{range .Mounts}}{{println .Destination "rw=" .RW}}{{end}}'
wget -qO- http://127.0.0.1:9000/healthz
docker compose -f deploy/docker-compose.yml logs --tail=100 backend
docker compose -f deploy/docker-compose.yml logs --tail=100 frontend
wget -qO- http://127.0.0.1:8088/healthz
wget -qO- 'http://127.0.0.1:8088/api/v1/flows?limit=1'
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
docker compose -f deploy/docker-compose.yml up -d frontend backend mitmproxy
```

上述命令会删除 Backend 数据。已有数据时不要执行。

详细透明代理验证步骤见 `mitm/README.md` 和 `docs/poc-transparent-proxy.md`。

## OpenWrt 防火墙与访问边界

Backend 的 `9000` 和 Host Agent 的 `9080` 都只监听回环，不应对 LAN/WAN 单独放行。Web UI 只需要允许可信 LAN 访问 TCP `8088`。不要向 WAN 开放 `8088`，当前项目还没有用户认证和 TLS 终止。mitmproxy 的 `8080` 是透明代理入口，也不应作为普通 Web 端口暴露到 WAN。

如果 OpenWrt/iStoreOS 默认拒绝 LAN 到路由器的 TCP `8088`，请在管理界面创建一条仅限 LAN 区域、目标端口 `8088` 的输入规则。不要创建 WAN 规则。

## 数据位置

Compose 使用 Docker 命名卷，不直接映射到项目目录：

```sh
docker volume inspect netscope-backend-data netscope-ca netscope-flows netscope-logs
docker info | grep 'Docker Root Dir'
```

实际宿主机路径以各卷的 `Mountpoint` 输出为准；常规 Docker 通常位于 `/var/lib/docker/volumes/.../_data`，iStoreOS 可能将 Docker Root Dir 配置到 `/mnt/data`。不要手工修改 CA 私钥卷。Frontend 是只读静态镜像，不需要持久化卷。

## 当前功能边界

正式 Web 容器和同源代理已经具备，但目前真实联调范围主要是设备列表/抓包状态、Flow 列表/详情/删除以及 WebSocket 增量。证书管理、Replay、系统设置与部分 Dashboard 指标仍包含未接入 Backend 的原型内容，不应作为真实验收结果。
