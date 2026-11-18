# Spec Delta

## Purpose

固定实际构建所使用的 Go 工具链版本与不可变镜像摘要，并提供可复现、失败关闭的 Go 漏洞扫描门禁，使骨架能在同一构建环境中证明“无代码可达的已知 Go 漏洞”，而不是用文档或另一台机器的结果替代。

## ADDED Requirements

### Requirement: 固定且可验证的 Go 构建工具链

实际构建 SHALL 使用 `.env.example` 中声明的 `GO_IMAGE`，且该值 MUST 为 `golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab`；`backend/go.mod` SHALL 声明 `toolchain go1.26.11`，同时保留 `go 1.26.0` 作为语言版本。`toolchain` 行在 `GOTOOLCHAIN=local` 下只作偏好、不单独强制补丁版本，因此 `go-build` 与 `go-security` 目标 MUST 在编译或安装扫描器前执行 `go version` 断言并得到 `go1.26.11`；断言失败时构建 MUST 以非零退出，不得继续扫描或产出通过记录。不得以宿主机其他 Go 版本、未固定标签或其他镜像替代。

#### Scenario: 使用固定镜像构建

**前置条件**：本机 Docker 可用，`.env.example` 与 `backend/go.mod` 已按本变更更新，网络可拉取固定摘要镜像。

**操作**：执行 `npm run check`，或对 `Dockerfile` 的 `backend-test` 目标执行带 `GO_IMAGE` 构建参数的 `docker build`。

**可观测结果**：构建使用 `golang:1.26.11-alpine@sha256:ecb67f...`；容器内 `go version` 输出 `go1.26.11`，所用构建目标（`go-build`，以及单独执行扫描时的 `go-security`）的版本断言退出码为 0；`go test ./...` 与 `go vet ./...` 退出码均为 0；镜像引用与摘要写入验证记录。

#### Scenario: 镜像内工具链版本不符

**前置条件**：`GO_IMAGE` 被替换为仍可拉取但内置 Go 1.26.10（或 1.26.8）的镜像，Dockerfile 的 `go version` 断言仍保留。

**操作**：执行 `npm run security:go`，或构建 `backend-test`/`go-security` 目标。

**可观测结果**：构建在 `go-build` 或 `go-security` 的版本断言处失败，退出码非 0，输出包含 `GO_TOOLCHAIN_MISMATCH` 或 `TOOLCHAIN_VERSION_MISMATCH`；不执行后续扫描，不生成通过记录。不得用 `toolchain go1.26.11` 行单独证明旧镜像会失败。若断言被移除，则由“构建成功但版本证据缺失”场景以 `EVIDENCE_INCOMPLETE` 失败。

#### Scenario: 镜像引用非法

**前置条件**：将 `GO_IMAGE` 改为空值、缺少摘要的可变标签或语法非法的引用。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令在拉取或构建前退出，退出码为 2，错误码为 `TOOLCHAIN_IMAGE_INVALID`；不生成通过记录，不把上一次成功结果复用于本次。`npm run check` 不提供该错误码；它只会在 Docker 构建阶段以 Docker 原始错误失败。

### Requirement: 可复现的 Go 漏洞扫描门禁

项目 SHALL 提供 `npm run security:go`，使用与 `npm run check` 相同的 `GO_IMAGE` 构建 `go-security` 目标，在容器内安装并运行固定版本 `govulncheck v1.9.0`，对 `backend` 的 `./...` 执行扫描。命令 MUST 输出镜像引用、Go 版本、扫描器版本、漏洞数据库更新时间和退出码；若根目录存在 `.env`，脚本 MUST 核对其中 `GO_IMAGE` 与 `.env.example` 完全一致。仅当构建输出同时包含 `go1.26.11`、`govulncheck@v1.9.0`，且 `govulncheck` 报告 0 个代码可达漏洞时，命令退出码才为 0；缺少版本证据 MUST 以退出码 1 失败。

#### Scenario: 复扫无代码可达漏洞

**前置条件**：Go 1.26.11 固定镜像可用，`govulncheck v1.9.0` 与漏洞数据库可访问，代码已升级到修复版本。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 0；输出包含 `go1.26.11`、`govulncheck@v1.9.0`、数据库更新时间；摘要行报告 0 个代码可达漏洞；记录写入 `docs/verification.md`。

#### Scenario: 本地 `.env` 镜像漂移

**前置条件**：`.env.example` 固定为 Go 1.26.11 摘要，但根目录 `.env` 的 `GO_IMAGE` 为空或指向其他镜像。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令在拉取镜像前退出，退出码为 2，错误码为 `GO_IMAGE_DRIFT`；输出同时显示 `.env` 与 `.env.example` 的值（不含其他配置），不执行 `govulncheck`，不生成通过记录。

#### Scenario: 仍存在代码可达漏洞

**前置条件**：镜像仍为含漏洞版本，或代码引入了新的可达漏洞。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 1，错误码为 `VULN_REACHABLE`；输出逐条列出漏洞编号、受影响包、修复版本与调用路径；不得写入“通过”，任务 1.2 保持未勾选，任务 1.3 不启动。

### Requirement: 失败关闭与阻断状态

