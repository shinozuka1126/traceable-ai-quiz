# 验证记录

日期：2026-10-28（Asia/Shanghai）。分开记录骨架实测和业务规划，不能将本页视为 AI 质量验收。

> **2026-11-18 门槛修订后复验状态（历史，已被文末“任务 1.3 浏览器补齐与导入账本复核”取代）：** 任务 1.2 已按本次可复核证据勾选（快照回归 11/11、`verified 256/256`、`git archive` SHA-256 `5145d9c8...`、4/48/204 裁定）；Go 1.26.11 本次复扫 0 个代码可达漏洞、exit 0，旧 1.26.8/1.26.10 镜像均 exit 1，3.1/4.1–4.3/5.2–5.4 已按证据勾选。当时 1.3 已启动首批 4 个 SQL 导入，48 个适配项与登录/班级/讲义回归未完成，1.3 未勾选；该句保留为历史，当前 1.3 已按文末浏览器业务验收与账本复核重新勾选。独立评审为可选复核，不再作为前置。详见 [上游复核](reviews/upstream-verification.md) 与 [Go 复验](reviews/go-toolchain-verification.md)。
>
> **2026-11-18 上一状态（历史）：** 当时 1.2 与 4.1/5.2/5.3 仍等待 Codex Review，1.3 未启动；该段保留为历史，不代表当前状态。
>
> **2026-11-04 独立复核状态（历史）：** 当时 `pwsh` 在启动前被 Windows ACL 阻断，命令均未执行；下方 2026-11-04 Go 记录是**上一轮执行记录**，不是当前结果。

## 完整规划的历史检查

规划导入时：8 份业务能力增量、39 项需求、49 个三段式 Scenario、54 项实施任务。OpenSpec 严格校验、Scenario 格式、相对文档链接及提交文件检查通过。当前只完成长期任务 1.1 的目录骨架，其余 53 项业务/基础集成任务未实施。

## v0.0.1-skeleton 已执行

环境：Windows、Docker Desktop Linux 引擎 29.8.0；构建使用 .env.example 中锁定摘要的 Go/Node/nginx/alpine 镜像。项目运行不依赖本机 Go/Node；Node 24 用于可选验收脚本。

| 检查 | 命令/现象 | 结果 |
| --- | --- | --- |
| 规约 | npm run spec:validate；骨架与长期变更 | 严格校验通过 |
| 契约 | npm run api:check；Go 契约测试 | 仅 3 条实际 GET 路由，公开 security=[]，嵌入副本一致，双向比对通过 |
| Go | Docker backend-test 阶段的 go test ./... 与 go vet ./... | 配置边界、错误码、路由、日志及契约通过 |
| 前端 | Docker frontend-build 阶段的 TypeScript 与 Vite 构建 | 通过，无业务页面或假入口 |
| 一键检查 | npm run check | 规约/契约、Go、前端构建、隔离容器验收通过；不是完整业务门禁 |
| 干净副本 | 临时目录只复制受控构建输入，不含 .env/node_modules，再填模板执行 docker compose up --build -d --wait | 独立项目和临时端口启动 2 服务；健康、静态页面和资源可访问 |
| HTTP 失败路径 | /health 正常、未知 API、未知资源、错误方法、非法查询 | 分别为 200/401/404/405/422；JSON 错误含请求号 |
| 外部故障 | 停止隔离 API 后通过 web 请求 /health | 5 秒内 503 DEPENDENCY_UNAVAILABLE，不返回假健康 |
| 配置错误 | 单独以 API_PORT=70000 运行 API | 退出 1，单行 JSON 的 CONFIG_INVALID |
| 容器权限 | 检查 api/web 的 User 与 ReadonlyRootfs | api=65532:65532、web=101:101，均非 root、只读根 |
| JSON 日志及停机 | 隔离项目访问与故障后停止两服务，逐条 JSON.parse | 26 条非空行均通过，含请求号、状态、耗时及停机事件 |
| 页面回归 | BASE_URL 指向主实例，BROWSER_CHANNEL=msedge，npm run test:browser | 1440/768/375 px 无水平溢出；正常/错误/重试及 5 秒后仍正常，无 pageerror；桌面与手机截图已目视检查 |
| npm 审计 | 根目录及 frontend 的 npm audit --audit-level=high | 根目录 0；发现 Vite 7.3.6 高危后升级 7.3.7，前端复查 0 |

原始验收摘要和页面截图在忽略目录 tmp/，不提交运行目录或 .env。本地 Git 干净克隆验收已执行，通过结果如下。

## 实施调整及失败修复

1. 本机 8080 已被课程服务占用，骨架默认改为 WEB_PORT=18080，不停止原服务。
2. 故障验收最初发现代理连接耗时可能超出 5 秒：拆出 1 秒连接超时、禁止隐式上游重试，门槛保持不变，复验通过。
3. 停机验收发现 nginx 基础镜像 SIGQUIT 会让 Go 适配器输出堆栈：覆盖 STOPSIGNAL 为 SIGTERM，同时显式捕获 SIGQUIT，复验日志均为 JSON。
4. 前端超时改由安全运行配置 PUBLIC_HEALTH_TIMEOUT_MS 注入；不暴露完整环境或网关信息。
5. Vite 按审计提示升级 7.3.7 并锁文件，未使用批量强制升级。

## 归档与发布范围

本次只归档 bootstrap-project-skeleton，主规约只同步 project-skeleton；define-traceable-quiz-platform 继续活动，不能将其 53 项未完成任务标为已交付。

本次可运行壳涉及跨层文件，按用户明确要求整体交付，超过默认 400 行/20 文件上限；分配置/契约、后端、前端、容器、克隆验收逐块核查。未声称其他组员已完成人工评审；用户本轮明确授权归档与版本标签，发布证据为实际自动检查与编码助手自测。

## 尚未实施或验收

课程平台导入、账号/班级/讲义业务、MySQL/Qdrant/worker、数据迁移、组卷、自检、审核、真实 AI、16 例快速集、完整质量门禁、数据库备份恢复及定时扫描均未实现。首次质量基线、人工标注和业务性能数据尚未建立。

## 干净 Git 克隆与发布前确认

使用 `node scripts/skeleton-smoke.mjs --from-git` 对实现提交 dd87c7a 创建真实本地克隆，确认克隆内没有 .env 与 node_modules；仅填模板和独立端口后执行 README 的一条 Docker 命令。2026-10-28T03:01:50Z 验收通过：2 服务、全部健康/失败路径、非 root、只读根与 26 条单行 JSON 日志。测试只以宿主 Node 充当检查驱动，构建和启动由 Docker 完成，不调用本机 Go/Node 构建前后端。Vite 7.3.7 的浏览器回归随后再次通过。

本次仅同步 project-skeleton 的 4 项需求、8 个 Scenario，并归档骨架变更。长期规划只完成目录任务 1.1，其余 53 项保持未完成。归档提交仅调整规约与证据，不改变已实测的源代码；v0.0.1-skeleton 标签指向归档后的版本。

## 2026-11-04 Go 构建工具链安全修复

独立变更：`openspec/changes/harden-go-build-toolchain/`。本节只记录 Go 工具链安全修复，不代表任务 1.2/1.3 或任何业务门禁完成。

### 修复前基线

- 原 `GO_IMAGE=golang:1.26-alpine@sha256:8ac98ca...` 内为 Go 1.26.8。
- 容器内 `govulncheck ./...`（govulncheck v1.9.0，DB 2026-11-02）报告 **10 个代码可达标准库漏洞**，涉及 `crypto/x509`、`crypto/tls`、`net/http`、`net/textproto`；修复版本为 Go 1.26.9 或 1.26.10（`GO-2026-6809` 需 1.26.10）。退出码 **3**。
- 另有 2 个导入包漏洞与 2 个依赖模块漏洞未被代码调用。

### 修复内容

- `.env.example`：`GO_IMAGE=golang:1.26.10-alpine@sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308`。
- `backend/go.mod`：保留 `go 1.26.0`，增加 `toolchain go1.26.10`。
- `Dockerfile`：`go-build`/`go-security` 设 `GOTOOLCHAIN=local` 并执行 `go version` 断言；`go-security` 在同一个 `GO_IMAGE` 内安装 `govulncheck v1.9.0` 并执行 `go version && govulncheck -version && govulncheck ./...`；脚本每次传入新的 `SCAN_EPOCH`，使扫描层失效并重新查询漏洞数据库，避免复用旧缓存。
- `scripts/go-security.mjs` 与 `package.json`：新增 `npm run security:go` 与分类单测 `npm run security:test`；退出码 0=无代码可达漏洞且证据完整，1=仍有可达漏洞/工具链版本不符/构建失败，2=Docker、镜像仓库、模块代理、漏洞数据库不可达或 `.env` 镜像漂移。
- 本机被忽略的 `.env` 仅同步了 `GO_IMAGE` 为新摘要，其他本地值未改；`.env` 不进入 Git，模板以 `.env.example` 为准。
- **本轮复核修正（未在上轮运行）：** Dockerfile 的 `GOTOOLCHAIN=local`/`go version` 断言、`.env` 镜像漂移检查、成功证据校验与分类单测，是 2026-11-04 静态复核后新增的失败关闭措施；下方复扫结果仍是上一轮记录。
- 镜像索引摘要：`sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308`；`linux/amd64` 清单：`sha256:d1f3216ef30257c850cc136ba42a359ccd9d3e75f19b2c276e520c0b4ef327ce`。容器内 `go version` 为 `go1.26.10 linux/amd64`，`GOTOOLCHAIN=local`。

