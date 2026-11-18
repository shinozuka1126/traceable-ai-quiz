# Tasks

本变更是独立的 Go 构建工具链安全修复，不导入上游业务代码。负责人：A=徐焜（执行），B=徐高鹏（独立复核，可选）；本轮由 DeepSeek 代 A 执行。任务按可复核证据判定，不再等待另一成员的通过/阻断结论；独立复核意见只作为建议或风险提示。每项完成必须附命令、版本、退出码或文件证据，历史结果与本次复跑分开记录。

## 1. 规划与基线

- [x] 1.1 A 建立独立 OpenSpec 变更 `harden-go-build-toolchain`，齐备 proposal、dependency-security spec、design、tasks；完成验证：`npm run spec:validate` 对该变更返回 passed，四类失败 Scenario 与退出码 0/1/2 已写明。
- [x] 1.2 A 用 Go 1.26.8 固定镜像复跑 `govulncheck ./...`，记录 10 个代码可达漏洞、受影响包、修复版本与退出码 3；完成验证：输出保留在验证记录中，作为修复前基线。

## 2. 工具链与镜像

- [x] 2.1 A 将 `.env.example` 的 `GO_IMAGE` 改为 `golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab`；完成验证：`docker buildx imagetools inspect` 显示该摘要为 `golang:1.26.11-alpine` 索引，容器内 `go version` 为 `go1.26.11`。**2026-11-18 实测 amd64 清单为 `f496f8...`，镜像 `GOLANG_VERSION=1.26.11`；标签与摘要当日一致，但本仓库仍按摘要锁定。**
- [x] 2.2 A 在 `backend/go.mod` 增加 `toolchain go1.26.11`，保留 `go 1.26.0`；完成验证：镜像内 `GOTOOLCHAIN=local` 时由固定摘要和 Dockerfile `go version` 断言保证 1.26.11。**不得声称 `toolchain` 行单独强制旧镜像失败**；该行为须按 5.4 复跑。
- [x] 2.3 A 在 `Dockerfile` 增加 `go-security` 目标，固定 `govulncheck v1.9.0`；完成验证：`docker build --target go-security` 能输出 `go version`、`govulncheck -version` 与扫描结果。

## 3. 扫描入口与失败语义

- [x] 3.1 A 新增 `scripts/go-security.mjs`，读取 `.env.example` 的 `GO_IMAGE`，执行 `go-security` 构建并映射退出码 0/1/2；完成验证：正常路径退出 0；可达漏洞退出 1；Docker 不可用、镜像不存在/无权限、镜像仓库/漏洞库/模块代理不可达退出 2；`.env` 镜像漂移 `GO_IMAGE_DRIFT` 退出 2；均保留原始错误。**2026-11-18 本次复跑：分类单测 19/19；正常路径 `security:go` exit 0；受控 Go 1.26.10 fixture 实跑 `GO-2026-6859` 可达漏洞 exit 1；移除 Docker 的 PATH 实跑 `DOCKER_UNAVAILABLE` exit 2；隔离目录 `.env` 漂移实跑 `GO_IMAGE_DRIFT` exit 2。证据见 `tmp/acceptance-20261118/10-14-*`。**
- [x] 3.2 A 在 `package.json` 增加 `"security:go": "node scripts/go-security.mjs"`，并在 README 写明它不属于 `npm run check`；完成验证：`npm run security:go` 可直接执行，`npm run check` 的脚本定义未被改写。

## 4. 复扫与骨架验证

- [x] 4.1 A 在 Go 1.26.11 镜像内运行 `govulncheck ./...`，记录 0 个代码可达漏洞；完成验证：退出码 0，输出含 `go1.26.11`、`govulncheck@v1.9.0`、数据库更新时间。**2026-11-18 本次复跑：`go1.26.11 linux/amd64`、`govulncheck@v1.9.0`、DB `2026-11-11 02:51:11 +0000 UTC`、`No vulnerabilities found.`，exit 0。历史 1.26.10 + `GO-2026-6859` 失败记录保留在 `docs/verification.md`，不作为本次结果。**
- [x] 4.2 A 运行容器内 `go test ./...` 与 `go vet ./...`；完成验证：两条命令退出码均为 0，失败时保留原始输出。**2026-11-18 本次复跑：固定 Go 1.26.11 容器、`GOTOOLCHAIN=local`，`go test ./...` exit 0（3 个有测试包 ok），`go vet ./...` exit 0（无输出）。**
- [x] 4.3 A 运行 `npm run spec:validate` 与 `npm run check`；完成验证：规约严格校验 passed；骨架检查退出 0，且记录明确 `npm run check` 不含 `govulncheck`、数据库、AI 或完整业务门禁。**2026-11-18 本次复跑：`spec:validate` 4 passed / 0 failed（含新增 `evidence-based-acceptance`），exit 0；`check` exit 0，26 条 JSON 日志，独立干净副本通过；check 边界已写明，不含 govulncheck/数据库/AI/完整业务门禁。**

## 5. 证据、评审与状态

- [x] 5.1 A 在 `docs/verification.md` 记录日期、镜像引用与摘要、Go/扫描器版本、命令、退出码、修复前后漏洞数与未执行项；完成验证：记录与实际输出一致，失败/阻断项标为 blocked/failed，不写“通过”。
- [x] 5.2 A 按证据核查表复核：镜像摘要与构建实际一致、`toolchain` 行未被误写成 `local` 强制、Dockerfile `go version` 断言生效、扫描退出码与分类顺序正确、未把 `npm run check` 写成完整安全门禁、未改业务 API 或任务勾选；完成验证：逐项有命令/输出，核查记录写入 `docs/reviews/go-toolchain-verification.md`；独立评审为可选复核，不再作为勾选前提。**2026-11-18 本次核查：固定摘要 `ecb67f...` 与容器 `go1.26.11` 一致；1.26.8 与 1.26.10 均在断言处 exit 1；正常扫描 exit 0；分类单测 19/19；`npm run check` 边界已写明。1.26.10 因 `GO-2026-6859` 失败的历史记录与本次 1.26.11 结果分开保留。**
- [x] 5.3 A 仅在 5.1/5.2 完成后更新任务状态；本轮不自行提交、推送或创建 PR，PR 交付列为未完成。**2026-11-18：5.1/5.2 已完成，3.1、4.1、4.2、4.3、5.4 按本次证据勾选；未提交、未推送、未创建 PR。**
- [x] 5.4 A 在仍可拉取的 Go 1.26.8 镜像上复跑 `go version` 断言，确认 `GO_TOOLCHAIN_MISMATCH`/`TOOLCHAIN_VERSION_MISMATCH` 失败关闭；复跑 `npm run security:test`。完成验证：保留旧镜像拒绝日志与分类单测通过输出。**2026-11-18 本次复跑：Go 1.26.8 `go-security` 与 `backend-test` 均 exit 1，Go 1.26.10 `go-security` exit 1；均出现 `GO_TOOLCHAIN_MISMATCH`，未进入 govulncheck/编译；`security:test` 19/19 通过。证据见 `tmp/acceptance-20261118/30-32-*` 与 `10-security-test.log`。**
