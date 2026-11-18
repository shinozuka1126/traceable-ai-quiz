# PR 准备：Go 构建工具链升级到 1.26.11 与安全复扫

## 状态

- **未创建 PR、未提交、未推送、未发送外部消息。**
- Base：`main`（当前引用 `431e1b1f...`）；Head：当前工作区；未创建分支。
- 主题：只处理独立变更 `harden-go-build-toolchain` 的 Go 工具链升级、扫描分类与复验。
- 不导入上游业务代码，不改业务 API，不改变任务 1.2/1.3 的验收状态（1.2 已按上游证据勾选，1.3 已启动首批但未验收），不改 `v0.0.1-skeleton` 标签。
- 当前结论：**Go 1.26.11 固定镜像复扫 0 个代码可达漏洞（exit 0）；分类单测、旧镜像否定用例、Go test/vet、spec/validate 与 check 均通过；3.1/4.1–4.3/5.2–5.4 已按本次证据勾选。** 独立评审未执行，仅作可选复核，不构成阻断。

## 变更范围

| 文件 | 变更 | 目的 |
| --- | --- | --- |
| `.env.example` | `GO_IMAGE=golang:1.26.11-alpine@sha256:ecb67f...` | 固定索引摘要，修复 `GO-2026-6859` |
| `backend/go.mod` | 保留 `go 1.26.0`，`toolchain go1.26.11` | 语言版本与工具链偏好分离 |
| `Dockerfile` | `go-build`/`go-security` 设 `GOTOOLCHAIN=local`，编译/安装扫描器前断言 `go1.26.11`；`go-security` 目标 | 旧补丁镜像失败关闭 |
| `scripts/go-security.mjs` | 成功证据改为 `go1.26.11`；按 BuildKit 失败步骤取上下文；镜像引用校验；`.env` 漂移阻断 | 失败语义可复核 |
| `scripts/go-security.test.mjs` | 19 个分类/证据/漂移/完整 BuildKit 输出单测 | 让失败语义可独立复跑 |
| `package.json` | `security:go`、`security:test` | 提供复跑入口 |
| `README.md` | 说明 `security:go` 不属于 `npm run check` | 避免误把骨架门禁当安全门禁 |
| `openspec/changes/harden-go-build-toolchain/proposal.md` | 记录 1.26.10 → 1.26.11 的升级原因与范围 | 四类工件一致 |
| `.../design.md` | D1/D2/D3/D4/D5 更新为 1.26.11 与新摘要 | 选型、强制点、证据边界 |
| `.../specs/dependency-security/spec.md` | 固定版本、断言、Scenario、升级注记同步 | 与实现和退出码一致 |
| `.../tasks.md` | 2.1/2.2/4.1/4.2/5.4 记录 1.26.11 实测；评审前不勾选 | 未通过/未评审不得记为完成 |
| `.../.openspec.yaml` | 变更元数据 | OpenSpec 识别 |
| `docs/reviews/go-toolchain-verification.md` | 本轮命令、镜像、退出码、否定用例与历史失败 | 供 Review 复现 |
| `docs/verification.md` | 追加 2026-11-18 Go 1.26.11 升级复验；保留历史 | 不把上一轮结果写成当前结果 |
| `docs/reviews/go-toolchain-pr.md` | 本 PR 文案 | 交付材料 |
| `docs/reviews/codex-review-1.2-go.md` | 跨两项变更的问题/证据/结论 | Review 清单 |

文件数为 16（≤20）。其中 `docs/verification.md` 与 `codex-review-1.2-go.md` 同时包含任务 1.2 的内容，实际提交时应拆分。

## 规模与分块评审

规模：**16 个文件，新增/修改约 1616 行**。已跟踪文件中本主题的 diff 主要为 `.env.example`（+1/−1）、`Dockerfile`（+15/−1，含上一轮安全改造）、`backend/go.mod`（+2）、`README.md`（+6）、`package.json`（+2）；`docs/verification.md` 追加 226 行（含任务 1.2 与 Go 两段）。新增文件约 1362 行：扫描脚本 301、分类单测 213、OpenSpec 工件 299、Go 复验 251、PR 文案 130、Codex 清单 168。文件数 16≤20，但行数超过默认 400 行；原因是新增可复现扫描入口、19 个失败语义用例、四类 OpenSpec 工件与逐命令证据，删减会破坏可验证性。

分块评审顺序：1) Dockerfile 版本断言与 `go-security` 目标；2) `go-security.mjs` 分类/漂移/证据；3) 分类单测（含完整 BuildKit 输出）；4) OpenSpec 四类工件；5) 验证记录与 PR 文案。脚本、单测与规约必须同块评审，不能拆成无法验证的半完成行为。

## 关键设计更正

`backend/go.mod` 保留 `go 1.26.0`，增加 `toolchain go1.26.11`。Go 官方文档说明 `toolchain` 行是建议工具链：`GOTOOLCHAIN=local` 时 `go` 命令始终使用镜像自带工具链，只有 `go` 行高于本地版本才拒绝加载。因此不能声称“Go 1.26.10 会因 `toolchain go1.26.11` 自动构建失败”。

实际强制点：

1. `.env.example` 固定 `golang:1.26.11-alpine@sha256:ecb67f...`；
2. `Dockerfile` 在 `go-build`/`go-security` 设 `ENV GOTOOLCHAIN=local`；
3. 在编译/安装扫描器前执行 `go version` 断言，失败输出 `GO_TOOLCHAIN_MISMATCH`。