### 复扫与骨架检查

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| Go 漏洞复扫 | `npm run security:go`；Go 1.26.10；govulncheck v1.9.0 | 0 | `No vulnerabilities found.`；0 个代码可达漏洞；DB 更新于 2026-11-02 |
| Go test | 容器内 `go test ./...`；Go 1.26.10；`GOTOOLCHAIN=local` | 0 | 三个有测试的包通过；无测试包标注 no test files |
| Go vet | 容器内 `go vet ./...`；同上 | 0 | 无输出 |
| 规约严格校验 | `npm run spec:validate`；OpenSpec 1.13.1 | 0 | 3 passed / 0 failed（含本变更） |
| 骨架一键检查 | `npm run check`；Docker 29.8.0；Go 1.26.10 | 0 | 规约/契约、Go test/vet、前端构建、隔离容器与 26 条 JSON 日志通过 |

### 失败路径演练

在 `tmp/security-tests/`（被忽略）用临时 `.env.example`/Dockerfile 构造，不改仓库文件：

| 场景 | 构造方式 | 退出码 | 错误码/结果 |
| --- | --- | ---: | --- |
| 正常 | 固定 1.26.10 镜像 | 0 | `PASS`；`No vulnerabilities found.` |
| 镜像引用非法 | `GO_IMAGE=` 空值 | 2 | `TOOLCHAIN_IMAGE_INVALID` |
| 仍有可达漏洞 | 临时改回 1.26.8 镜像 | 1 | `VULN_REACHABLE`；10 个可达漏洞 |
| 固定摘要不存在 | 全零 `@sha256` | 2 | `TOOLCHAIN_IMAGE_NOT_FOUND` |
| Docker 不可用 | 临时从 `PATH` 移除 docker | 2 | `DOCKER_UNAVAILABLE`；`spawnSync docker ENOENT` |
| 仓库拒绝拉取 | 不存在的私有仓库名 | 2 | `TOOLCHAIN_PULL_DENIED`；Docker 返回 `pull access denied` |
| 扫描依赖不可达 | 临时 `ENV GOPROXY=http://127.0.0.1:1` | 2 | `VULN_DB_UNREACHABLE`；`connection refused` |

说明：拒绝拉取与依赖不可达为受控模拟，不是生产仓库/漏洞数据库真实故障；分类依据为 Docker/Go 的原始错误文本。演练没有修改 `.env.example`、`Dockerfile` 或 `backend/` 的仓库版本。

执行说明：上一轮会话进程环境继承了根 `.env` 的 `GO_IMAGE/WEB_PORT/COMPOSE_PROJECT_NAME` 等 28 个变量。Compose 的 shell 环境优先于冒烟目录生成的 `.env`，因此前两次 `npm run check` 把隔离实例开在 18080、使用旧 Go 镜像，随后对随机端口的 `fetch` 返回 `ECONNREFUSED`。这不是代码失败；在同一工作区清除这 28 个导出变量后，第三次 `npm run check` 通过。记录保留前两次假失败与复跑条件，未修改 `skeleton-smoke.mjs` 掩盖环境继承。

### 未执行与边界

- `npm run check` 只验证骨架，不包含 `govulncheck`、数据库、真实 AI 或完整业务门禁。
- 上一轮扫描只覆盖当前 `backend`；1.3 导入上游代码后必须重新执行 `npm run security:go`，不得外推上一轮 0 漏洞结果。
- 未提交、推送、创建 PR 或发送外部消息；任务 1.2/1.3 的勾选状态未因本节改变。

## 2026-11-04 独立复核（blocked）

本轮只完成了文件级静态复核和可落盘的修正；所有需要命令执行的检查均被 ACL 阻断，不能记为 passed。

| 检查 | 实际状态 | 证据/说明 |
| --- | --- | --- |
| Git 状态、标签、11 处改动 | 未执行 | `pwsh` 在启动前报 `SetNamedSecurityInfoW failed (Win32 5): grantWrite(<workspace>)`；只从 `.git/HEAD` 读到 `refs/heads/main` |
| 固定快照哈希/256 项 | 未执行 | 未重算；上一轮记录不能替代本轮 |
| 快照脚本反例 | 未执行 | 已修正代码，反例与正常路径均待复跑 |
| `npm run spec:validate` | 未执行 | 不能确认修正后的四类工件 |
| `npm run security:test` | 未执行 | 新增分类单测，待复跑 |
| `npm run security:go` | 未执行 | 修正后的镜像断言/分类未复扫 |
| 旧 Go 1.26.8 镜像否定用例 | 未执行 | 官方文档/源码表明 `toolchain` 行不是 `local` 强制；Dockerfile 断言待实测 |
| 容器内 `go test ./...`、`go vet ./...` | 未执行 | 修正后待复跑 |
| `npm run check` | 未执行 | 修正后待复跑；仍只代表骨架子集 |

静态复核已确认并修正：快照脚本的“唯一哈希路径别名”放行、重复 ZIP 路径漏检、清单文件哈希误标；Swagger UI 数量 6→7、截图/PDF 数量重复计数；`toolchain` 行在 `GOTOOLCHAIN=local` 下不单独强制 1.26.10；扫描脚本网络/镜像不存在/裸 `: not found` 的误分类风险。详细问题与结论见 [Codex Review 清单](reviews/codex-review-1.2-go.md)。

**结论（历史，已被文末“门槛修订后复验”取代）：** 当时任务 1.2 保持未勾选；1.3 未启动；Go 修复 5.2 保持未勾选；PR 未创建，Codex Review 尚待执行。既有 `tmp/security-scan-final.log` 与 `tmp/check-final.log` 是上一轮日志，本轮未用它们生成新的通过结论。

## 2026-11-18 完全权限复核（任务 1.2 与 Go 修复；门槛修订前，历史）

环境：Windows 11；Git 2.49.0.windows.1；Python 3.13.1；Node 24.21.0；npm 11.19.0；Docker 29.8.0；Docker Compose v5.5.1；OpenSpec 1.13.1。工作台 `danger-full-access`；宿主机无 Go，Go 命令均在固定镜像 `golang@sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308` 内执行。

### 工作区与来源

- 分支 `main`；`HEAD` 与 `v0.0.1-skeleton` 均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；起始 6 个已跟踪修改 + 15 个未跟踪文件均保留；本轮新增 `test_verify_upstream_snapshot.py` 并修改 define tasks 后为 7 修改 + 16 未跟踪；未 reset/覆盖/暂存/提交。
- `.env`、`.local/`、`tmp/` 均被 `.gitignore` 命中；固定快照未进入 Git。
- 上游 `source.zip` SHA-256 `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697`；`manifest.json` SHA-256 `5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5`；256/256 项一致。
- 本机课程仓库 commit `a798813fe06b0657b86e0ab84285adec2fdf2875` 的 tree 为 `627d2613f5de6bc038ca98837a0704226ff699c0`；`git archive`（`core.autocrlf=false`、`core.eol=lf`）导出 ZIP 的 SHA-256 与 `source.zip` 完全相同；`git.verified 256/256`。
- 快照反例（改名、重复、`./` 别名、大小写别名、篡改、缺项、清单加项/重复/别名/字段改动）均 exit 1；`scripts/test_verify_upstream_snapshot.py` 11/11 通过。

