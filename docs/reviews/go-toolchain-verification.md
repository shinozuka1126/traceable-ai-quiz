# Go 构建工具链安全修复复验记录（2026-11-18，Go 1.26.11）

本文件记录 `harden-go-build-toolchain` 在 Go 1.26.10 因 `GO-2026-6859` 失败后的同主题升级复验。历史失败轮次保留在 `docs/verification.md` 的 2026-11-18 上一节，本文件不覆盖它。

## 1. 环境、权限与现场

- 工作台策略：`danger-full-access`；审批提示禁用，无需申请权限升级。`pwsh`、Git、Python、Node、npm、Docker 均可执行。
- 工具版本：Git 2.49.0.windows.1；Python 3.13.1；Node 24.21.0；npm 11.19.0；Docker 29.8.0；Docker Compose v5.5.1；OpenSpec 1.13.1。宿主机没有 Go，Go 命令全部在固定容器内执行。
- **Docker 恢复过程：** 本轮开始时 `docker info` 退出 1，原始错误为 `failed to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine ... The system cannot find the file specified`。启动本机 Docker Desktop 后，`docker info --format '{{.ServerVersion}}'` 与 `docker version` 均返回 `29.8.0`；此后容器检查才实际执行，没有沿用旧通过记录。
- 现场：分支 `main`；`HEAD` 与 `v0.0.1-skeleton` 均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；起始 7 个已跟踪修改 + 16 个未跟踪文件全部保留，未 reset/覆盖/暂存/提交，未移动标签。
- `.env`、`.local/`、`tmp/` 均被 `.gitignore` 命中。本轮只同步 `.env` 的 `GO_IMAGE` 一行（本地忽略文件），未记录其他配置或密钥。
- 未提交、推送、发布、创建 PR 或发送外部消息；未创建子代理。

## 2. 漏洞依据与版本选择

| 项目 | 值 |
| --- | --- |
| 漏洞 | `GO-2026-6859` / `CVE-2026-97054` |
| 受影响包 | `net/http` |
| 影响范围 | “before go1.26.11, from go1.27.0-0 before go1.27.4” |
| 披露 | 2026-11-11 |
| 修复版本 | Go 1.26.11（本仓库固定 1.26 线） |
| 公告 | <https://pkg.go.dev/vuln/GO-2026-6859> |

2026-11-18 用 DB 2026-11-11 对 Go 1.26.10 复扫时仍报告 1 个代码可达漏洞（`net/http@go1.26.10`，修复版本 `1.26.11`），`npm run security:go` 退出 1。因此本轮把固定工具链从 1.26.10 升级到 1.26.11，而不是记录风险例外。

## 3. 固定镜像与内容核对

```text
GO_IMAGE=golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
```

| 项目 | 本轮实测 |
| --- | --- |
| 索引摘要 | `sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab` |
| `linux/amd64` 清单 | `sha256:f496f8c537ed506626ee1a6913afb32c45068a48697163c088f604cc775a0c38` |
| 镜像配置 | `GOLANG_VERSION=1.26.11`；`GOTOOLCHAIN=local` |
| 容器内 Go | `go version go1.26.11 linux/amd64`；`/usr/local/go/VERSION` = `go1.26.11` |
| 基础系统 | Alpine `3.24.4` |
| 创建时间注解 | `2026-11-10T18:20:48Z` |

实际执行：

```powershell
docker buildx imagetools inspect golang:1.26.11-alpine
docker run --rm golang@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab `
  sh -c 'go version; cat /usr/local/go/VERSION; cat /etc/alpine-release; go env GOTOOLCHAIN'
docker image inspect golang@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab `
  --format '{{json .Config.Env}}'
```

结果：`go version go1.26.11 linux/amd64`、`go1.26.11`、`3.24.4`、`local`；环境含 `GOLANG_VERSION=1.26.11`。

**标签与摘要：** 2026-11-18 检查时 `golang:1.26.11-alpine` 标签解析到同一索引 `ecb67f...`。仓库仍以摘要作为构建输入；以后标签漂移不会改变本仓库的固定字节。上一轮已观察到 1.26.10 标签漂移到 `87c65a...`，因此不能用标签检查替代摘要检查。

## 4. 实际修改

