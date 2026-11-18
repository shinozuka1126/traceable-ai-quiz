# Codex Review 清单：任务 1.2 与 Go 安全修复

日期：2026-11-18（Asia/Shanghai）。本文件只列问题、证据、修正、复验状态与结论，不替代独立评审或另一成员审批。

> **2026-11-18 门槛修订后说明：** 独立评审不再作为任务勾选或启动下一任务的前置条件。本文件保留为**可选复核清单**。任务 1.2 与 Go 安全修复已按本次可复核证据勾选；未执行独立评审不等于评审通过，也不构成阻断。下面的“结论先行”“需要 Codex Review 判断的问题”和判定表保留门槛修订前的历史措辞，当前状态以本节及文末“门槛修订后状态”为准。

## 结论先行

- **任务 1.2（当前）：已按本次证据勾选。** 固定快照 256/256 字节校验、commit/tree 对象绑定、`git archive` 复现、路径/重复/别名/篡改反例均已完成并在本次复跑；4/48/204 裁定核对通过；不再等待 Codex Review。
- **任务 1.3（当前）：已启动首批 4 个 SQL 导入，未验收。** 48 个适配项、登录/班级/讲义回归与真实 MySQL/Qdrant 门禁未完成；未修改固定快照或原标签。
- **Go 安全修复（当前）：本轮通过。** Go 1.26.11 固定镜像 + `govulncheck v1.9.0` + DB 2026-11-11 复扫得到 0 个代码可达漏洞，`npm run security:go` 退出 0；历史 Go 1.26.10 的 `GO-2026-6859` 失败记录保留。
- **已通过的分项：** `security:test` 19/19；旧 Go 1.26.8 与 1.26.10 镜像在 `GO_TOOLCHAIN_MISMATCH` 处失败关闭；容器内 `go test ./...` 与 `go vet ./...` exit 0；`npm run spec:validate` 4 passed；`npm run check` exit 0（26 条 JSON 日志；不含 govulncheck）。
- **未完成/可选：** 独立评审未执行（可选，不阻断）；PR 创建未执行；1.3 业务适配未完成。未提交、推送、发布或发送外部消息。

## 1. 环境与工作区基线

| 检查 | 实际结果 |
| --- | --- |
| 工作台权限 | `danger-full-access`；审批提示禁用；`pwsh`、Git、Python、Node、npm、Docker 均可执行 |
| Docker | 开始时守护进程不可用（`docker info` exit 1，npipe 不存在）；启动 Docker Desktop 后 server/client 均 29.8.0，Compose v5.5.1 |
| 命令通道 | Git 2.49.0.windows.1；Python 3.13.1；Node 24.21.0；npm 11.19.0；OpenSpec 1.13.1 |
| 分支/HEAD | `main`；`431e1b1faa5098b6cc98463aba613dfcae64cb43` |
| 标签 | `v0.0.1-skeleton` = `431e1b1faa5098b6cc98463aba613dfcae64cb43`（未移动） |
| 工作区 | 起始 7 个已跟踪修改 + 16 个未跟踪文件；全部保留，未 reset/覆盖/暂存/提交 |
| 忽略规则 | `.env`、`.local/`、`tmp/` 均被 `.gitignore` 命中；快照 ZIP/manifest 未进入 Git |
| 本轮复跑 | 1.2 快照单测 11/11、快照校验 256/256、`security:test` 19/19、扫描/Go test/vet/spec/check 均取得新退出码 |

## 2. 问题—证据—结论