### 命令与结果

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| 快照脚本回归 | `python scripts/test_verify_upstream_snapshot.py`；Python 3.13.1 | 0 | 11 tests OK |
| 快照校验 | `python scripts/verify-upstream-snapshot.py ... --git-repo ... --expect-files 256` | 0 | `verified 256/256`; `git.verified 256/256`; `RESULT PASS` |
| 扫描分类单测 | `npm run security:test`；Node 24.21.0 | 0 | 19/19 通过；完整 BuildKit 混合输出判为 `VULN_DB_UNREACHABLE` |
| Go 漏洞复扫 | `npm run security:go`；Go 1.26.10；govulncheck v1.9.0；DB 2026-11-11 | **1** | **失败**：`VULN_REACHABLE`；`GO-2026-6859`（`net/http`），修复版本 Go 1.26.11 |
| 旧镜像否定用例 | `docker build --build-arg GO_IMAGE=golang@sha256:8ac98ca... --target go-security .` 与 `--target backend-test .`；Go 1.26.8 | **1 / 1** | 两阶段均在 `GO_TOOLCHAIN_MISMATCH` 断言处失败；未运行 govulncheck/编译 |
| Go test | 容器内 `go test ./...`；Go 1.26.10；`GOTOOLCHAIN=local` | 0 | 3 个有测试包通过 |
| Go vet | 容器内 `go vet ./...`；同上 | 0 | 无输出 |
| 规约严格校验 | `npm run spec:validate`；OpenSpec 1.13.1 | 0 | 3 passed / 0 failed |
| 骨架一键检查 | `npm run check`；Docker 29.8.0；Go 1.26.10 | 0 | 骨架通过；26 条 JSON 日志（另一次 27 条）；**不含 govulncheck** |
| 镜像核对 | `docker buildx imagetools inspect golang@sha256:a201...`；`docker run ... go version` | 0 | 索引 `a201...`；amd64 `d1f321...`；`go1.26.10`；`GOTOOLCHAIN=local` |
| 标签漂移观察 | `imagetools inspect golang:1.26.10-alpine` | 0 | 标签当前指向 `87c65a...`；本仓库仍按 `a201...` 摘要拉取 |

### 状态与边界

- **任务 1.2（历史）：** 当时证据已补齐但按指示仍不勾选；是否勾选由 Codex Review 判断。任务 1.3 未启动。当前状态见文末。
- **Go 修复（历史）：** 当时 4.2/4.3/5.4 实测通过，但按 5.3 待 5.2（Codex Review）后再勾选；4.1 因 `GO-2026-6859` 失败，3.1/5.2/5.3 不勾选。当前 1.26.11 复验状态见文末。
- `npm run check` 只代表骨架门禁，不包含 `govulncheck`、数据库、真实 AI 或完整业务门禁；其通过不能抵消 `security:go` 失败。
- 未提交、推送、创建 PR 或发送外部消息；PR 未创建。

原始输出保存在被忽略的 `tmp/security-go-final-20261118.log`（最终代码）、`tmp/security-go-20261118.log`（首轮）、`tmp/go-security-old-image-20261118.log`、`tmp/go-build-old-image-20261118.log`、`tmp/check-20261118.log`、`tmp/check-final-20261118.log`；固定快照与课程仓库原件未改。详细证据见 [上游复核](reviews/upstream-verification.md)、[Go 复验](reviews/go-toolchain-verification.md) 与 [Codex Review 清单](reviews/codex-review-1.2-go.md)。

## 2026-11-18 Go 1.26.11 升级复验（门槛修订前，历史；当前见文末“门槛修订后复验”）

本节记录在上一节“Go 1.26.10 因 `GO-2026-6859` 失败”之后进行的同主题升级复验。历史失败记录保留在上一节，不覆盖、不改写。

### 1. 环境、权限与 Docker 恢复

- 工作台策略：`danger-full-access`，审批提示禁用；`pwsh`、Git、Python、Node、npm、Docker 均可执行。
- 工具版本：Git 2.49.0.windows.1；Python 3.13.1；Node 24.21.0；npm 11.19.0；Docker 29.8.0；Docker Compose v5.5.1；OpenSpec 1.13.1。宿主机没有 Go，Go 命令全部在固定容器内执行。
- 本轮开始时 Docker 守护进程不可用：`docker info` 退出 1，原始错误为 `failed to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine ... The system cannot find the file specified`。启动本机 Docker Desktop 后复测 `docker info --format '{{.ServerVersion}}'` 与 `docker version` 均返回 `29.8.0`，容器检查才继续。
- 现场：分支 `main`；`HEAD` 与 `v0.0.1-skeleton` 均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；起始 7 个已跟踪修改 + 16 个未跟踪文件全部保留，未 reset/覆盖/暂存/提交，未移动标签。
- `.env` 是本地忽略文件；本轮只把其中的 `GO_IMAGE` 一行同步为新摘要，未读取或记录其他配置与密钥。模板仍以 `.env.example` 为准。

### 2. 漏洞与版本依据

`GO-2026-6859`（CVE-2026-97054）影响 `net/http`，范围为 “before go1.26.11, from go1.27.0-0 before go1.27.4”，披露于 2026-11-11；官方报告见 [pkg.go.dev/vuln/GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859)。2026-11-18 用 DB 2026-11-11 对 Go 1.26.10 复扫仍报 1 个代码可达漏洞，因此本轮把固定工具链升级到 Go 1.26.11；官方镜像的 `org.opencontainers.image.created` 为 `2026-11-10T18:20:48Z`。

### 3. 固定镜像与内容核对

| 项目 | 本轮值 |
| --- | --- |
| 固定引用 | `golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab` |
| 索引摘要 | `sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab` |
| `linux/amd64` 清单 | `sha256:f496f8c537ed506626ee1a6913afb32c45068a48697163c088f604cc775a0c38` |
| 镜像配置 | `GOLANG_VERSION=1.26.11`；`GOTOOLCHAIN=local` |
| 容器内 Go | `go version go1.26.11 linux/amd64`；`/usr/local/go/VERSION` = `go1.26.11` |
| 基础系统 | Alpine `3.24.4`（上一固定镜像为 3.23） |
| 标签核对 | 2026-11-18 `golang:1.26.11-alpine` 解析到同一索引 `ecb67f...`；仓库仍按摘要锁定，不用标签作为构建输入 |

### 4. 实际修改

| 文件 | 修改 |
| --- | --- |
| `.env.example` | `GO_IMAGE` 改为 `golang:1.26.11-alpine@sha256:ecb67f...`；其他镜像引用未动 |
| `backend/go.mod` | `toolchain go1.26.10` → `toolchain go1.26.11`；`go 1.26.0` 保留 |
| `Dockerfile` | `go-build` 与 `go-security` 的 `go version` 断言改为 `go1.26.11`；扫描器仍固定 `govulncheck v1.9.0` |
| `scripts/go-security.mjs` | 成功证据期望 `go1.26.11`，工具链不符提示同步更新 |
| `scripts/go-security.test.mjs` | fixture 与成功证据断言同步为 1.26.11；19 个分类/证据/漂移用例保留 |
| `openspec/changes/harden-go-build-toolchain/` | proposal、design、dependency-security spec、tasks 同步固定版本、摘要、失败语义与证据状态 |
| `docs/verification.md`、`docs/reviews/*` | 追加本轮原始结果、PR 材料与 Review 清单 |

未修改业务 Go 代码、API、数据库、上游快照、`docs/upstream.md` 的历史 Go 段、`.local/` 或原标签；未启动任务 1.3。

### 5. 命令、版本、退出码与结果

| 检查 | 命令/环境 | 版本 | 退出码 | 结果 |
| --- | --- | --- | ---: | --- |
| 分类单测 | `npm run security:test` | Node 24.21.0 | 0 | 19 tests / 19 pass / 0 fail |
| Go 漏洞复扫 | `npm run security:go` | Go 1.26.11；govulncheck v1.9.0；DB 2026-11-11 | **0** | **`No vulnerabilities found.`；0 个代码可达漏洞；`RESULT PASS`** |
| 容器内 Go test | `go test ./...`（固定镜像、`GOTOOLCHAIN=local`） | Go 1.26.11 | 0 | 3 个有测试包 `ok`；其余 `no test files` |
| 容器内 Go vet | `go vet ./...`（同上） | Go 1.26.11 | 0 | 无输出 |
| 旧镜像否定（1.26.8） | `docker build --target go-security` | Go 1.26.8 | **1** | `GO_TOOLCHAIN_MISMATCH`，未安装/运行 govulncheck |
| 旧镜像否定（1.26.8） | `docker build --target backend-test` | Go 1.26.8 | **1** | `GO_TOOLCHAIN_MISMATCH`，未编译 |
| 旧镜像否定（1.26.10） | `docker build --target go-security` | Go 1.26.10 | **1** | `GO_TOOLCHAIN_MISMATCH`，未进入扫描 |
| 规约严格校验 | `npm run spec:validate` | OpenSpec 1.13.1 | 0 | 3 passed / 0 failed（含本变更） |
| 骨架一键检查 | `npm run check`（清除继承的镜像/端口变量） | Docker 29.8.0；Go 1.26.11 | 0 | 规约/契约、Go test/vet、前端构建、独立干净副本与 26 条 JSON 日志通过；**不含 govulncheck** |

关键原始输出：

```text
image: golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
#7 0.349 go version go1.26.11 linux/amd64
#11 1.345 Go: go1.26.11
#11 1.345 Scanner: govulncheck@v1.9.0
#11 1.345 DB updated: 2026-11-11 02:51:11 +0000 UTC
#11 7.953 No vulnerabilities found.
RESULT PASS（无代码可达漏洞；工具链与扫描器证据完整）
exit 0
```