| 文件 | 修改 |
| --- | --- |
| `.env.example` | `GO_IMAGE` 改为 `golang:1.26.11-alpine@sha256:ecb67f...` |
| `backend/go.mod` | `toolchain go1.26.11`；`go 1.26.0` 保留 |
| `Dockerfile` | `go-build`/`go-security` 的 `go version` 断言改为 `go1.26.11`；扫描器仍为 `govulncheck v1.9.0`；`GOTOOLCHAIN=local` 保留 |
| `scripts/go-security.mjs` | `EXPECTED_GO` 与成功证据正则改为 `go1.26.11`，工具链不符提示同步 |
| `scripts/go-security.test.mjs` | fixture 与断言同步为 1.26.11；19 个用例保留 |
| `openspec/changes/harden-go-build-toolchain/` | proposal、design、dependency-security spec、tasks 同步固定版本、摘要、失败语义与证据状态 |
| `docs/verification.md`、`docs/reviews/*` | 追加本轮命令/输出/退出码、PR 材料与 Review 清单 |

未修改业务 Go 代码、API、数据库、前端、上游快照、`.local/`、`docs/upstream.md` 的历史 Go 段或原标签；未启动任务 1.3。

## 5. 复扫结果（通过）

先执行分类单测：

```powershell
npm run security:test
# tests 19 / pass 19 / fail 0
# exit 0
```

再执行真实扫描：

```powershell
npm run security:go
# image: golang:1.26.11-alpine@sha256:ecb67f...
# docker: 29.8.0
# go version go1.26.11 linux/amd64
# Go: go1.26.11
# Scanner: govulncheck@v1.9.0
# DB: https://vuln.go.dev
# DB updated: 2026-11-11 02:51:11 +0000 UTC
# No vulnerabilities found.
# RESULT PASS（无代码可达漏洞；工具链与扫描器证据完整）
# exit 0
```

结论：

- 复扫在固定镜像 Go 1.26.11、`govulncheck v1.9.0`、DB 2026-11-11 下得到 **0 个代码可达漏洞**，退出码 **0**。
- 成功证据同时包含 `go1.26.11` 与 `govulncheck@v1.9.0`；`.env` 的 `GO_IMAGE` 与模板一致，未触发 `GO_IMAGE_DRIFT`。
- 该结果只覆盖当前 `backend` 的 `./...`；1.3 导入上游代码后必须重新扫描，不能外推。

## 6. 旧镜像否定用例（失败关闭）

用仍可拉取的旧摘要分别构建，确认断言在编译/扫描前失败：

```powershell
# Go 1.26.8：go-security
docker build --progress=plain `
  --build-arg GO_IMAGE=golang@sha256:8ac98ca534ac3f51e1f420a1dd2c15e74c75cfa0f23f3ad27eb5d7236c349a0c `
  --build-arg NODE_IMAGE=... --build-arg NGINX_IMAGE=... --build-arg ALPINE_IMAGE=... `
  --target go-security .
# #6 0.408 go version go1.26.8 linux/amd64
# #6 0.419 GO_TOOLCHAIN_MISMATCH
# #6 ERROR: ... exit code: 1
# exit 1
```

```powershell
# Go 1.26.8：backend-test
docker build ... --target backend-test .
# #8 0.433 go version go1.26.8 linux/amd64
# #8 0.443 GO_TOOLCHAIN_MISMATCH
# #8 ERROR: ... exit code: 1
# exit 1
```

```powershell
# Go 1.26.10（上一固定版本）：go-security
docker build ... --build-arg GO_IMAGE=golang@sha256:a2012b4a... --target go-security .
# #6 0.446 go version go1.26.10 linux/amd64
# #6 0.457 GO_TOOLCHAIN_MISMATCH
# #6 ERROR: ... exit code: 1
# exit 1
```

结论：三个否定用例均在 `GO_TOOLCHAIN_MISMATCH` 断言处失败关闭；`go-security` 未安装或运行 `govulncheck`，`go-build` 未编译。该行为来自 Dockerfile 断言，不依赖 `backend/go.mod` 的 `toolchain` 行；`toolchain go1.26.11` 在 `GOTOOLCHAIN=local` 下仍只是偏好。

## 7. 容器内 Go test / vet

```powershell
docker run --rm -v "E:\projects\互联网小组项目\backend:/src" -w /src `
  -e GOTOOLCHAIN=local `
  golang@sha256:ecb67f... sh -c 'go version; go env GOTOOLCHAIN; go test ./...'
