# Design

## Context

当前仓库没有宿主机 Go；实际构建与 `npm run check` 的 Go test/vet 都在 `GO_IMAGE` 容器内执行。最初的 `GO_IMAGE` 为 `golang:1.26-alpine@sha256:8ac98ca...`，解析出的镜像配置为 `GOLANG_VERSION=1.26.8`；用同一镜像复跑 `govulncheck ./...` 得到 10 个代码可达的标准库漏洞，退出码 3。

2026-11-18 先把固定摘要升级到 Go 1.26.10，`security:go` 在 DB 2026-11-02 下曾得到 0 漏洞；随后漏洞库更新到 DB 2026-11-11，新披露 `GO-2026-6859`（`net/http` 的 `MaxBytesReader` 响应头竞态，影响 Go 1.26.11 之前版本），Go 1.26.10 仍有 1 个代码可达漏洞，`npm run security:go` 退出 1。因此本次把固定工具链升级到 Go 1.26.11（索引摘要 `sha256:ecb67f...`），并重跑全部证据。

约束：不引入宿主机 Go；不改变业务 API；不把依赖扫描塞进 `npm run check` 而让骨架门禁隐式依赖外网；扫描器版本、镜像摘要和失败语义必须可复核。参见 proposal.md 的 Why。

## Goals / Non-Goals

**Goals:**

- 用 Go 1.26.11 固定镜像消除 Go 1.26.8 的 10 个、Go 1.26.10 的 1 个代码可达标准库漏洞，其中 `GO-2026-6859` 的修复版本为 1.26.11。
- 让构建、测试、扫描使用同一个 `GO_IMAGE` 摘要，避免“本机扫描通过、镜像仍旧”的漂移。
- 提供可复现的 `npm run security:go`，明确区分通过、漏洞失败、环境阻断。
- 把镜像引用、摘要、Go/扫描器版本、命令、退出码写入版本化证据。

**Non-Goals:**

- 不升级 MySQL、Qdrant、Node、nginx 等其他镜像。
- 不新增 Go 第三方业务依赖，不改 `go 1.26.0` 语言版本。
- 不把 `govulncheck` 加入 `npm run check`；`check` 仍只证明骨架规约、契约、Go test/vet、前端构建和隔离容器验收。
- 不处理上游导入清单、种子材料或任务 1.3；不提交、推送或创建 PR。

## Decisions

### D1 选择 Go 1.26.11，而不是 1.26.10、1.26.9 或仅升级标签

`GO-2026-6859` 的影响范围是 `net/http` 的 “before go1.26.11, from go1.27.0-0 before go1.27.4”，披露于 2026-11-11，修复版本包含 Go 1.26.11。2026-11-18 用 DB 2026-11-11 对 Go 1.26.10 复扫，仍有 1 个代码可达漏洞并使用退出码 1，因此 1.26.10 不足以满足“0 个代码可达漏洞”。Go 1.26.11 的官方镜像创建于 2026-11-10，包含该修复；它同时包含 1.26.9/1.26.10 对 `crypto/tls`、`html/template`、`net/http`、`net/textproto`、`os`、`crypto/x509` 的修复。备选“保持 1.26.10 + 书面风险例外”被否决：该漏洞在当前 `net/http` 服务路径可达，且没有业务理由承担该风险。

### D2 固定索引摘要，而不是可变标签

`golang:1.26.11-alpine` 的索引摘要为 `sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab`，其 `linux/amd64` 清单为 `sha256:f496f8c537ed506626ee1a6913afb32c45068a48697163c088f604cc775a0c38`；镜像配置 `GOLANG_VERSION=1.26.11`，基础系统为 Alpine 3.24（上一固定镜像为 3.23）。`.env.example` 使用索引摘要，保持与现有 `GO_IMAGE` 的写法一致，并允许 Docker 按主机架构选择清单；构建记录同时写索引摘要与 amd64 清单摘要，便于复核。备选“只写 `1.26.11-alpine` 标签”被否决：标签可被重新指向，无法证明构建时使用的字节。2026-11-18 检查时该标签恰好解析到 `ecb67f...`，但固定输入仍是摘要而非标签。

### D3 保留 `go 1.26.0`，但不把 `toolchain` 行当作 `local` 强制