```text
go version go1.26.11 linux/amd64
local
ok  	traceable-ai-quiz/internal/platform/config	0.009s
ok  	traceable-ai-quiz/internal/platform/logging	0.008s
ok  	traceable-ai-quiz/internal/transport/httpapi	0.012s
exit 0
```

```text
#6 0.408 go version go1.26.8 linux/amd64
#6 0.419 GO_TOOLCHAIN_MISMATCH
#6 ERROR: process ... did not complete successfully: exit code: 1
exit 1
```

```text
✓ change/define-traceable-quiz-platform
✓ change/harden-go-build-toolchain
✓ spec/project-skeleton
Totals: 3 passed, 0 failed (3 items)
exit 0
```

```text
独立干净副本验收通过：健康/401/404/405/422/503、外置配置、非 root、只读根、26 条 JSON 日志。
骨架检查通过；不包含未来数据库、AI 与业务门禁。
exit 0
```

原始日志（均被 `.gitignore` 忽略）：`tmp/go-toolchain-upgrade-20261118/00-baseline.txt`、`01-image-verification.txt`、`10-security-test.log`、`11-security-go.log` 与 `.exit.txt`、`20-go-test.*`、`21-go-vet.*`、`30-old-1.26.8-go-security.*`、`31-old-1.26.8-backend-test.*`、`32-old-1.26.10-go-security.*`、`40-spec-validate.*`、`50-check.*`（首轮）、`51-check-final.*`、`52-check-final2.*`（最终树复跑）、`60-upstream-tests.*`、`61-upstream-verify.*`。

### 6. 结论、边界与未完成事项

- **安全复扫达到目标：** 新固定镜像 Go 1.26.11 + DB 2026-11-11 下 0 个代码可达漏洞，退出码 0；旧 1.26.8 与 1.26.10 镜像均被 Dockerfile 断言拒绝。该结论只覆盖本轮镜像、扫描器、漏洞库和当前 `backend` 代码。
- **`npm run check` 不是完整安全门禁：** 它不包含 `govulncheck`、数据库、真实 AI 或完整业务门禁；其通过不能替代 `security:go`，本轮两者分别记录。
- **任务 1.2 现场复跑（历史）：** 快照单测 11/11（exit 0）与快照校验 256/256（exit 0，commit `a798813...`、tree `627d261...`）当时重新执行，未修改快照；当时 1.2 仍不勾选，等待 Codex Review。当前已按文末本次证据勾选。
- **Codex Review 尚未执行（历史）：** 当时按“不创建子代理、不发送外部消息”的约束，只准备 Review 清单（[codex-review-1.2-go.md](reviews/codex-review-1.2-go.md)）与两份单主题 PR 材料，未把评审写成已通过；现在评审为可选复核。
- **任务状态（历史）：** 当时 4.1/5.2/5.3 仍未勾选；现在均按文末本次证据勾选。任务 1.2 已勾选，1.3 已启动首批但未验收。
- **PR/提交/推送/外部消息：** 均未执行；实际 PR 未创建，列为未完成。
- 升级后的任务勾选建议只在 Review 通过后提出；本轮不代替评审者勾选。

## 2026-11-18 门槛修订后复验（历史；1.3 部分已被文末浏览器补齐节取代）

本节记录“验收不再以另一成员结论为前提”后的本次复跑。上一节及更早段落保留原日期与当时结论，不覆盖、不改写；本节第 4 小节“任务 1.3 首批推进”是当时状态，当前结论见文末“任务 1.3 浏览器补齐与导入账本复核”。

### 1. 环境与现场

- 工作台 `danger-full-access`；审批提示禁用。Git 2.49.0.windows.1、Python 3.13.1、Node 24.21.0、npm 11.19.0、Docker 29.8.0、OpenSpec 1.13.1。宿主机无 Go，Go 命令均在固定容器内执行。
- 开工时 Docker 守护进程不可连接：`docker info --format '{{.ServerVersion}}'` 退出 1，原始错误为 `failed to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine ... The system cannot find the file specified`。启动本机 Docker Desktop 后复测返回 `29.8.0`，随后才执行容器检查；该失败记录不作为任何“通过”证据。
- 分支 `main`；`HEAD` 与 `v0.0.1-skeleton` 均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；既有已跟踪修改与未跟踪文件全部保留，未 reset/覆盖/暂存/提交，未移动标签。

### 2. 任务 1.2 本次复跑

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| 快照回归 | `python scripts/test_verify_upstream_snapshot.py` | 0 | `Ran 11 tests ... OK` |
| 快照校验 | `python scripts/verify-upstream-snapshot.py ... --git-repo ... --expect-files 256` | 0 | `verified 256/256`、`git.verified 256/256`、`RESULT PASS` |
| 归档字节复现 | `git -C ... -c core.autocrlf=false -c core.eol=lf archive ... a798813...` | 0 | 3794154 字节；SHA-256 `5145d9c8...`，与 `source.zip` 相同 |
| 逐文件裁定 | 解析 `docs/upstream.md` 第 5 节 256 行 | 0 | 导入 4、适配/合并 48、排除 204；编号 1–256 连续 |
| 选择集哈希 | 从归档解压 4+48 项并逐文件核对 | 0 | 52/52 大小与 SHA-256 一致；48 项仅暂存于 `tmp/` |

结论：任务 1.2 的客观条件满足，已勾选；未把独立评审写成“通过”，也不再等待另一成员结论。

### 3. Go 安全修复本次复跑

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| 分类单测 | `npm run security:test` | 0 | 19/19 通过 |
| Go 漏洞复扫 | `npm run security:go`；Go 1.26.11；govulncheck v1.9.0；DB 2026-11-11 | 0 | `No vulnerabilities found.`；0 个代码可达漏洞 |
| 容器内 Go test | 固定镜像、`GOTOOLCHAIN=local` | 0 | 3 个有测试包 ok；无测试包标注 no test files |
| 容器内 Go vet | 同上 | 0 | 无输出 |
| 旧镜像 1.26.8 | `go-security` / `backend-test` 构建 | 1 / 1 | `GO_TOOLCHAIN_MISMATCH`，未进入扫描/编译 |
| 旧镜像 1.26.10 | `go-security` 构建 | 1 | `GO_TOOLCHAIN_MISMATCH`，未进入扫描 |
| 可达漏洞路径 | 受控 1.26.10 fixture（移除版本断言） | 1 | `VULN_REACHABLE`；`GO-2026-6859` |
| Docker 不可用 | 从 PATH 移除 Docker 后运行 `security:go` | 2 | `DOCKER_UNAVAILABLE`；`spawnSync docker ENOENT` |
| 镜像漂移 | 隔离目录 `.env` 与模板不一致 | 2 | `GO_IMAGE_DRIFT` |
| 镜像索引复核（补充） | `docker buildx imagetools inspect golang@sha256:ecb67f...` | 1 | `failed to authorize ... Post https://auth.docker.io/token: EOF`；未取得远程索引。构建日志已显示同一摘要与 `go1.26.11`，不把该补充检查写成通过 |
| 规约严格校验 | `npm run spec:validate` | 0 | 4 passed / 0 failed |
| 骨架一键检查 | `npm run check`（清除继承变量；SQL 导入后再次复跑） | 0 | 26 条 JSON 日志；不含 govulncheck/数据库/AI |

结论：3.1、4.1、4.2、4.3、5.2、5.3、5.4 已按本次证据勾选；`npm run check` 仍只代表骨架门禁，不能替代 `security:go`。

### 4. 任务 1.3 首批推进

- 4 个“导入”SQL 已按原始字节写入 `backend/migrations/000_base.sql`、`001_knowledge.sql`、`002_chunk_note.sql`、`003_prompt_skills_and_sessions.sql`；目标 SHA-256 4/4 与清单一致。
- 48 个“适配/人工合并”文件已核哈希并暂存于忽略目录，未复制；原因、落点、适配边界见 [1.3 导入与适配账本](upstream-import-ledger.md)。
- 未复制任何“排除”文件，未导入业务代码、MCP 工具桥、课程材料或第三方 Swagger UI。
- **未完成：** 48 项业务适配、登录/班级/讲义回归、真实 MySQL/Qdrant 迁移执行、真实网关与完整业务门禁。任务 1.3 保持未勾选。
- **迁移注意：** `002_chunk_note.sql` 的 `ALTER TABLE ... ADD COLUMN` 依赖上游 `isAlreadyApplied` 处理重复列；本仓库尚无该迁移器，执行前必须补齐或改为受控迁移，不能假定可重复执行。

### 5. 证据与边界

