# 可溯源 AI 出题与生成质量评测

基于班级讲义生成带有可核对出处的练习题，经质量自检与教师审核后发布，并通过评测与回归验证生成质量

## 当前版本

`v0.0.1-skeleton` 是可启动工程版本；任务 1.3 已按固定上游提交受控适配基础平台：登录/会话、班级与成员、讲义上传下载、知识库索引/检索/原文回表、站内问答 SSE，以及可重入 MySQL 迁移器。组卷链路已接入：选材、逐题生成、结构/来源/语义自检、教师审核与编辑、逐题与整卷重生成、发布及 JSON/Markdown 导出；同时提供教师工作台、评测台、学生做题与讲义站内阅读。真实对话模型（DeepSeek）已完成出题→审核→发布→导出与 16 例快速集；真实嵌入模型尚未配置，知识库向量检索仍使用本地替身，100–150 条人工标注与完整质量基线仍按 [验证记录](docs/verification.md) 的未验证项继续补齐。

基础平台整体可选：`DATABASE_URL` 为空时 api 只启动骨架运维入口；配置后启用基础平台，此时 MySQL 与 Qdrant 都是就绪必需依赖，`KNOWLEDGE_ENABLED` 只控制知识库路由与 worker，不改变 `/api/readyz` 的检查范围；启用平台且需要 worker 时必须设为 `true`，否则 worker 会以 `CONFIG_INVALID` 拒绝启动。任务 1.4 补齐 `platform` profile 的独立迁移、依赖等待、`/api/healthz` 与 `/api/readyz`、优雅停机及 nginx 动态解析。工程门禁通过不等于真实模型质量通过，不能把基础平台或浏览器回归解释为完整业务验收。

## 本机启动

前置条件：Git，以及已启动的 Docker Desktop（Linux 容器，提供支持 `--wait` 的 Docker Compose）。首次构建需要下载锁定镜像和 npm 依赖的网络；运行壳不需要本机 Go、Node、数据库或模型密钥。

1. 克隆并进入目录：

   ```sh
   git clone https://github.com/xugaopeng0/traceable-ai-quiz.git
   cd traceable-ai-quiz
   ```

2. 复制配置模板。Windows PowerShell：

   ```powershell
   Copy-Item .env.example .env
   ```

   macOS / Linux：

   ```sh
   cp .env.example .env
   ```

   打开 `.env`，检查 `WEB_PORT=18080` 是否可用；如被占用只修改该值。模板其余值可直接启动壳，不需要填写真实密钥。`.env` 不提交 Git。

3. 用一条命令构建并启动：

   ```sh
   docker compose up --build -d --wait
   ```

