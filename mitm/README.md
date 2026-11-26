# NetScope mitmproxy PoC

mitmproxy 使用 host 网络监听 TCP `8080`，CA、Flow 文件和日志使用独立 Docker volume 持久化。CA 私钥只存在 `netscope-ca` volume 中，不通过 Web 或 Agent API 暴露。

PoC 使用 `save_stream_file` 持续写入 `/data/flows/flows.mitm`。生产版本需要独立的事件 Addon 和文件轮换策略。

PoC 保持官方镜像的默认用户，以便首次初始化 root 所有的 Docker named volume；容器根文件系统仍为只读，且 Compose 移除了全部 Linux capabilities。生产部署可改为预创建并赋权的 bind mount 后再使用固定非 root UID。