- 原始日志：`tmp/acceptance-20261118/01-upstream-tests.log`、`02-upstream-verify.log`、`04-manifest-check.log`、`05-ledger.log`、`06-selected-52.log`、`10-security-test.log`、`11-security-go.log`、`12-security-docker-unavailable.log`、`13-security-drift.log`、`14-security-reachable.log`、`20-go-test.log`、`21-go-vet.log`、`30-32-*`、`40/41/60-spec-validate*.log`、`50-check.log`、`61-check-final.log`、`15-image-inspect.log`、`70-copy-audit.log`。
- **证据索引更正（2026-11-18）：** 旧索引列出的 `03-git-archive.log` 从未生成，已从索引移除，不补造旧日志。该次归档命令的产物实际是 `tmp/acceptance-20261118/git-archive-a798813-lf.zip`（3794154 字节，SHA-256 `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697`，与 `.local/upstream/a798813/source.zip` 一致）；本轮重新执行同一导出命令的新日志为 `tmp/task13-20261118/03-git-archive-rerun.log`（exit 0，同一 SHA-256）。产物是归档文件，不是命令日志，两者不混称。
- 历史通过记录（1.26.10 的 DB 2026-11-02 结果、2026-11-04 的 ACL 阻断）保留为历史，不作为本次证据。
- OpenSpec 状态：`define-traceable-quiz-platform` 2/54（1.1、1.2 完成，1.3 未勾选）；`harden-go-build-toolchain` 14/14；`evidence-based-acceptance` 23/23。`npm run spec:validate` 4 passed / 0 failed。
- 未提交、推送、发布、创建 PR 或发送外部消息；未创建子代理。

## 2026-11-18 任务 1.3 受控适配复验（当前）

本节记录在既有未提交成果上继续完成基础平台适配、真实 MySQL 迁移与登录/班级/讲义/知识库回归的结果。此前各节保留原日期与结论，不覆盖。

### 1. 现场、保护与证据索引更正

- 工作台 `danger-full-access`；未 reset、覆盖、暂存或提交既有改动；`HEAD` 与 `v0.0.1-skeleton` 仍为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`。
- 开工时 Docker 守护进程不可连接；启动本机 Docker Desktop 后 `docker version` 返回 Server 29.8.0，随后执行全部容器检查。宿主机仍无 Go，Go 命令在固定 `golang:1.26.11-alpine@sha256:ecb67f...` 容器内执行。
- 证据索引更正：`docs/verification.md` 与 `docs/reviews/upstream-verification.md` 旧索引中的 `03-git-archive.log` 从未生成，已移除；实际证据是归档产物 `tmp/acceptance-20261118/git-archive-a798813-lf.zip`（3794154 字节，SHA-256 `5145d9c8...`），本轮复跑命令日志为 `tmp/task13-20261118/03-git-archive-rerun.log`（exit 0，同一 SHA-256）。没有补造旧日志。

### 2. 迁移器与真实 MySQL 8.4 验证

实现 `backend/migrations`：命名锁、文件 SHA-256、逐语句记录、重复列/外键定义核验、已应用文件只追加检查。`000_base.sql`、`001_knowledge.sql`、`002_chunk_note.sql`、`003_prompt_skills_and_sessions.sql` 保持原始字节，SHA-256 分别为 `dc4e5a4a...`、`0d0d2ec2...`、`15457133...`、`1830ec3a...`，与清单一致。

| 检查 | 命令/环境 | 退出码 | 关键结果 |
| --- | --- | ---: | --- |
| 迁移集成测试 | `go test ./migrations -count=1 -v`；MySQL 8.4，ngram=2，隔离库 `migration_probe` | 0 | 空库首次执行 4 文件；重复执行全部 unchanged；并发 Apply 通过 |
| 002 部分恢复 | 删除 `chunk_note` 与第二条语句记录后重跑 | 0 | 跳过已存在列 1 条、补执行 1 条；两列均存在 |
| 002 列定义漂移 | 将 `requested_strategy` 改为 varchar(64) 后重跑 | 1 | `MIGRATION_SCHEMA_MISMATCH`，未静默通过 |
| 001 外键恢复 | 删除 `knowledge_active_generation_fk` 后重放 001 | 0 | 外键按列/引用/`SET NULL` 核验后重建 |
| ngram 守卫 | 连接 `--ngram_token_size=3` 实例 | 0（测试内失败断言） | `ngram_token_size must be 2, got 3` |
| 已应用文件篡改 | 修改 `schema_migrations.sha256` 后重跑 | 1 | `MIGRATION_CHECKSUM_MISMATCH`，只追加语义生效 |

原始输出：`tmp/task13-20261118/70-go-test-all.log`（迁移用例段落）。MySQL 容器版本为 `mysql:8.4@sha256:6ea90827...`，启动参数含 `--ngram_token_size=2 --character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci`。

### 3. 48 项适配与排除边界

- 48 项逐项来源哈希、实际落点、取舍与验证已写入 [导入与适配账本](upstream-import-ledger.md) 第 3 节；4 个导入 SQL 未改字节，204 个排除项未复制。
- 复制审计：仓库 150 个文件重新哈希，排除项仅 2 个 0 字节 `.gitkeep` 巧合相同；与 48 项匹配 1 个（`backend/go.sum` 为依赖输入，预期），与 4 个导入项匹配 4 个（预期）。日志 `tmp/task13-20261118/40-copy-audit.log`。
- 未导入 Swagger UI、MCP 工具桥、课程 PDF/截图、上游运行证据或真实凭证；quiz 出题预设与 `/api/tool-*` 路由已删除。
- 前端未整体复制 108KB 上游单文件，按 `features/{auth,classes,handouts,knowledge}` 重写；知识库、讲义和班级页面均无出题/工具入口。

### 4. 登录、班级、讲义回归

环境：真实 MySQL 8.4（`runtime_probe` 库）+ Qdrant 1.15.1 + 受控网关替身；api 与 worker 为同一固定构建的独立容器。

| 检查 | 命令 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| 基础平台回归 | `BASE_URL=... node scripts/regression-platform.mjs` | 0 | 26/26：管理员/教师登录、令牌、创建班级、上传/下载/删除讲义、学生加入、同班可读、跨班 403、未登录 401、不存在 404、非法上传 400、退出后令牌 401 |
| 知识库与 SSE | `BASE_URL=... node scripts/regression-knowledge.mjs` | 0 | 30/30：索引 ready、关键字/向量/混合检索、原文回表、问答 citations、SSE 6 个 delta + citations + done=complete、消息落库、学生同班检索、非成员 403 |
| 依赖不可达 | `BASE_URL=... node scripts/regression-dependency.mjs` | 0 | 7/7：停网关/Qdrant 后关键字检索仍 200，语义检索 503；未伪装成空结果 |
| MySQL 不可达 | 停 MySQL 后带令牌请求 `/api/auth/me`、`/api/classes` | 0（断言手动） | 均 503 `依赖服务暂不可用`，单请求约 4 秒，未误报 401 |

SSE 原始证据：`X-Accel-Buffering: no`；首个 delta 39 ms；`delta,delta,delta,delta,delta,delta,citations,done`。日志：`tmp/task13-20261118/23-regression-platform-fresh.log`、`24/25-regression-knowledge*.log`、`26-regression-dependency.log`、`27-db-unavailable.log`。

### 5. Go、前端、契约、浏览器与安全门禁

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| Go test | 固定 Go 1.26.11；真实 MySQL/Qdrant；`go test ./... -count=1` | 0 | 89 个 PASS/ok 行、0 FAIL、1 SKIP；格式容器用例因 `FORMAT_CHECK_DIR` 未设置跳过 |
| Go vet | 同上 | 0 | 无输出 |
| 前端构建 | `cd frontend && npm run build` | 0 | `tsc --noEmit` 与 Vite 构建通过 |
| 契约副本 | `npm run api:check` | 0 | `OpenAPI 副本一致`；40 个操作双向覆盖 |
| 规约 | `npm run spec:validate` | 0 | 4 passed / 0 failed |
| 浏览器 | `BASE_URL=http://127.0.0.1:5173 node scripts/browser-smoke.mjs` | 0 | 1440/768/375 px、登录页、探测失败/重试、无水平溢出、无控制台异常 |
| 骨架门禁 | 清除继承的 Compose 环境变量后 `npm run check` | 0 | 独立干净副本通过；27 条 JSON 日志；不含数据库/AI/完整业务门禁 |
| Go 漏洞复扫 | `npm run security:go`；Go 1.26.11；govulncheck v1.9.0；DB 2026-11-11 | 0 | `No vulnerabilities found.`；0 个代码可达漏洞；1 个模块漏洞未被代码调用 |

说明：`npm run check` 仍只证明骨架、契约、Go/前端构建和隔离容器；本轮业务结论来自上面的真实 MySQL/Qdrant 回归。`docker compose --profile platform config` 在默认与 platform 两种模式下均 exit 0，但完整的五服务 `up`、就绪探针与 nginx 端到端 SSE 仍归任务 1.4，未记为通过。