`go 1.26.0` 表示语言版本和最低 Go 版本；把它改成 `go 1.26.11` 会把语言版本与补丁版本混为一谈。Go 官方文档说明 `toolchain` 行是“建议的工具链”，在 `GOTOOLCHAIN=local` 时 `go` 命令始终运行镜像自带的工具链；只有 `go` 行高于本地版本时才会拒绝加载。因此 `go 1.26.0` + `toolchain go1.26.11` 在 Go 1.26.10 或 1.26.8 镜像中不会仅因 `toolchain` 行而失败，不能据此声称“旧补丁版本必然构建失败”。

本变更的实际强制点因此为三层：固定索引摘要、`ENV GOTOOLCHAIN=local`、构建前 `go version` 断言。`toolchain go1.26.11` 仍然保留，供 `GOTOOLCHAIN=auto/path` 环境选择 1.26.11，但它不是本仓库 `local` 构建的强制手段。旧镜像的失败行为须在 5.4 独立复跑确认；在复跑前不得把该行为写成已实测通过。参考：[Go Toolchains](https://go.dev/doc/toolchain#select)。

### D4 在 Dockerfile 增加 `go-security` 目标，复用同一 `GO_IMAGE`

新增：

```dockerfile
FROM ${GO_IMAGE} AS go-security
ENV GOTOOLCHAIN=local
RUN go version && go version | grep -q 'go version go1\.26\.11 ' || \
    (echo 'GO_TOOLCHAIN_MISMATCH' >&2; exit 1)
RUN go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
WORKDIR /src
COPY backend/ ./
ARG SCAN_EPOCH=0
RUN echo "scan epoch: ${SCAN_EPOCH}" && go version && govulncheck -version && govulncheck ./...
```

扫描在真实构建镜像内进行，`govulncheck v1.9.0` 固定在层中；Docker 层缓存使重复扫描不必每次重新下载扫描器。脚本每次传入新的 `SCAN_EPOCH`，使扫描层失效并重新查询漏洞数据库，避免在漏洞库更新后复用旧的“无漏洞”缓存。`go version` 断言在安装扫描器前执行，旧补丁镜像即使被错误传入也会失败，而不会在扫描后仍给出“无漏洞”。备选“宿主机安装 Go/govulncheck”被否决：本仓库没有宿主机 Go，且会引入版本漂移；备选“单独 scanner 镜像”被否决：扫描器的 Go 版本可能与构建镜像不同，无法证明扫描对象与实际构建一致。

### D5 用 `scripts/go-security.mjs` 统一退出码和输出

脚本读取 `.env.example` 的四个镜像引用，要求每个都带 64 位 `@sha256:` 摘要；若根目录存在 `.env`，再核对 `GO_IMAGE` 是否与模板一致，不一致时以 `GO_IMAGE_DRIFT` 阻断，避免“扫描模板、部署另一镜像”。随后检查 `docker version`，再执行 `docker build --build-arg GO_IMAGE=... --target go-security .`。退出码映射：

- 0：构建与扫描成功，输出中同时出现 `go1.26.11` 与 `govulncheck@v1.9.0`，且无代码可达漏洞。
- 1：`govulncheck` 报告可达漏洞、`go version` 断言失败（镜像不是 1.26.11）、版本证据缺失，或 Go test/vet/构建失败。
- 2：Docker 守护进程不可用、镜像拉取被拒绝/不存在、镜像仓库/Go 模块代理/漏洞数据库不可达，或 `.env` 与模板镜像漂移（blocked）。

分类顺序固定为：Docker 守护进程 → 仓库鉴权拒绝 → 网络错误（区分镜像仓库与漏洞库/模块代理）→ 镜像不存在 → 工具链断言 → 可达漏洞 → 未知失败。`failed to resolve source metadata` 只在没有网络错误、且同一行出现 `not found` 时归为镜像不存在；不再使用裸 `: not found`，避免把 `sh: go: not found` 误判。`Vulnerability #` 仅匹配带编号的 govulncheck 发现，并要求 `Your code is affected by` 的计数大于 0。无法分类的非零结果按 1 处理并保留原文，避免把未知错误误报为通过。备选“直接在 package.json 写 docker build”被否决：无法区分 blocked 与 failed，也无法固定输出格式。

### D6 扫描入口独立于 `npm run check`

`npm run check` 继续只做规约、契约、容器 Go test/vet、前端构建和隔离容器验收；新增 `npm run security:go` 单独执行。这样离线骨架门禁不会因漏洞数据库不可达而整体失败，同时文档明确“check 通过不等于依赖扫描通过”。备选“把扫描加入 check”被否决：会改变既有门禁语义，并让每次骨架检查依赖外网；项目规范也把完整依赖扫描列为后续独立门禁。

### D7 证据写入 `docs/verification.md`

记录日期（Asia/Shanghai）、`GO_IMAGE` 引用与索引摘要、容器内 `go version`、`govulncheck -version`、完整命令、退出码、可达漏洞数量与修复版本。若扫描失败或阻断，记录原始错误和 `blocked`/`failed`，不写“通过”。镜像与工具链版本同时写进本变更 design/proposal 与 `.env.example` 注释，避免只改文档或只改一个未参与构建的本机 Go。独立复核记录写入 `docs/reviews/go-toolchain-verification.md`；`docs/verification.md` 的旧日期段落保留为历史，不覆盖。

## Risks / Trade-offs

- [漏洞数据库或模块代理不可达] → 脚本退出 2 并记录 blocked；不沿用历史结果，不把“未完成”写成 0 漏洞。
- [镜像摘要被仓库删除或平台不提供] → 固定摘要拉取失败时退出 2；需由维护者确认官方镜像仍可获取，不能改用未固定标签绕过。
- [`toolchain` 行被误当成 `local` 强制] → 已改为固定摘要 + `GOTOOLCHAIN=local` + `go version` 断言三层；5.4 必须复跑旧镜像否定用例，5.2 据此评审，不能只凭声明通过。
- [Go 1.26.11 引入行为回归] → 先跑 `go test ./...`、`go vet ./...` 与 `npm run check`；回归时按 Migration Plan 回退并记录，不能用旧版本“通过”报告。
- [Docker 层缓存复用旧扫描结果] → 脚本每次传入新的 `SCAN_EPOCH`，扫描层必失效并重新查询漏洞数据库；代码/镜像/扫描器版本变化也会使前置层失效。仍需每次记录日期与输出，不能只引用缓存。
- [扫描器分类片段随版本变化] → 固定 `govulncheck v1.9.0`；升级扫描器需单独变更并重跑全部证据。
- [只扫描 `backend`，不扫描未来导入的上游代码] → 本变更只覆盖当前骨架；1.3 导入后必须把新代码纳入同一 `./...` 扫描，不能把本次结果外推。
- [漏洞库继续新披露高于固定工具的漏洞] → 2026-11-18 用 DB 2026-11-11 复扫时，Go 1.26.10 已因 `GO-2026-6859` 失败；升级到 1.26.11 后的本轮复扫见验证记录。0 漏洞只对“本次镜像 + 本次漏洞库”成立，后续每次运行仍要重新查库；若再出现修复版本高于 1.26.11 的可达漏洞，按同一流程升级或记录书面风险例外。

## Migration Plan

1. 先完成并校验本 OpenSpec 变更（proposal/specs/design/tasks），运行 `npm run spec:validate`。
2. 更新 `.env.example` 的 `GO_IMAGE`、`backend/go.mod` 的 `toolchain`、`Dockerfile` 的 `go-build` 版本断言与 `go-security` 目标、`scripts/go-security.mjs` 的期望版本与测试 fixture。
3. 先执行 `npm run security:test` 与 `npm run security:go` 复扫；再用旧 Go 1.26.8（以及 1.26.10）镜像执行 5.4 否定用例；最后执行 `go test ./...`、`go vet ./...`（容器内）、`npm run spec:validate`、`npm run check`。
4. 记录版本、摘要、命令、退出码与结果；全部门禁通过并留有可复核证据后，按证据勾选相关任务；独立评审为可选复核，不作为勾选前提。
5. 回退：还原 `GO_IMAGE`/`toolchain`/Dockerfile/脚本并重新扫描。回退到 1.26.10 会重新出现 `GO-2026-6859`，回退到 1.26.8 会重新出现 10 个可达漏洞；两者都必须附书面风险例外（规则、理由、风险、补偿措施、责任人与到期日），且不能把回退写成通过，也无需另一成员审批。
