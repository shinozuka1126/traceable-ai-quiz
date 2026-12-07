# 部署与演示说明

本文件说明如何在本机用 Docker Compose 启动完整环境，以及演示时按什么顺序操作。

## 1. 前置条件

- Docker 29.x 与 Compose v2（本机实测 Docker 29.8.0）。
- Node.js 24（仅在运行仓库脚本与前端开发服务器时需要；容器内构建不需要）。
- 一份可用的课程网关配置（OpenAI 兼容接口）。没有真实网关时可用 `tmp/p8-gateway-stub.mjs` 之类的本地替身跑通流程，但**质量指标不可用于结论**。

## 2. 配置

```powershell
Copy-Item .env.example .env
```

必须填写的项：

| 变量 | 说明 |
| --- | --- |
| `ADMIN_PASSWORD` | 管理员初始密码，8–72 字节 |
| `DB_PASSWORD` / `DB_ROOT_PASSWORD` | MySQL 用户与 root 密码 |
| `DATABASE_URL` | 容器内主机名是 `mysql`：`teaching:密码@tcp(mysql:3306)/teaching?parseTime=true&loc=UTC&charset=utf8mb4` |
| `APP_ORIGIN` | 浏览器访问本站的来源，默认 `http://localhost:18080` |
| `GATEWAY_BASE_URL` / `GATEWAY_API_KEY` | 课程网关地址与密钥；也可分别用 `EMBEDDING_*`、`CHAT_*` 覆盖 |

`EMBEDDING_DIMENSIONS` 必须与网关返回的向量维度一致，否则索引会失败。`KNOWLEDGE_ANSWER_MIN_SCORE`（默认 0.40）是问答的拒答门槛：最高向量相似度低于它就直接返回「资料中未找到相关内容」且不调用模型；换嵌入模型或语料后需要重新标定。`EMBEDDING_BATCH_SIZE` 默认 10（阿里云百炼兼容接口的上限），换成批量上限更小的服务时要调小。

## 3. 启动

### 3.1 一键自动部署（推荐）

```powershell
node scripts/deploy.mjs
```

脚本按顺序执行并逐步打印：预检 `.env`（缺失时调用 `scripts/setup.ps1` 生成）→ 检查 Docker → 校验 Compose 配置 → 构建 api/worker/web → `up -d --wait`（含迁移）→ 轮询 `/api/readyz` 直到 200 → 检查首页 → 输出服务状态与耗时。任一步失败会打印最近 40 行日志并以退出码 1 结束。

常用参数：`--no-build`（沿用现有镜像）、`--timeout=300`（健康等待秒数）。`make deploy` 与 `node scripts/deploy.mjs` 等价。

### 3.2 手工启动

```powershell
docker compose --profile platform build
docker compose --profile platform up -d
docker compose --profile platform ps
```

预期：`mysql`、`qdrant` 健康 → `migrate` 一次性执行并退出 → `api`、`worker` 启动 → `web` 最后启动。

访问 <http://localhost:18080>，用 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 登录。

健康检查：

| 路径 | 含义 |
| --- | --- |
| `/api/health` | 存活 |
| `/api/healthz` | 存活（含构造信息） |
| `/api/readyz` | 就绪：数据库、向量库与迁移版本 |

## 4. 演示步骤（教师视角）

1. **建班**：左侧「新建班级」。
2. **上传讲义**：班级详情 →「讲义」→ 上传，支持纯文本与 PDF（PDF 解析需要镜像内具备 `pdfinfo`，当前 worker 镜像不含该工具，因此演示请用纯文本或 Markdown）。
3. **建索引**：「知识库」→ 建立索引，等待状态变为 `ready`。
4. **组卷**：「组卷」→ 填标题、选讲义、设题量与题型/难度配额 → 提交。任务每 2 秒自动刷新。
5. **看题卡**：点击任务打开试卷，题卡显示题干、选项、来源原文与自检原因。
6. **改题与审核**：题卡「编辑」可改题干/选项/答案/解析；保存后修订 +1、审核回到待审、自检回到待检测；「重新自检」重跑结构与来源校验；自检通过后「批准」。
7. **发布**：试卷头部「发布」，按提示确认实际题数；题量不足时这次确认就是知情同意。
8. **导出**：发布后出现学生版 JSON/Markdown 与教师版 JSON 下载链接；学生版不含答案与解析。

## 5. 评测台

- 评测集与门禁的说明见 `docs/evaluation.md`。
- `npm run check` 里的 `dataset` 与 `eval-fixtures` 两步做静态校验；真实评测需要课程网关与人工标注，当前状态为 `blocked`。

## 6. 停止与清理

```powershell
docker compose --profile platform down          # 保留数据卷
docker compose --profile platform down -v       # 连数据卷一起删除
```

## 7. 常见问题

| 现象 | 原因与处理 |
| --- | --- |
| `readyz` 503 且 `PLATFORM_DISABLED` | `DATABASE_URL` 为空，只启动了骨架 |
| 索引一直 `failed`，日志含 `pdfinfo` | 镜像不含 PDF 解析工具，改用纯文本材料 |
| 组卷任务一直排队 | worker 未配置 `CHAT_BASE_URL`/`GATEWAY_BASE_URL`，日志会打印 `quiz_worker_disabled` |
| 导出返回 409 `NOT_PUBLISHED` | 只有已发布题卷可导出 |
| 导出返回 410 `SOURCE_INVALID` | 讲义活动代次已切换，需要重新生成题目 |
| 镜像构建卡在 `proxy.golang.org` 连接失败 | 受限网络下设置 `GOPROXY=https://goproxy.cn,direct` 后重建，`npm run check` 会透传该变量 |
| 索引报 `batch size is invalid` | 嵌入服务单批上限小于 10，调小 `EMBEDDING_BATCH_SIZE` |