### 6. 状态与剩余阻断

- 任务 1.3 的 48 项适配、真实 MySQL 迁移、登录/班级/讲义回归、知识库/SSE 协议回归、前端构建、契约与 Go 漏洞复扫均有本轮证据。
- **未执行/阻断（不计为通过）：** 真实课程网关与真实模型质量（无凭证）；`docker compose --profile platform up` 五服务完整启动与 nginx 端到端 SSE（任务 1.4）；FORMAT_CHECK_DIR 容器内 PDF/DOC/PPT 解析验收；出站域名白名单、租约/幂等/发布事务（任务 4/6）。
- 恢复步骤：配置真实 `GATEWAY_BASE_URL`/`EMBEDDING_MODEL`/`CHAT_MODEL` 与密钥后，用同一 `regression-knowledge.mjs` 复跑；执行 `docker compose --profile platform up --build -d --wait` 后在 `http://127.0.0.1:18080` 复跑登录/讲义/SSE；设置 `FORMAT_CHECK_DIR` 后复跑 worker 提取用例。
- 初始化脚本：在临时副本执行 `powershell -NoProfile -ExecutionPolicy Bypass -File scripts/setup.ps1`，exit 0，生成 36 位十六进制 DB/管理员口令；在当前工作区执行时检测到既有 `.env`，未覆盖（SHA-256 前后一致）。
- OpenSpec：`define-traceable-quiz-platform` 3/54（1.1、1.2、1.3 完成）；`harden-go-build-toolchain` 14/14；`evidence-based-acceptance` 23/23；`npm run spec:validate` 4 passed / 0 failed。
- 未提交、未推送、未发布、未创建 PR、未发送外部消息、未创建子代理。

## 2026-11-18 任务 1.3 浏览器补齐与导入账本复核（当前）

本节记录在既有 1.3 适配成果上补齐浏览器业务验收、修正导入账本状态并复核勾选依据的结果。上一节及更早记录保留原日期与结论，不覆盖。

### 1. 环境、现场与隔离

- 环境：Windows 11；Git 2.49.0.windows.1；Node 24.21.0；npm 11.19.0；Docker 29.8.0；Docker Compose v5.5.1；Playwright 1.63.0；OpenSpec 1.13.1。
- 开工时 Docker 守护进程仍不可连接：`docker info --format '{{.ServerVersion}}'` 退出 **1**，原始错误为 `failed to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine ... The system cannot find the file specified`。启动本机 Docker Desktop 后复测返回 **29.8.0**，后续容器与浏览器检查才继续；没有把历史容器日志当作本轮结果。
- Git：分支 `main`；`HEAD` 与 `v0.0.1-skeleton` 均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；既有未提交改动全部保留，未 reset、覆盖、暂存或提交，未移动标签。
- 隔离环境：Compose 项目 `t13browser`，web `http://127.0.0.1:18082`；MySQL 8.4、Qdrant 1.15.1、api、worker 均为本轮独立容器/卷；课程网关替身监听 `127.0.0.1:8082`，使用 4 维合成向量与固定合成回答。业务库为隔离的 `teaching`，Go 测试另建 `browser_probe`，不使用演示数据。
- 观察到的部署限制：重建 api 容器后，web 仍缓存旧上游地址，`/health` 短暂返回 503；重启 web 后恢复。该依赖顺序/DNS 刷新问题归任务 1.4，不写成已修复。

### 2. 本轮实际修改

| 文件 | 修改 |
| --- | --- |
| `scripts/browser-smoke.mjs` | 从登录页烟测扩展为完整浏览器回归：管理员创建唯一教师、页面登录、班级创建/详情/成员、讲义非法上传/503 重试/上传/下载字节比对、知识库空态/加载/503 重试/索引/ready/关键字与向量检索/原文回表/原讲义下载、401/403/404、跨班不泄露、网关不可达与恢复、三视口布局。 |
| `scripts/task13-gateway-stub.mjs` | 增加仅限本机回环的 `/__control/down|up`，用于受控验证依赖不可达；仍只返回合成结果。 |
| `compose.yaml` | 为 worker 补 `API_LISTEN_HOST` 与三个 HTTP 超时变量；worker 复用配置校验器，缺失时反复 `CONFIG_INVALID` 退出。 |
| `backend/internal/platform/legacyapp/app.go` | 新增 `writeError`，把外层 `X-Request-ID` 回传到业务错误体；保留原有 `error` 字段兼容前端。 |
| `backend/cmd/worker/main.go` | 把旧平台标准日志重定向到 JSON 日志器；修复 worker 索引日志出现非 JSON 行的问题。 |
| `docs/upstream-import-ledger.md` | 开头与第 1/6 节改为“48 项已适配/合并落地”，48 个 `tmp/` 源文件是核验副本而非待适配；补本轮浏览器与修复证据。 |
| `README.md` | 浏览器命令补管理员账号、产物目录，并说明会写隔离业务数据。 |
| `openspec/changes/define-traceable-quiz-platform/tasks.md` | 任务 1.3 证据补本轮 35/35 浏览器覆盖、账本修正与两个缺陷修复。 |

未提交、推送、发布、创建 PR 或发送外部消息；未创建子代理。

### 3. 命令、退出码与关键结果

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| Docker 恢复 | `docker info --format '{{.ServerVersion}}'`，启动 Docker Desktop 前后 | 1 → 0 | 先复现不可连接；恢复后 Server 29.8.0 |
| Compose 默认配置 | `docker compose --env-file <隔离 .env> config --quiet` | 0 | 配置可解析 |
| Compose platform 配置 | 同上加 `--profile platform` | 0 | 五服务配置可解析 |
| 浏览器回归（首次） | `node scripts/browser-smoke.mjs`；隔离环境 | **1** | 发现两处问题：`getByText('索引状态')` 严格模式命中 2 元素；非法上传真实 400 响应缺 `request_id`。后者是业务错误写入缺陷，已修 |
| 浏览器回归（修复后首次） | 同上；重建 API 后 | **2** | web 仍缓存旧 API 地址，`/health` 503；重启 web 后继续，未计为通过 |
| 浏览器回归（直接运行） | 同上；重启 web 后 | 0 | 35/35 检查通过；日志 `tmp/task13-browser-20261118/22-browser.log` |
| 浏览器回归（文档命令） | `npm run test:browser`；同一隔离环境 | 0 | 35/35 检查通过；1440/768/375 px；`pageErrors=[]`；日志 `23-browser-npm.log`、`browser-results.json` |
| 浏览器回归（worker 日志修复后最终） | `npm run test:browser`；重建 worker 后 | 0 | 35/35 检查通过；`pageErrors=[]`；日志 `25-browser-worker-logfix.log`、`browser-results.json` |
| worker 日志格式 | `docker logs` 逐行 `ConvertFrom-Json` | 0 | 7 行全部 JSON，非 JSON 0 行；日志 `55-worker-json-check.log` |
| 业务错误请求号探针 | Node 调用真实 API，非法 TXT 上传 | 0 | HTTP 400，body 同时含 `error` 与 `request_id`；`24-business-error-request-id.log` |
| 前端构建 | `frontend` 下 `npm run build` | 0 | `tsc --noEmit` + Vite 构建通过（35 modules） |
| 契约副本 | `npm run api:check` | 0 | `OpenAPI 副本一致` |
| 规约严格校验 | `npm run spec:validate` | 0 | 4 passed / 0 failed；最终日志 `33-spec-validate-final.log` |
| Go test（真实依赖） | 固定 Go 1.26.11 容器；MySQL 8.4 `browser_probe` + Qdrant 1.15.1；`go test ./... -count=1` | 0 | `legacyapp` 183.471s 等全部 `ok`；最终日志 `42-go-test-mysql-final.log` |
| Go vet | 同一固定 Go 1.26.11 容器；`go vet ./...` | 0 | 无输出；最终日志 `43-go-vet-final.log` |

浏览器 35 项检查覆盖：会话加载与 503 请求号/重试；班级列表加载、空态、503/重试；页面创建班级与详情加载；成员空态与同班学生；讲义空态、非法上传 400/请求号/无写入、上传 503/重试/成功；浏览器下载事件与 162 字节逐字节一致；知识库空态、无索引 `no_ready_documents`、索引状态 503/重试、索引 503/重试、45 秒内 `ready`、关键字命中正文与定位、`no_matches` 空态、向量检索真实网关 503 且不伪装为空、恢复后重试 200、原文面板与定位、原讲义下载字节一致；未登录 401、不存在班级/讲义 404、跨班读/下载/检索 403 且响应无正文、他班教师页面不显示目标班级/讲义、未登录页面不显示受保护内容、详情 403 请求号/重试；三视口无水平溢出、无页面 JavaScript 异常。