| # | 主题 | 问题/证据 | 本轮修正/动作 | 复验结果 | 结论 |
| ---: | --- | --- | --- | --- | --- |
| 1 | 权限与现场保护 | 上一轮 `pwsh` ACL 阻断，无法确认 Git 状态与改动 | 使用完全权限；先跑 `git status`、分支、标签、ignore 检查；不 reset/覆盖 | 7 修改 + 16 未跟踪全部保留；HEAD/tag `431e1b1` | **通过（现场保护）** |
| 2 | 快照 256 项字节 | 需确认修正版脚本仍可重算 | 本轮重跑脚本，重算归档、清单、256 项 | archive `5145d9c8...`；manifest `5543f3c5...`；`verified 256/256`；exit 0 | **通过** |
| 3 | 来源绑定 | 只有 ZIP + manifest 自报 commit/tree，不能证明来自 `a798813...` | 读取本机课程仓库 commit/tree；`ls-tree` 比对 256 blob；`git archive` 复现 | commit `a798813...` → tree `627d261...`；导出 ZIP SHA 与 `source.zip` 相同；`git.verified 256/256` | **通过（独立来源绑定）** |
| 4 | 脚本路径放行 | 旧脚本允许按“SHA-256+size 唯一匹配”绕过路径不一致 | 改为 ZIP 条目名与清单 `path` 逐字一致；无哈希回退 | 改名反例 exit 1，报“归档条目不在清单中” | **已修正并实测** |
| 5 | 重复 ZIP 路径 | 旧脚本用集合只记录首次，重复条目不失败 | 新增重复路径检测；清单重复 path 也失败 | 重复反例 exit 1；文件数 257≠256；`归档存在重复路径` | **已修正并实测** |
| 6 | 路径别名/大小写 | 旧脚本只按哈希匹配，`./`、大小写别名可能放行 | `path_problem` 拒绝空段/`.`/`..`/反斜杠/绝对路径；casefold 检测大小写别名 | `./` 别名 exit 1；ZIP 与清单大小写别名均 exit 1 | **已修正并实测** |
| 7 | 清单文件哈希误标 | 旧输出 `manifest.sha256` 实际是清单内 `archive_sha256` | 分开输出 `manifest.sha256` 与 `manifest.archive_sha256` | 本轮得到 `5543f3c5...` 与 `5145d9c8...` 两个不同值 | **已修正并复跑** |
| 8 | 字节篡改/清单缺项 | 旧反例未执行 | 临时副本篡改 1 字节、删除 1 项、清单加项/改字段；`scripts/test_verify_upstream_snapshot.py` | 11 tests OK，exit 0；反例均 exit 1 | **已实测失败关闭** |
| 9 | 4/48/204 计数 | 需确认 256 行逐文件表内部一致 | 静态检索与分组小计 | 导入 4 / 适配 48 / 排除 204；小计 256 | **静态通过**（不等于字节复核） |
| 10 | 敏感/第三方/种子 | 需确认排除项没有把敏感或第三方材料带入 | 逐项保留原裁定：截图/请求/PDF/课程脚本排除；Swagger 7 个 Apache-2.0；favicon 无独立许可；seeds 仅说明 | 文档与计数一致 | **静态通过** |
| 11 | 扫描误分类 | 整份 BuildKit 输出拼接：成功 `FROM docker.io/library/...` + 扫描步骤 `vuln.go.dev` 超时 → 误报 `REGISTRY_UNREACHABLE` | `extractFailureContext` 只取失败步骤上下文；无 BuildKit 结构时回退全文 | 完整 BuildKit 混合输出单测判为 `VULN_DB_UNREACHABLE`；相邻反例覆盖 registry/镜像不存在/漏洞/工具链 | **已修正并实测（单测）** |
| 12 | 分类回归 | 需要固定完整构建输出，而非只测单行片段 | 真实步骤编号、成功加载行、扫描超时、ERROR 摘要的回归用例 | 19 tests / 19 pass / 0 fail | **通过** |
| 13 | 成功证据/`.env` 漂移 | 旧脚本只看退出码；可能扫描模板却部署另一镜像 | 成功时校验 `go1.26.11` 与 `govulncheck@v1.9.0`；`.env` 与模板 `GO_IMAGE` 不一致时 exit 2 | 单测覆盖；本轮 `.env` 已同步为同一摘要，未触发漂移 | **单测通过；端到端漂移未触发** |
| 14 | 镜像摘要/Go 版本 | 需核对实际拉取摘要与 Go 版本 | 按 `ecb67f...` 摘要 inspect/run；检查 `GOLANG_VERSION=1.26.11`、`GOTOOLCHAIN=local` | 索引 `ecb67f...`；amd64 `f496f8...`；`go1.26.11 linux/amd64`；Alpine 3.24.4 | **通过** |
| 15 | 标签漂移 | 1.26.10 标签此前指向 `87c65a...`，与固定摘要不同 | 不按标签构建；继续按摘要拉取；升级后记录新标签与摘要 | 2026-11-18 `1.26.11-alpine` 标签解析到同一 `ecb67f...`；仍以摘要为构建输入 | **已识别；摘要锁定有效** |
| 16 | 旧镜像否定用例 | 需实测 `toolchain` 行不单独强制、Dockerfile 断言有效 | 用 Go 1.26.8 与 1.26.10 固定摘要分别构建 | 1.26.8 `go-security`/`backend-test`、1.26.10 `go-security` 均 exit 1，`GO_TOOLCHAIN_MISMATCH`；未运行 govulncheck/编译 | **通过** |
| 17 | 真实 Go 漏洞扫描 | 1.26.10 因 `GO-2026-6859` 失败；需升级后复扫 | 升级到 1.26.11 固定摘要并运行 `npm run security:go`（DB 2026-11-11） | **exit 0；`No vulnerabilities found.`；0 个代码可达漏洞** | **通过** |
| 18 | Go test/vet | 需在目标容器内复验 | 固定 1.26.11 镜像 + `GOTOOLCHAIN=local`，分别运行 | 两条命令 exit 0；3 个有测试包通过 | **通过** |
| 19 | spec/check | 需复验规约与骨架门禁 | `npm run spec:validate`、`npm run check`（清除继承变量） | 4 passed / 0 failed（含 `evidence-based-acceptance`）；check exit 0；26 条 JSON 日志 | **通过；check 不含 govulncheck** |
| 20 | 历史结果边界 | 2026-11-02 的 `No vulnerabilities found.` 不能当作当前结果；1.26.10 失败也不能被升级掩盖 | 文档保留 1.26.10 失败；本轮以 1.26.11 + DB 2026-11-11 输出为准 | 旧 0 漏洞结论曾被 `GO-2026-6859` 推翻；新结果有独立镜像/时间戳 | **历史记录标明；新结果有效** |
| 21 | 任务状态 | 复跑前 1.2、3.1、4.1、4.2、4.3、5.2、5.3、5.4 均未勾选；1.3 未启动 | 按本次证据核查后勾选；1.3 启动首批但未勾选 | 1.2 与 Go 任务已勾选；1.3 未勾选 | **按证据更新，未把未执行写成通过** |
| 22 | PR/外部动作 | 未获授权提交/推送/PR/外部消息 | 只准备单主题 PR 材料与 Review 清单 | 未创建 PR、未提交/推送/发送外部消息 | **明确未完成** |