# go version go1.26.11 linux/amd64
# local
# ?    traceable-ai-quiz/cmd/api        [no test files]
# ?    traceable-ai-quiz/cmd/web-log    [no test files]
# ?    traceable-ai-quiz/internal/application/health [no test files]
# ?    traceable-ai-quiz/internal/domain [no test files]
# ok   traceable-ai-quiz/internal/platform/config    0.009s
# ok   traceable-ai-quiz/internal/platform/logging   0.008s
# ok   traceable-ai-quiz/internal/transport/httpapi  0.012s
# exit 0

docker run --rm -v "E:\projects\互联网小组项目\backend:/src" -w /src `
  -e GOTOOLCHAIN=local golang@sha256:ecb67f... sh -c 'go version; go env GOTOOLCHAIN; go vet ./...'
# go version go1.26.11 linux/amd64
# local
# exit 0（无输出）
```

两条命令分别取得退出码，未合并成一条“通过”。`npm run check` 内的 `backend-test` 也在同一 1.26.11 镜像上复跑了 `go test ./... && go vet ./...`，同样通过。

## 8. 规约与骨架门禁

```powershell
npm run spec:validate
# ✓ change/define-traceable-quiz-platform
# ✓ change/harden-go-build-toolchain
# ✓ spec/project-skeleton
# Totals: 3 passed, 0 failed (3 items)
# exit 0

npm run check
# 3 passed / OpenAPI 副本一致 / Go test+vet / 前端构建 /
# 独立干净副本验收通过：健康/401/404/405/422/503、外置配置、非 root、
# 只读根、26 条 JSON 日志
# 骨架检查通过；不包含未来数据库、AI 与业务门禁
# exit 0
```

`npm run check` 执行前，只在该子进程清除了继承的 `GO_IMAGE/NODE_IMAGE/NGINX_IMAGE/ALPINE_IMAGE/WEB_PORT/COMPOSE_PROJECT_NAME/APP_ENV/BUILD_COMMIT/API_PORT` 变量，避免 Shell 环境覆盖冒烟目录生成的 `.env`；未修改 `.env.example`、`.env` 或 `skeleton-smoke.mjs`。`npm run check` **不包含** `govulncheck`、数据库、真实 AI 或完整业务门禁，不能替代 `security:go`。

## 9. 历史失败轮次（保留）

升级前用 Go 1.26.10 固定镜像与 DB 2026-11-11 复扫，结果为：

```text
Vulnerability #1: GO-2026-6859
  Found in: net/http@go1.26.10
  Fixed in: net/http@go1.26.11
Your code is affected by 1 vulnerability from the Go standard library.
RESULT FAILED VULN_REACHABLE
exit 1
```

该失败记录保留在 `docs/verification.md` 的 2026-11-18 上一节，作为“为什么必须升级到 1.26.11”的证据；不能把当时的 0 漏洞历史结果当作当前结果。

## 10. 任务状态与 Review 请求（门槛修订前，历史；当前见第 12 节）

下表是门槛修订前的状态，已被第 12 节取代，保留用于审计。

| 任务 | 状态 | 依据 |
| --- | --- | --- |
| 3.1 扫描入口与失败语义 | **实测通过，待 5.2 后勾选** | 分类单测 19/19；正常路径 exit 0；可达漏洞/阻断/漂移路径有单测与历史实跑 |
| 4.1 Go 1.26.11 复扫 0 可达漏洞 | **实测通过，待 5.2 后勾选** | `security:go` exit 0；`No vulnerabilities found.`；DB 2026-11-11 |
| 4.2 容器内 Go test/vet | **实测通过，待 5.2 后勾选** | 两条命令 exit 0 |
| 4.3 spec:validate 与 check | **实测通过，待 5.2 后勾选** | 两条命令 exit 0；check 边界已注明 |
| 5.2 另一成员 Codex Review | **未勾选/未执行** | 本轮未创建子代理、未发送外部消息；清单已准备 |
| 5.3 仅 5.1/5.2 后更新状态 | **未勾选** | 依赖 5.2 |
| 5.4 旧镜像否定 + security:test | **实测通过，待 5.2 后勾选** | 1.26.8/1.26.10 均 exit 1；单测 19/19 |
| 任务 1.2 | 未勾选 | 上游证据已补齐，等待 Codex Review |
| 任务 1.3 | 未启动 | 依赖 1.2 与 Go 修复评审 |
| PR / 提交 / 推送 / 外部消息 | 未创建/未执行 | 按授权边界 |

可选复核重点（不构成勾选前置）：