### 4. 导入账本 48 项复核

- 第 3 节表行数为 **48**；逐行解析上游路径、字节与 SHA-256，与 `.local/upstream/a798813/manifest.json` 比对，48/48 一致，0 个缺失/错配。
- 实际落点逐项检查：除第 56 项 `backend/apidoc.go` 按裁定删除并由 `backend/internal/transport/httpapi` 提供契约外，其余落点文件均存在；第 74/81/107/110/113/137 项的多落点已按实际路径核对。
- 开头与第 1/6 节已消除“48 项暂存/待适配”与后文“已适配落地”的矛盾：`tmp/` 中 48 个文件是上游源文件副本，用于核验来源，不是未完成队列。
- 第 136/137/138 项验证措辞已改为本轮实际浏览器证据；第 107/109 项补 worker 公共配置与启动结果。

### 5. 任务 1.3 状态与剩余未验证项

- **任务 1.3 保持 `[x]`。** 依据是本轮真实隔离环境中的 35/35 浏览器业务检查、真实 MySQL/Qdrant 下 Go test/vet、前端构建、`api:check`、`spec:validate` 与 48 项账本复核均通过；未使用 11 月 18 日旧浏览器日志或旧容器日志替代本轮结果。
- 仍不在任务 1.3 范围内、未验证：真实课程网关与真实模型质量（仅有合成替身）；五服务 Compose 完整 `up --build --wait`、依赖等待/就绪探针与经 nginx 的端到端 SSE（任务 1.4）；`FORMAT_CHECK_DIR` 下 PDF/DOC/DOCX/PPT/PPTX 容器格式验收；出站白名单、租约/幂等/发布事务（任务 4/6）；375 px 下知识库表格较窄但无水平溢出，视觉细化归任务 6.8。
- 本轮未重跑 `npm run security:go`；本轮没有新增依赖，上一轮 1.26.11/DB 2026-11-11 的 0 个代码可达漏洞记录保留为历史，不替代本轮 Go/MySQL 回归。
- 原始证据在 `tmp/task13-browser-20261118/`：`20-browser.log`（首次失败）、`21-browser.log`（web 503 阻断）、`22-browser.log`、`23-browser-npm.log`、`25-browser-worker-logfix.log`（最终）、`browser-results.json`、`login/classes/knowledge-{1440,768,375}.png`、`class-detail-1440.png`、`40-go-test-mysql.log`、`42-go-test-mysql-final.log`、`41-go-vet.log`、`43-go-vet-final.log`、`30-api-check.log`、`33-spec-validate-final.log`、`32-frontend-build.log`、`24-business-error-request-id.log`、`55-worker-json-check.log`。`failure.png` 为首次失败截图，保留为修复前证据。

## 2026-11-18 任务 1.4 五服务部署、探针与端到端 SSE（当前）

本节记录在任务 1.3 成果已提交后，补齐 `platform` profile 五服务 Compose、一次性迁移阶段、healthz/readyz、优雅停机与经 nginx 的真实 SSE 的结果。全部容器检查为本轮重新执行，未用 1.3 的容器日志替代。

### 1. 现场、提交边界与隔离环境

- 开工现场：`main`、`HEAD=431e1b1`，`v0.0.1-skeleton` 指向该提交，暂存区为空。先按主题提交 1.3 平台 `e5a111c`（73 文件）与治理/工具链 `c5f867c`（25 文件）；未改写历史、未移动标签、未推送、未创建 PR。1.4 改动在验证完成后单独提交。
- 环境：Windows 11；Git 2.49.0.windows.1；Node 24.21.0；npm 11.19.0；Docker 29.8.0；Docker Compose v5.5.1；Go 1.26.11（固定镜像 `golang:1.26.11-alpine@sha256:ecb67f98...`）；MySQL 8.4（`sha256:6ea90827...`）；Qdrant 1.15.1（`sha256:d122138f...`）；nginx 1.28（`sha256:a8b39bd9...`）；Alpine 3.23（`sha256:85fe1e81...`）。
- 隔离环境：Compose 项目 `t14check`，web `http://127.0.0.1:18084`；MySQL/Qdrant 不发布宿主端口，测试通过 `t14check_default` 网络访问。合成网关替身监听 `127.0.0.1:8082`，容器经 `host.docker.internal:8082` 调用；只返回 4 维合成向量与固定合成回答，不使用真实课程材料或密钥。
- 空环境另用项目 `t14empty`、web `127.0.0.1:18085`；未复用 `t14check` 的数据卷。原始日志在被忽略的 `tmp/task14-20261118/`。

### 2. 本轮实际修改

| 文件 | 修改 |
| --- | --- |
| `compose.yaml` | 新增一次性 `migrate` 服务（`-migrate`）；api/worker 用 `depends_on` 等待 mysql/qdrant 健康与 migrate 成功（`required:false` 使 default 骨架忽略未启用的 platform 服务）；api 健康检查在配置数据库时走 readyz、启动宽限 30 秒；worker 增加 30 秒停机宽限与 20 秒应用停机预算；Qdrant URL 默认指向 `qdrant:6333`。 |
| `backend/cmd/api/main.go` | 新增 `-migrate` 一次性入口与 60 秒数据库等待；移除 api 启动时执行迁移，改为 `migrations.Verify`；新增 `-healthcheck` 在平台模式检查 readyz；停机先让 readyz 返回 503 再排空。 |
| `backend/cmd/worker/main.go` | 移除 worker 迁移，改为校验迁移版本；SIGTERM 后 20 秒硬预算，超时 exit 1。 |
| `backend/migrations/embed.go` | 新增只读 `Verify`：核对全部嵌入迁移均已应用且哈希一致，不做 DDL。 |
| `backend/internal/platform/readiness/readiness.go` | 新增 2 秒预算就绪检查：MySQL ping、迁移版本、Qdrant `/readyz`；状态值固定，不回显 DSN/凭证/异常原文。 |
| `backend/internal/transport/httpapi/router.go`、`router_test.go` | 新增 `/api/healthz` 与 `/api/readyz` 公开路由、503 错误体、请求号与单元测试。 |
| `docs/openapi.json`、嵌入副本 | 新增两条运维路径的响应、错误码与 `security: []`，`npm run api:sync` 同步。 |
| `backend/cmd/web-log/nginx.conf.tmpl` | 使用 Docker DNS `127.0.0.11` + `upstream ... resolve` 动态解析 api；`/api` 关闭错误拦截以保留 readyz 错误体；SSE 响应显式回写 `X-Accel-Buffering: no`。 |
| `backend/internal/platform/legacyapp/chat.go` | SSE 响应通过 `ResponseController` 把写截止时间延长到 5 分钟流式预算，避免全局 10 秒 WriteTimeout 截断长回答。 |
| `scripts/task14-sse-probe.mjs`、`scripts/task13-gateway-stub.mjs` | 新增经 nginx 的 SSE 验收脚本（首事件、事件顺序、总时长、落库）；替身增加可配置流延迟、分片与嵌入延迟，默认行为不变。 |
| `README.md`、`docs/development.md`、`docs/project-standards.md`、`docs/api-contract.md`、`openspec/.../tasks.md` | 更新部署命令、迁移阶段、探针、超时与任务状态。 |

### 3. 五服务启动、依赖等待与一次性迁移

`docker compose --env-file <隔离 .env> config --quiet` 与 `--profile platform config --quiet` 均 exit 0；default 仅含 api/web，platform 含 mysql/qdrant/migrate/worker/api/web。

| 检查 | 命令/环境 | 退出码 | 关键结果 |
| --- | --- | ---: | --- |
| 空卷完整启动 | `docker compose --profile platform up --build -d --wait --wait-timeout 600`；`t14check` 空卷 | 0 | 总耗时 44.8 秒；mysql/qdrant/api/web healthy，worker running，migrate exit 0 |
| 迁移阶段 | `docker logs t14check-migrate-1` | 0 | 000_base 5 条、001_knowledge 6 条、002 2 条、003 3 条；`migration_complete versions=4`；api/worker 日志无迁移执行，只有版本校验 |
| 服务状态 | `docker compose ps` | 0 | 6 个定义：5 个长期服务 + 1 个一次性迁移；api/web/mysql/qdrant 均 healthy |
| 镜像 | `docker images --digests` | 0 | api `sha256:b684d9aa...`、web `sha256:f9893222...`、worker `sha256:a48cb0eb...` |

首次启动曾因 `migrate` 缺少 `API_LISTEN_HOST` 退出 1，api 随后报 `MIGRATION_NOT_READY` 并重启；补齐迁移服务公共配置后重跑成功。失败日志保留为 `10-up-build.log`、`11-up-wait.log`，未把失败尝试写成通过。

### 4. 存活与就绪探针

