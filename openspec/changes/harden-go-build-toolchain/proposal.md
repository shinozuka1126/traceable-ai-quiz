# Proposal

## Why

当前实际参与构建的 `GO_IMAGE=golang:1.26-alpine@sha256:8ac98ca...` 解析为 Go 1.26.8。用同一镜像运行 `govulncheck ./...` 时，扫描器报告 10 个代码可达的标准库漏洞（`crypto/x509`、`crypto/tls`、`net/http`、`net/textproto`），退出码为 3；因此骨架的 Go 依赖安全门禁不能记为通过。该问题与上游文件导入审查相互独立，需要单独修复、单独复扫和单独记录，避免把“导入审查完成”误写成“依赖安全通过”。

2026-11-18 用漏洞库 DB 2026-11-11 复扫 Go 1.26.10 时，又发现 1 个代码可达漏洞 `GO-2026-6859`（`net/http` 的 `MaxBytesReader` 响应头竞态），影响 Go 1.26.11 之前的版本，修复版本为 Go 1.26.11。只升级到 1.26.10 无法达到“0 个代码可达漏洞”，因此本变更把固定工具链继续升级到 1.26.11，并重跑全部证据。

## What Changes

- 将实际构建镜像升级为 `golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab`，Go 1.26.11 包含 1.26.9、1.26.10 与 1.26.11 的安全修复，并修复 `GO-2026-6859`。
- 在 `backend/go.mod` 增加 `toolchain go1.26.11`，保留 `go 1.26.0` 作为语言版本；该指令只作为 `GOTOOLCHAIN=auto` 下的切换偏好，`GOTOOLCHAIN=local` 下不会单独强制补丁版本。为避免旧补丁镜像静默通过，在 Dockerfile 的 `go-build` 与 `go-security` 阶段增加 `go version` 断言，版本不符即失败关闭。
- 增加可复现的容器内扫描入口 `npm run security:go`：用同一 `GO_IMAGE` 构建 `go-security` 目标，固定 `govulncheck v1.9.0`，输出 Go/扫描器版本与退出码；若根目录 `.env` 的 `GO_IMAGE` 与模板不一致，直接阻断，避免扫描模板、部署另一镜像。
- 记录镜像引用、索引摘要、`go version`、`govulncheck -version`、命令、退出码与复扫结果；扫描不可达或仍有可达漏洞时保持阻断。
- 不修改业务接口、数据库、上游导入清单或任务 1.2/1.3 状态；不把本变更当作平台代码导入。
- **2026-11-18 升级与复验：** 漏洞库更新到 2026-11-11 后新披露 `GO-2026-6859`（`net/http`），Go 1.26.10 仍有 1 个代码可达漏洞，`npm run security:go` 退出 1；同日升级到 Go 1.26.11 固定摘要后复扫得到 **0 个代码可达漏洞，exit 0**（`No vulnerabilities found.`，DB 2026-11-11）。4.1/5.2/5.3 已按本次证据复核勾选；独立评审为可选复核，不作为勾选前提，也不能把升级本身写成未经复跑的通过。

## Capabilities

### New Capabilities

- `dependency-security`: 固定 Go 构建工具链的版本与不可变摘要，提供可复现的 Go 漏洞扫描门禁、失败关闭语义和证据记录。

### Modified Capabilities

无。`project-skeleton` 的既有 Go test/vet 要求不变；本变更新增独立的依赖扫描能力，不修改其 Requirement。

## Impact

受影响文件：`.env.example`（`GO_IMAGE`）、`backend/go.mod`（`toolchain` 偏好）、`Dockerfile`（`go-build` 版本断言与 `go-security` 目标）、`package.json`（`security:go`、`security:test` 脚本）、`scripts/go-security.mjs` 与测试（新增）、`README.md` 与 `docs/verification.md`（命令与证据）。不影响 API、数据库、前端行为或已归档的 `v0.0.1-skeleton` 标签；回退只需还原上述版本与扫描入口，但回退到 1.26.8 会重新引入已披露漏洞，必须另行记录书面风险例外，不能视为通过。