4. 打开 [首页](http://127.0.0.1:18080) 和免认证的 [健康检查](http://127.0.0.1:18080/health)。若修改端口，URL 同步修改。健康检查返回 HTTP 200：

   ```json
   {"status":"ok","service":"traceable-ai-quiz","version":"0.0.1-skeleton"}
   ```

   页面显示“API 已连接”。这只证明进程可访问，不表示数据库或 AI 就绪。

查看状态与 JSON 运行日志：

```sh
docker compose ps
docker compose logs -f --no-log-prefix api web
```

构建进度与 Compose 自身提示不是应用日志；api/web 的每条非空运行日志均为一个 JSON。停止：

```sh
docker compose down
```

## 基础平台与五服务部署（任务 1.3/1.4）

```powershell
# 1. 本机初始化（只创建 .env，不覆盖既有文件）
pwsh scripts/setup.ps1

# 2. 填写 .env：DATABASE_URL 使用容器内主机名 mysql，
#    例如 teaching:<DB_PASSWORD>@tcp(mysql:3306)/teaching?parseTime=true&loc=UTC&charset=utf8mb4
#    同时填写 ADMIN_PASSWORD、KNOWLEDGE_ENABLED 与服务端网关配置。

# 3. 五服务（mysql/qdrant/migrate/api/worker）+ web 启动。
#    migrate 是一次性阶段：MySQL 与 Qdrant 健康后执行迁移并退出；
#    api/worker 只校验版本并等待迁移成功，web 在 api 健康后最后启动。
docker compose --profile platform up --build -d --wait

# 3b. 或一条命令自动部署：预检 → 构建 → 启动（含迁移）→ 等 /api/readyz 返回 200。
node scripts/deploy.mjs

# 4. 探针（免认证）：healthz 只表示进程存活，readyz 检查 MySQL/Qdrant/迁移。
curl.exe -fsS http://127.0.0.1:18080/api/healthz
curl.exe -fsS http://127.0.0.1:18080/api/readyz

# 5. 固定 Go 镜像内跑测试与构建
docker run --rm -v "${PWD}\backend:/src" -w /src `
  golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab `
  sh -c "go test ./... && go vet ./..."

# 6. 契约、规约、前端构建
npm run api:check
npm run spec:validate
cd frontend; npm run build; cd ..
```

`DATABASE_URL` 为空时只启动 `api` 与 `web` 骨架，`/api/readyz` 返回 503 `PLATFORM_DISABLED`；不要用骨架健康代替 MySQL/Qdrant 就绪。真实 MySQL 迁移验证与登录/班级/讲义/知识库回归命令、环境变量和证据索引见 [验证记录](docs/verification.md)、[导入账本](docs/upstream-import-ledger.md) 与 [知识库说明](docs/knowledge-base.md)。

## 配置说明

| 配置 | 用途与约束 |
| --- | --- |
| DATABASE_URL | MySQL DSN；为空时只启动骨架。容器内主机名为 `mysql`；由独立 `migrate` 阶段执行迁移 |
| ADMIN_USERNAME / ADMIN_PASSWORD | 首次启动幂等创建管理员；密码 8–72 字节，不写日志 |
| UPLOAD_DIR | 私有讲义目录；只通过业务路由读取 |
| KNOWLEDGE_ENABLED | 启用知识库、worker 与索引路由；默认 false |
| QDRANT_URL / QDRANT_COLLECTION | Qdrant 地址与集合；compose 内默认 `http://qdrant:6333`，readyz 只读取 `/readyz`；配置基础平台后为就绪必需，留空或不可达返回 503 |
| GATEWAY_BASE_URL / EMBEDDING_MODEL / CHAT_MODEL | 服务端课程网关与模型；不得下发浏览器 |
| APP_ORIGIN / COOKIE_SECURE | Cookie 同源与 HTTPS 开关 |
| MYSQL_IMAGE / QDRANT_IMAGE | `platform` profile 的固定镜像摘要 |


所有部署及运行配置均在 `.env`，镜像以摘要锁定；修改后重新执行启动命令使容器读取新值。

| 配置 | 用途与约束 |
| --- | --- |
| COMPOSE_PROJECT_NAME | Compose 实例前缀；同机运行多份时分别填写 |
| WEB_BIND_HOST / WEB_PORT | 本机绑定地址与访问端口，默认 127.0.0.1:18080 |
| WEB_LISTEN_PORT / API_HOST / API_PORT / API_LISTEN_HOST | 容器网络与监听配置；通常保留模板，API_HOST 对应 api 服务 |
| APP_ENV / APP_NAME / APP_VERSION / BUILD_COMMIT | 环境 dev/test/demo、服务标识、版本与提交标识 |
| LOG_LEVEL | DEBUG / INFO / WARN / ERROR；验收日志使用 INFO |
| HTTP_READ_TIMEOUT_SECONDS / HTTP_WRITE_TIMEOUT_SECONDS / HTTP_IDLE_TIMEOUT_SECONDS | API 请求与连接超时（秒）；SSE 单条响应会把写截止时间延长到流式预算 |
| PROXY_CONNECT_TIMEOUT_SECONDS / PROXY_TIMEOUT_SECONDS | 普通代理连接/读写超时；`/api` 的 nginx 读超时为 300 秒且关闭缓冲 |
| PUBLIC_HEALTH_TIMEOUT_MS | 页面健康请求超时，100-30000 ms，默认 5000；是唯一公开页面运行配置 |
| SHUTDOWN_TIMEOUT_SECONDS / WORKER_SHUTDOWN_TIMEOUT_SECONDS / STOP_GRACE_PERIOD | API 15 秒、worker 20 秒、容器宽限 30 秒 |
| HEALTHCHECK_* / API_HEALTHCHECK_START_PERIOD | 容器探针 10 秒周期、2 秒超时、连续 3 次失败；platform 模式下 api 探针走 readyz |
| GO_IMAGE / NODE_IMAGE / NGINX_IMAGE / ALPINE_IMAGE | 构建镜像引用，模板包含精确摘要，升级需审查 |

免认证入口只有 GET `/health`、`/api/health`、`/api/healthz`、`/api/readyz`、`/api/openapi.json`；业务接口都要求登录并逐资源校验班级关系。`healthz` 只证明进程可访问；`readyz` 在 2 秒预算内检查 MySQL、迁移版本与 Qdrant，基础平台配置后不因 `KNOWLEDGE_ENABLED=false` 跳过 Qdrant，未配置基础平台、Qdrant 未配置或任一依赖故障返回 503，不调用付费网关。健康入口不接收查询参数，非法参数为 422；未知 API 仍按骨架语义返回 401，其他未知资源为 404。web 连接不上 API 时返回 503，不返回假健康。参数不合法导致启动失败时查看日志的 CONFIG_INVALID。不要将模板中的运行配置当作已有数据库或网关配置。

## 目录与分层

```text
backend/cmd/                          api 与 worker 进程装配、信号处理
backend/internal/transport/httpapi/  公开入口、业务路由委派、契约与请求号
backend/internal/application/health/ 健康应用服务
backend/internal/domain/             与 HTTP/SQL 无关的领域类型
backend/internal/platform/config/    配置
backend/internal/platform/logging/   JSON 日志
backend/internal/platform/legacyapp/ 任务 1.3 受控适配的兼容层（认证/班级/讲义/知识库/问答）
backend/migrations/                  原始 SQL 与可重入迁移执行器
frontend/src/                        App 外壳、API 客户端与 features/{auth,classes,handouts,knowledge}
scripts/                             骨架检查、契约同步、回归与网关替身
openspec/                           规约、活动变更及归档
```

依赖方向为 transport → application → domain，平台能力通过装配注入。`platform` profile 已接入 MySQL/Qdrant、一次性迁移与 worker；默认 profile 仍只启动 web/api 骨架。

## 开发检查

可选开发工具：Node.js 24+ 和 npm。下面检查使用容器内 Go/Node，不需要本机 Go。

```sh
npm ci
npm run check
```

`check` 执行 OpenSpec 严格校验、OpenAPI 副本检查、容器内 Go test/vet、前端类型/构建，再复制干净工程至独立临时目录，创建独立 Compose 项目，验证健康、401/404/405/422/503、非法配置、非 root/只读根、优雅退出和逐行 JSON 日志。失败非零退出；只清理本轮临时目录与容器。运行中的主实例不受影响。

Go 依赖漏洞扫描单独执行，需要 Docker 与 `vuln.go.dev` 网络；它不属于 `npm run check`，扫描器不可达时退出码为 2，不得当作通过：

```sh
npm run security:go
```

这不是完整业务门禁：数据库、真实 AI、16 例快速集与完整质量评测仍待后续任务实施。

可单独执行：

```sh
npm run test:skeleton
npm run api:check
npm run spec:validate
```

浏览器回归另需 Playwright 浏览器，保持主实例运行后：

```sh
npx playwright install chromium
```

Windows PowerShell：

```powershell
$env:BASE_URL='http://127.0.0.1:18080'
$env:ADMIN_USERNAME='admin'
$env:ADMIN_PASSWORD='<本机管理员口令>'
$env:BROWSER_ARTIFACT_DIR='tmp/browser-20261118'
npm run test:browser
```

macOS / Linux：

```sh
BASE_URL=http://127.0.0.1:18080 \
ADMIN_USERNAME=admin ADMIN_PASSWORD='<本机管理员口令>' \
BROWSER_ARTIFACT_DIR=tmp/browser-20261118 \
npm run test:browser
```

也可设置 `BROWSER_CHANNEL=msedge` 使用本机 Edge。回归要求已启用基础平台与知识库的隔离实例；脚本用唯一后缀创建教师、班级和合成 TXT 讲义，实际执行页面登录、班级详情/成员、讲义上传与下载、知识库索引/检索/原文回表，并注入 503 与停用网关替身验证错误、重试和依赖不可达。检查 1440/768/375 px、正常/错误/空态/重试及无水平溢出；截图和原始结果写入 `BROWSER_ARTIFACT_DIR`（默认被忽略的 `tmp/task13-browser-20261118/`）。测试只写隔离环境，不操作演示数据；缺少账号或服务时以退出码 2 阻断，不会跳过业务段后声称通过。

## 项目规划

- [常驻规则](AGENTS.md)与[工程规范](docs/project-standards.md)
- [已交付骨架规约](openspec/specs/project-skeleton/spec.md)与[骨架归档](openspec/changes/archive/2026-10-28-bootstrap-project-skeleton/design.md)
- [完整业务提案](openspec/changes/define-traceable-quiz-platform/proposal.md)、[技术设计](openspec/changes/define-traceable-quiz-platform/design.md)、[后续任务](openspec/changes/define-traceable-quiz-platform/tasks.md)
- [业务 API 设计](docs/api-contract.md)、[实际机器契约](docs/openapi.json)、[数据模型](docs/data-model.md)
- [评测设计](docs/evaluation.md)、[开发流程](docs/development.md)、[验证记录](docs/verification.md)、[选题 PDF](docs/小组项目选题说明.pdf)

小组成员：徐焜（生成与教师工作台）、徐高鹏（质量检查与评测）。