## 3. 关键证据

### 3.1 固定快照与来源绑定（本轮复跑）

```text
archive.sha256            5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697
manifest.sha256           5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5
manifest.archive_sha256   5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697
commit                    a798813fe06b0657b86e0ab84285adec2fdf2875
tree                      627d2613f5de6bc038ca98837a0704226ff699c0
git.files                 256
git.verified              256/256
archive.files             256
verified                  256/256
RESULT                    PASS（归档、清单、数量、路径、逐文件大小、SHA-256、blob OID 均一致）
exit                      0
```

```text
python scripts/test_verify_upstream_snapshot.py
Ran 11 tests in 3.084s
OK
exit 0
```

### 3.2 Go 复扫通过（当前）

```text
image: golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
go version go1.26.11 linux/amd64
Go: go1.26.11
Scanner: govulncheck@v1.9.0
DB updated: 2026-11-11 02:51:11 +0000 UTC
No vulnerabilities found.
RESULT PASS（无代码可达漏洞；工具链与扫描器证据完整）
exit 0
```

### 3.3 历史失败（保留，用于解释升级）

```text
Go 1.26.10 + DB 2026-11-11
Vulnerability #1: GO-2026-6859
  Found in: net/http@go1.26.10
  Fixed in: net/http@go1.26.11
Your code is affected by 1 vulnerability from the Go standard library.
RESULT FAILED VULN_REACHABLE
exit 1
```

### 3.4 其他门禁

```text
npm run security:test     19 tests / 19 pass / 0 fail           exit 0
go test ./...            3 个有测试包通过                        exit 0
go vet ./...             无输出                                 exit 0
npm run spec:validate    3 passed / 0 failed                    exit 0
npm run check            骨架通过，26 条 JSON 日志               exit 0
旧镜像 1.26.8 go-security    GO_TOOLCHAIN_MISMATCH              exit 1
旧镜像 1.26.8 backend-test   GO_TOOLCHAIN_MISMATCH              exit 1
旧镜像 1.26.10 go-security   GO_TOOLCHAIN_MISMATCH              exit 1
```

## 4. 可选复核问题（历史标题：需要 Codex Review 判断的问题）