| 场景 | healthz | readyz | 关键响应/耗时 |
| --- | --- | --- | --- |
| 正常 | 200 | 200 | 30 ms；`{"checks":{"migrations":"ok","mysql":"ok","qdrant":"ok"},"status":"ready"}` |
| 停 MySQL | 200（161 ms） | **503**（1232 ms） | `DEPENDENCY_UNAVAILABLE`；checks `mysql=unavailable,migrations=not_ready,qdrant=ok`；未返回凭证 |
| 停 Qdrant | 200（161 ms） | **503**（631 ms） | checks `mysql=ok,migrations=ok,qdrant=unavailable` |
| 恢复 MySQL/Qdrant | 200 | 200 | 依赖恢复后立即（0 秒轮询）恢复 ready |

nginx 的 `/api` 已关闭 `proxy_intercept_errors`，上述 503 保留 API 原始 `checks` 与 `request_id`，没有被改写成通用“API 暂时不可达”。探针不调用课程网关，曲线期间付费推理调用为 0。

### 5. 经 nginx 的端到端 SSE

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| 知识库/SSE 回归 | `BASE_URL=http://127.0.0.1:18084 node scripts/regression-knowledge.mjs` | 0 | 29/29；索引 ready、检索/回表、SSE 6 delta、citations、done=complete、消息落库 |
| SSE 快流 | `node scripts/task14-sse-probe.mjs` | 0 | 15/15；`text/event-stream`、`X-Accel-Buffering: no`；首 delta 62 ms、总 176 ms；6 delta + citations + done |
| SSE 慢流（>10 秒） | 替身流延迟 1000 ms/片；`EXPECT_MIN_STREAM_MS=10000` | 0 | 15/15；12 个 delta、首 delta 75 ms、总 12227 ms、done=complete；证明全局 10 秒写超时未截断 |
| 平台回归 | `BASE_URL=http://127.0.0.1:18084 node scripts/regression-platform.mjs` | 0 | 27/27；登录、令牌、班级、成员、讲义上传/下载、401/403/404、非法上传 |

nginx 读超时 300 秒与 API SSE 5 分钟预算一致；`proxy_buffering off`、`X-Accel-Buffering: no` 与逐事件到达时间共同证明未缓冲，不是把完整响应切段伪装成流式。

### 6. api 地址变化与 nginx DNS

- 1.3 记录的缺陷是 api 容器重建后 web 缓存旧上游地址、`/health` 返回 503。本轮 nginx 改为 `resolver 127.0.0.11 valid=10s` + `upstream api_backend { server api:8081 resolve; }`。
- 实际重建 api 时 Docker 复用了原 IP（`172.22.0.4`），未触发失败；为验证动态解析，在 api 运行中把其网络地址从 `172.22.0.4` 改为 `172.22.0.250`，不重启 web。web 先返回 503，**2 秒内恢复 200**，`docker exec web wget http://api:8081/api/healthz` 也返回 200。证据 `26-api-ip-change-dns.log`。
- 该测试证明 nginx 不再永久缓存启动时地址；没有使用“重启 web”作为恢复手段。

### 7. 优雅停机

| 场景 | 操作 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| API 在途 SSE | 慢流期间 `docker stop -t 30 t14check-api-1` | 0 | 7.8 秒内 `shutdown_started`→`shutdown_complete`；SSE 已收 12 delta + citations + `done=complete`；直接查库 `chat_messages` 的 assistant 行 status=complete。探针在流结束后再 GET 会话时 API 已按预算退出，脚本该末项报失败（14/15），不是回答丢失 |
| worker 生成中 | 15 秒嵌入调用期间 `docker stop -t 30 t14check-worker-1` | 0 | 454 ms 退出；日志 `worker_stopping`→`worker_stopped`；嵌入请求以 `terminated signal received` 取消；任务仍为 `running`、attempts=1、lease_valid=1，未写 done/succeeded |
| 容器宽限 | `docker inspect` | 0 | api/worker/web `StopTimeout=30` 秒，与规约一致 |

API 的 15 秒预算用于排空在途请求；worker 的 20 秒预算用于取消外部调用并停止续租，未提交结果交由租约到期恢复。

### 8. 空环境、缺配置与凭证边界

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| 空环境骨架 | `t14empty`，`DATABASE_URL` 空，default profile | 0 | 仅 api/web；`/health` 200、`/api/healthz` 200、`/api/readyz` 503 `PLATFORM_DISABLED`；未创建 MySQL/Qdrant 容器 |
| 容器凭证 | `docker inspect` | 0 | `ADMIN_PASSWORD`、`DATABASE_URL`、`GATEWAY_API_KEY`、`EMBEDDING_API_KEY`、`CHAT_API_KEY` 均为空；无默认真实凭证 |
| 非 root/只读根 | `docker inspect` | 0 | api/worker 65532:65532，web 101:101；三者 `ReadonlyRootfs=true`；worker 的 uploads 卷 `RW=false` |
| 缺 APP_VERSION | `compose run -e APP_VERSION= api` | 1 | `CONFIG_INVALID`：`APP_VERSION is required and must be one line` |
| 缺 DATABASE_URL 迁移 | `compose run ... api -migrate` | 1 | `CONFIG_INVALID`：`migrate 需要 DATABASE_URL` |
| 缺 ADMIN_PASSWORD | 平台网络内 `compose run -e ADMIN_PASSWORD= api` | 1 | `PLATFORM_START_FAILED`：`ADMIN_PASSWORD must contain 8–72 bytes when DATABASE_URL is configured` |

### 9. Go、前端、契约、门禁与日志

| 检查 | 命令/环境 | 退出码 | 结果 |
| --- | --- | ---: | --- |
| Go test | 固定 Go 1.26.11；真实 MySQL 8.4 `go_probe`/`migration_probe` + Qdrant 1.15.1；`go test ./... -count=1` | 0 | legacyapp 203.903 s、migrations 59.821 s、config/httpapi/logging 全部 ok；无 FAIL |
| Go vet | 同一固定 Go 镜像 | 0 | 无输出 |
| 前端构建 | `frontend` 下 `npm run build` | 0 | `tsc --noEmit` + Vite；35 modules |
| 契约副本 | `npm run api:check` | 0 | `OpenAPI 副本一致`；42 个操作双向覆盖（37 业务 + 5 运维） |
| 规约 | `npm run spec:validate` | 0 | 4 passed / 0 failed |
| 骨架门禁 | 清除继承 Compose 变量后 `npm run check` | 0 | 独立干净副本；27 条 JSON 日志；健康/401/404/405/422/503、非 root、只读根通过 |
| Go 漏洞扫描 | `npm run security:go`；govulncheck v1.9.0；DB 2026-11-11 | 0 | `No vulnerabilities found`；0 个代码可达漏洞；1 个模块漏洞未被调用 |
| JSON 日志 | api/web/worker/migrate `docker logs` 逐行 `ConvertFrom-Json` | 0 | 121/102/6/5 行，非 JSON 0 行 |
| 敏感信息 | 同一日志检索管理员口令、DB 口令、网关密钥、Bearer | 0 | 命中均为 0 |

`npm run check` 仍只是骨架门禁；本节的数据库、Qdrant、nginx SSE 与停机结论来自上面的真实 Compose 环境。

### 10. 任务状态、限制与证据索引

- **任务 1.4 勾选为完成**：其功能开关、环境模板、五服务启动、依赖等待、一次性迁移、存活/就绪探针、优雅停机、空环境/缺配置与 nginx SSE 均有本轮可复核证据。
- **未验证/不计为通过**：真实课程网关与真实模型质量（仅合成替身）；Office/PDF 格式容器验收（`FORMAT_CHECK_DIR` 未设置）；8.5 的全环境隔离、日志留存/轮转与联合复核；8.6 备份恢复与 RPO/RTO；4.x/6.x 生成与教师工作台；TLS/公网部署。任务 8.5 仍保持未勾选。
- 原始证据：`tmp/task14-20261118/61-clean-up-build-wait.log`、`62-clean-stack-status.log`、`63-clean-probes.log`、`64-clean-regression-platform.log`、`65-clean-regression-knowledge.log`、`66-clean-sse-fast.log`、`67-clean-sse-slow.log`、`26-api-ip-change-dns.log`、`31-ready-mysql-down-transparent.log`、`32-ready-mysql-recover.log`、`33-ready-qdrant-down.log`、`41-shutdown-api.log`、`51-worker-shutdown.log`、`70-empty-up.log`、`71-empty-probes.log`、`72-empty-services-and-missing-config.log`、`73-missing-admin-password.log`、`80/85-go-test*.log`、`87-go-vet-final.log`、`83-frontend-build.log`、`81-api-check.log`、`82-spec-validate.log`、`90-npm-check.log`、`91-security-go.log`、`84-security-logs.log`、`86-compose-config.log`。