2026-11-18 实测旧 1.26.8 与 1.26.10 镜像在 `go-security 2/6`、`go-build 4/5` 断言处失败，未进入 `govulncheck`/编译。

## 证据摘要

| 证据 | 值/状态 |
| --- | --- |
| 固定索引 | `sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab` |
| linux/amd64 清单 | `sha256:f496f8c537ed506626ee1a6913afb32c45068a48697163c088f604cc775a0c38` |
| 镜像配置 | `GOLANG_VERSION=1.26.11`；Alpine `3.24.4`；`GOTOOLCHAIN=local` |
| 容器内 Go | `go1.26.11 linux/amd64` |
| 扫描器 | `govulncheck@v1.9.0`；DB 2026-11-11 02:51:11 UTC |
| `security:test` | 19/19 通过，exit 0 |
| `security:go` | **exit 0；`No vulnerabilities found.`；0 个代码可达漏洞** |
| 旧镜像否定用例 | 1.26.8 `go-security`/`backend-test` 与 1.26.10 `go-security` 均 exit 1，`GO_TOOLCHAIN_MISMATCH` |
| 容器内 Go test | exit 0；3 个有测试包通过 |
| 容器内 Go vet | exit 0；无输出 |
| `spec:validate` | 3 passed / 0 failed，exit 0 |
| `check` | exit 0；骨架通过，26 条 JSON 日志；**不含 govulncheck** |
| PR / 提交 / 推送 | 未创建 / 未执行 |

## 退出码期望与实测

| 场景 | 期望 | 本轮实测 |
| --- | --- | --- |
| 构建成功，证据完整，0 个可达漏洞 | 0 `PASS` | **是（Go 1.26.11，exit 0）** |
| 可达漏洞 | 1 `VULN_REACHABLE` | 历史 1.26.10 实测；单测覆盖 |
| `go version` 不是 1.26.11 | 1 `TOOLCHAIN_VERSION_MISMATCH` | 是（1.26.8、1.26.10） |
| 构建成功但缺版本证据 | 1 `EVIDENCE_INCOMPLETE` | 单测覆盖 |
| Docker 守护进程不可用 | 2 `DOCKER_UNAVAILABLE` | 本轮启动前实测；单测覆盖 |
| 仓库拒绝拉取 | 2 `TOOLCHAIN_PULL_DENIED` | 单测覆盖；上一轮演练 |
| 镜像不存在 | 2 `TOOLCHAIN_IMAGE_NOT_FOUND` | 单测覆盖 |
| 镜像仓库网络不可达 | 2 `REGISTRY_UNREACHABLE` | 单测覆盖 |
| 漏洞库/模块代理不可达 | 2 `VULN_DB_UNREACHABLE` | 单测覆盖（完整 BuildKit 混合输出） |
| `.env` 的 `GO_IMAGE` 漂移 | 2 `GO_IMAGE_DRIFT` | 单测覆盖；本轮 `.env` 已同步，未触发 |
| 其他构建失败 | 1 `SCAN_FAILED` | 单测覆盖 |

## 复跑命令

```powershell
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

旧镜像否定用例：

```powershell
docker build --progress=plain `
  --build-arg GO_IMAGE=golang@sha256:8ac98ca534ac3f51e1f420a1dd2c15e74c75cfa0f23f3ad27eb5d7236c349a0c `
  --build-arg NODE_IMAGE=node:24-alpine@sha256:ebfe2f90462722a7a4de65e91990e97fe0d401c70e0e762c5b53302f905ec1c1 `
  --build-arg NGINX_IMAGE=nginx:1.28-alpine@sha256:a8b39bd9cf0f83869a2162827a0caf6137ddf759d50a171451b335cecc87d236 `
  --build-arg ALPINE_IMAGE=alpine:3.23@sha256:85fe1e81d6758c208f3e1eed4338a1997e19d4be002d4dd32d3100c9a8c010a0 `
  --target go-security .
```

`npm run check` 前若 Shell 已导出 `GO_IMAGE/WEB_PORT/COMPOSE_PROJECT_NAME` 等变量，应先清除，避免覆盖冒烟目录的 `.env`。

## 回退

- 还原 `Dockerfile`、`scripts/go-security.mjs`、测试、`package.json`、`.env.example`、`backend/go.mod` 与 OpenSpec 工件；保留业务代码与其他未提交成果。
- 回退到 1.26.10 会重新出现 `GO-2026-6859`，回退到 1.26.8 会重新出现 10 个可达漏洞；没有书面风险例外（规则、理由、风险、补偿措施、责任人与到期日）时不得回退，且不能把回退写成通过；例外无需另一成员审批。
- 不改 `v0.0.1-skeleton` 标签，不删除历史验证记录。

## 未完成与可选复核

- 已完成：3.1/4.1–4.3/5.2–5.4 证据复跑与勾选；任务 1.2 已勾选，1.3 已启动首批。
- 未完成：PR 创建；未提交、推送或发送外部消息；1.3 业务适配与登录/班级/讲义回归。
- 可选复核重点：`toolchain` 行是否仍被误写为强制、Dockerfile 断言是否在正确阶段、分类是否按失败步骤取上下文、`.env` 漂移是否阻断、成功证据是否足够，以及 1.26.11 升级是否完整同步到 `.env.example`、`go.mod`、Dockerfile、脚本、测试与 OpenSpec。复核意见作为建议，不作为勾选前置。
- 跨两项变更的问题与结论清单见 [独立评审清单](codex-review-1.2-go.md)。