扫描入口 MUST 区分通过、漏洞失败与环境阻断：0 表示无代码可达漏洞且版本证据完整；1 表示仍有可达漏洞、工具链版本不符、版本证据缺失或构建/测试失败；2 表示 Docker 守护进程、镜像仓库、Go 模块代理或漏洞数据库不可达，或 `.env` 与模板镜像漂移。任何非 0 结果 MUST 保留原始错误，不得以空命令、跳过或缓存结果冒充通过；环境阻断时 MUST 记录为 blocked，而不是 failed 或 passed。

#### Scenario: Docker 守护进程不可用

**前置条件**：Docker CLI 存在，但守护进程未启动、套接字不可访问或 `docker version` 非零退出。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令在构建前退出，退出码为 2，错误码为 `DOCKER_UNAVAILABLE`；输出保留 Docker 原始错误；不拉取镜像，不执行 `govulncheck`，不生成通过记录。

#### Scenario: 镜像仓库网络不可达

**前置条件**：镜像引用合法，但 DNS、代理或 TLS 连接在解析固定镜像元数据时失败。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 2，错误码为 `REGISTRY_UNREACHABLE`；输出保留超时、DNS 或连接错误；不得把网络故障误分类为 `TOOLCHAIN_IMAGE_NOT_FOUND`，也不得写成 0 漏洞。

#### Scenario: 镜像仓库拒绝访问

**前置条件**：Docker 已登录的账号无权拉取固定镜像，或镜像仓库返回 401/403。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 2，错误码为 `TOOLCHAIN_PULL_DENIED`；输出保留仓库返回的拒绝信息；不执行 `govulncheck`，不生成通过记录，任务保持阻断。

#### Scenario: 固定摘要不存在

**前置条件**：`GO_IMAGE` 指向仓库中不存在的标签或摘要。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 2，错误码为 `TOOLCHAIN_IMAGE_NOT_FOUND`；输出保留 `manifest unknown` 或等价信息；不把“镜像不存在”误报为“无漏洞”。

#### Scenario: 漏洞数据库不可达

**前置条件**：镜像可拉取，但 `https://vuln.go.dev` 或 Go 模块代理超时、DNS 失败或被网络策略阻断。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 2，错误码为 `VULN_DB_UNREACHABLE`；输出包含超时、DNS 或连接错误；不得把扫描器未完成写成 0 漏洞，也不得沿用历史扫描结果。

### Requirement: 扫描证据与回退边界

每次扫描 SHALL 记录执行日期（Asia/Shanghai）、`GO_IMAGE` 引用与索引摘要、容器内 `go version`、`govulncheck -version`、完整命令、退出码和关键输出；证据 MUST 与本仓库当前提交/工作区对应。回退到 Go 1.26.10、1.26.8 或其他含已知漏洞的版本 MUST 先记录书面风险例外（规则、理由、风险、补偿措施、责任人与到期日），且不得把该例外写成扫描通过；例外无需另一成员审批，但不得豁免跨班泄露、伪造来源或未审核发布。

#### Scenario: 构建成功但版本证据缺失

**前置条件**：`go-security` 构建退出码为 0，但输出未包含 `go1.26.11` 或 `govulncheck@v1.9.0`（例如 Dockerfile 被裁剪）。

**操作**：执行 `npm run security:go`。

**可观测结果**：命令退出码为 1，错误码为 `EVIDENCE_INCOMPLETE`，列出缺失的版本项；不得输出 `PASS`，不得以“构建成功”代替扫描证据。

#### Scenario: 记录一次扫描

**前置条件**：扫描已完成，结果为通过、失败或阻断之一。

**操作**：整理命令、版本、镜像摘要、退出码与关键输出。

**可观测结果**：`docs/verification.md` 新增带日期的记录；失败或阻断记录明确标注 blocked/failed；任务勾选状态只在证据完整且经评审后更新。

#### Scenario: 回退到旧工具链

**前置条件**：修复导致构建或运行回归，需要回退到 Go 1.26.10 或 1.26.8。

**操作**：提交回退并尝试执行 `npm run security:go`；若保留 Dockerfile 断言，只回退镜像/`toolchain`；若完整回退，则同时移除断言。

**可观测结果**：保留断言时，构建在版本断言处失败，退出码为 1，错误码为 `TOOLCHAIN_VERSION_MISMATCH`；完整移除断言后，回退到 1.26.10 会重新报告 1 个代码可达漏洞（`GO-2026-6859`），回退到 1.26.8 会重新报告 10 个代码可达漏洞，退出码均为 1。两种情况都不得记为通过；若未附书面风险例外（规则、理由、风险、补偿措施、责任人与到期日），回退不得合并，任务保持阻断；即使有例外，记录也只能写“例外”，不能写“通过”；例外无需另一成员审批。

## 2026-11-18 升级注记

漏洞库更新到 2026-11-11 后新披露 `GO-2026-6859`（`net/http`），Go 1.26.10 仍报告 1 个代码可达漏洞，修复版本为 Go 1.26.11。本变更据此把固定版本升级到 `golang:1.26.11-alpine@sha256:ecb67f...`，并同步 `toolchain go1.26.11`、Dockerfile 断言与扫描证据校验。升级后的复扫命令、退出码与原始输出记录在 `docs/verification.md`；本次证据完整后，4.1/5.2/5.3 按证据勾选，独立评审为可选复核，不能把升级本身或历史结果写成未经复跑的通过。
