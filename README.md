# NetScope

局域网透明抓包管理平台。当前仓库已经按长期迭代边界拆分：

```text
netscope/
├── frontend/
├── backend/
├── host-agent/
├── mitm/
├── deploy/
└── docs/
```

## 启动前端

```bash
cd frontend
npm install
npm run dev
```

前端内部依赖方向为：`pages/components -> stores/hooks -> services -> mock 或真实 API`。详细说明见 `docs/architecture.md`。