1. 固定引用是否确为索引摘要 `ecb67f...`，`linux/amd64` 清单 `f496f8...` 与构建实际一致。
2. `toolchain` 行是否仍被正确描述为 `local` 下的偏好；实际强制点是否为摘要 + `GOTOOLCHAIN=local` + Dockerfile `go version` 断言。
3. 旧 1.26.8/1.26.10 镜像是否都在断言处失败、未进入编译/扫描。
4. 成功证据是否同时校验 Go 版本、扫描器版本、数据库时间与 0 可达漏洞。
5. 是否错误地把 `npm run check` 当作完整安全门禁，或把 1.26.11 结果外推到未导入的代码。
6. 4.1/5.2/5.3 在 Review 前是否保持未勾选。

## 11. 复现命令

```powershell
git status --porcelain=v1 -uall
git branch --show-current
git rev-parse HEAD
git rev-parse 'v0.0.1-skeleton^{commit}'

docker info --format '{{.ServerVersion}}'
docker buildx imagetools inspect golang:1.26.11-alpine

npm run security:test
npm run security:go

docker run --rm -v "E:\projects\互联网小组项目\backend:/src" -w /src `
  -e GOTOOLCHAIN=local `
  golang@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab `
  sh -c 'go version; go env GOTOOLCHAIN; go test ./...'

docker run --rm -v "E:\projects\互联网小组项目\backend:/src" -w /src `
  -e GOTOOLCHAIN=local `
  golang@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab `
  sh -c 'go version; go env GOTOOLCHAIN; go vet ./...'

npm run spec:validate
npm run check
```

原始输出保存在被忽略的 `tmp/go-toolchain-upgrade-20261118/`：`00-baseline.txt`、`01-image-verification.txt`、`10-security-test.log`、`11-security-go.log`/`.exit.txt`、`20-go-test.*`、`21-go-vet.*`、`30-old-1.26.8-go-security.*`、`31-old-1.26.8-backend-test.*`、`32-old-1.26.10-go-security.*`、`40-spec-validate.*`、`50-check.*`（首轮）、`51-check-final.*`、`52-check-final2.*`（最终树复跑）、`60-upstream-tests.*`、`61-upstream-verify.*`。不进入 Git。

## 12. 门槛修订后结论（2026-11-18 本次复跑，当前）

第 10 节是门槛修订前的状态记录，已被本节取代；历史命令与结果保留，不覆盖。

- 5.2 从“B 按 Codex Review 给出通过/阻断结论”改为“A 按证据核查表逐项复核”。核查项均有本次命令/输出，独立评审仅作可选复核，不再作为勾选前提。
- 本次复跑命令与退出码：
  - `npm run security:test`：19/19，exit 0。
  - `npm run security:go`：Go 1.26.11、govulncheck v1.9.0、DB 2026-11-11、`No vulnerabilities found.`，exit 0。
  - 容器内 `go test ./...`：exit 0；`go vet ./...`：exit 0。
  - Go 1.26.8 `go-security`/`backend-test`：exit 1/1，`GO_TOOLCHAIN_MISMATCH`。
  - Go 1.26.10 `go-security`：exit 1，`GO_TOOLCHAIN_MISMATCH`。
  - 受控 1.26.10 fixture 可达漏洞：exit 1，`VULN_REACHABLE`，`GO-2026-6859`。
  - Docker 不可用：exit 2，`DOCKER_UNAVAILABLE`；镜像漂移：exit 2，`GO_IMAGE_DRIFT`。
  - `npm run spec:validate`：4 passed / 0 failed；`npm run check`：exit 0，26 条 JSON 日志，不含 govulncheck/数据库/AI。
  - 补充镜像索引检查：`docker buildx imagetools inspect golang@sha256:ecb67f...` 本次 exit 1（Docker Hub token `EOF`），未取得远程索引；不把该补充检查写成通过。`security:go` 构建日志显示同一摘要与容器 `go1.26.11`，构建实际仍可核对。
- 任务状态：3.1、4.1、4.2、4.3、5.2、5.3、5.4 已勾选；5.1 保持已勾选。`npm run check` 仍只代表骨架门禁，Go 结果只覆盖当前 `backend`；1.3 导入后必须重扫。
- 本次原始日志：`tmp/acceptance-20261118/10-security-test.log`、`11-security-go.log`、`12-security-docker-unavailable.log`、`13-security-drift.log`、`14-security-reachable.log`、`15-image-inspect.log`、`20-go-test.log`、`21-go-vet.log`、`30-32-*`、`41-spec-validate-new.log`、`50-check.log`。
- 未提交、推送、发布、创建 PR 或发送外部消息；未创建子代理。