1. **来源绑定是否足够。** 当前证据是“commit 对象 → tree → 256 blob → `git archive` 导出字节 → manifest”，且导出 ZIP 与 `source.zip` 的 SHA-256 完全相同。manifest 自报字段不再是唯一依据。是否接受该绑定强度，请 Review 判断。
2. **1.2 是否可勾选。** 当前已按 256 项、路径反例、来源绑定与 4/48/204 裁定勾选；可选复核若发现具体缺陷，仍按缺陷复验，不以评审身份本身改变状态。
3. **Go 1.26.11 升级是否完整。** `.env.example`、`backend/go.mod`、Dockerfile 断言、`scripts/go-security.mjs`、单测 fixture 与 OpenSpec 是否全部同步；`toolchain` 行是否仍被正确描述为 `local` 下的偏好，而不是强制点。
4. **固定摘要与标签漂移。** 构建输入是索引 `ecb67f...` 与 amd64 清单 `f496f8...`，不是标签；2026-11-18 标签恰好同摘要，不能据此认为标签可替代摘要。
5. **分类边界是否还有遗漏。** 当前按最后一个 `#N ERROR` 步骤取上下文；无 BuildKit 结构回退全文。请重点检查多阶段输出、失败步骤摘要块、Docker 原始错误和 `VULN_DB_UNREACHABLE` 的区分。
6. **结论的适用范围。** 本次 0 漏洞只覆盖当前 `backend` 与 DB 2026-11-11；1.3 导入后必须重扫。4.1/5.2/5.3 已按本次证据勾选，不因缺少评审保持未完成。

## 5. 判定表

| 门禁 | 判定 |
| --- | --- |
| 环境/权限/Git 现场 | passed |
| 任务 1.2 固定快照 256 项 | passed（本轮 256/256，exit 0） |
| 任务 1.2 来源绑定 | passed（本次证据；可选复核） |
| 任务 1.2 路径/重复/别名反例 | passed（11/11，均 exit 1） |
| 任务 1.2 逐文件 4/48/204 | passed（本次计数 + 52 项哈希核对） |
| 任务 1.2 勾选 | **是，按本次证据勾选** |
| 任务 1.3 | **已启动首批 4 个 SQL，未验收** |
| Go 分类修正/回归 | passed（19/19） |
| 旧镜像失败关闭 | passed（1.26.8 两目标、1.26.10 一目标，exit 1） |
| Go test/vet | passed（exit 0） |
| `spec:validate` / `check` | passed（exit 0；check 不含 govulncheck） |
| `security:go` 0 可达漏洞 | **passed（1.26.11，DB 2026-11-11，exit 0）** |
| 4.1 / 5.2 / 5.3 | **已按本次证据勾选** |
| 3.1 / 4.2 / 4.3 / 5.4 | **已按本次证据勾选** |
| PR / 提交 / 推送 / 外部消息 | **未执行/未创建** |

## 6. 复现命令

```powershell
git status --porcelain=v1 -uall
git branch --show-current
git rev-parse HEAD
git rev-parse 'v0.0.1-skeleton^{commit}'

python scripts/test_verify_upstream_snapshot.py
python scripts/verify-upstream-snapshot.py `
  --archive .local/upstream/a798813/source.zip `
  --manifest .local/upstream/a798813/manifest.json `
  --git-repo 'E:\projects\互联网开发课程项目' `
  --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 `
  --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 `
  --expect-files 256

npm run security:test
npm run security:go
npm run spec:validate
npm run check
```

原始日志在 `tmp/go-toolchain-upgrade-20261118/` 与 `tmp/acceptance-20261118/`（被忽略，不进入 Git）。详细记录见 [上游复核](upstream-verification.md) 与 [Go 复验](go-toolchain-verification.md)。

## 7. 门槛修订后状态（2026-11-18 当前）

| 项目 | 当前状态 | 依据 |
| --- | --- | --- |
| 任务 1.2 | **已勾选** | 快照回归 11/11、`verified 256/256`、`git archive` SHA-256 一致、4/48/204 裁定；见 [上游复核](upstream-verification.md) 第 8 节 |
| 任务 1.3 | **已启动首批，未勾选** | 4 个 SQL 已导入；48 个适配项、登录/班级/讲义回归未完成；见 [导入账本](../upstream-import-ledger.md) |
| Go 3.1/4.1–4.3/5.2–5.4 | **已勾选** | 本次 Go 1.26.11 复扫 exit 0、旧镜像 exit 1、Go test/vet exit 0、spec 4 passed、check exit 0；见 [Go 复验](go-toolchain-verification.md) 第 12 节 |
| 独立评审 | **未执行，可选** | 不作为勾选前置；若提出具体缺陷，按缺陷复验或修复 |
| PR/提交/推送/外部消息 | **未执行** | 按授权边界 |

本文件不再把“Codex Review 尚未执行”作为任务 1.2 或 Go 修复的阻断理由；历史段落保留当时的判断，当前状态以本表为准。
