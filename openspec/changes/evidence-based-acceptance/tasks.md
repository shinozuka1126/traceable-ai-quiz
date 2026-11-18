# Tasks

本变更只修订验收治理与证据记录，不改业务运行代码。负责人：A=执行者（本轮 DeepSeek 代 A），B=徐高鹏（独立复核，可选）。每项完成必须附命令、版本、退出码或文件差异；未执行项保持未勾选。

**执行记录（2026-11-18）：** 全部任务完成；命令与退出码见 `docs/verification.md` 文末“门槛修订后复验”、`docs/upstream.md` 第 9 节 32–50、`tmp/acceptance-20261118/` 与 `docs/upstream-import-ledger.md`。独立评审未执行，仅作可选复核。

## 0. 基线与证据索引

- [x] 0.1 A 记录开工前的 `git status --porcelain=v1 -uall`、分支、`HEAD`、标签、差异清单与固定快照哈希，保存到被忽略的 `tmp/`；完成验证：清单可回放，未 reset/覆盖/暂存/提交，快照与标签未变。
- [x] 0.2 A 建立 1.2 与 Go 修复的证据索引，区分本次复跑与历史记录；完成验证：索引含日期、环境、命令、退出码与原始日志路径，历史段落未被改写。

## 1. 规约与文档修订

- [x] 1.1 A 创建 `evidence-based-acceptance` 的 proposal、spec、design、tasks；完成验证：四类工件齐全，`npm run spec:validate` 严格校验通过。
- [x] 1.2 A 修订 `AGENTS.md`、`docs/project-standards.md`、`docs/development.md`：完成判定改为可复核证据，独立评审改为可选，风险例外保留书面字段但不要求另一成员审批；完成验证：残留措辞检索无“另一成员评审后才可完成/必须由另一成员审批”硬性前置。
- [x] 1.3 A 追加 `docs/upstream.md`、`docs/verification.md`、`docs/reviews/*` 的规则说明与本次复验结果；完成验证：历史日期与结论保留，新段落标注“本次复跑”，未把历史通过写成当前结果。
- [x] 1.4 A 同步 `define-traceable-quiz-platform` 与 `harden-go-build-toolchain` 的 tasks/design/spec/proposal；完成验证：1.2 与 Go 5.2/5.3 不再以另一成员结论为前置，其他客观门禁未删减，`npm run spec:validate` 通过。

## 2. 任务 1.2 证据复核

- [x] 2.1 A 运行 `python scripts/test_verify_upstream_snapshot.py`；完成验证：11/11 通过，exit 0，日志保存。
- [x] 2.2 A 运行带 `--git-repo`、`--expect-commit`、`--expect-tree`、`--expect-files 256` 的快照校验；完成验证：`verified 256/256`、`git.verified 256/256`、`RESULT PASS`，exit 0。
- [x] 2.3 A 用固定 commit 复现 `git archive` 并比对 SHA-256；完成验证：导出 ZIP 与 `.local/upstream/a798813/source.zip` 均为 `5145d9c8...`，字节数 3794154。
- [x] 2.4 A 核对 4/48/204 逐文件裁定、敏感/第三方/种子边界与排除项未复制；完成验证：256 行编号连续、计数一致、每项有理由，未在仓库落点发现排除文件。
- [x] 2.5 A 仅在 2.1–2.4 全部通过后勾选任务 1.2 并写明本次证据；完成验证：tasks 勾选与本记录一致，未写“评审通过”。

## 3. Go 安全修复复验

- [x] 3.1 A 检查 Docker 守护进程；可用则记录版本，不可用则记录原始错误与退出码并停止依赖 Docker 的检查；完成验证：`docker info --format '{{.ServerVersion}}'` 输出或原始错误已保存。
- [x] 3.2 A 运行 `npm run security:test`、`npm run security:go`；完成验证：单测 19/19、exit 0；扫描输出含 Go 1.26.11、govulncheck v1.9.0、DB 时间、`No vulnerabilities found.`，exit 0。
- [x] 3.3 A 复跑旧 1.26.8 的 `go-security`/`backend-test` 与 1.26.10 的 `go-security`；完成验证：均在 `GO_TOOLCHAIN_MISMATCH` 处 exit 1，未进入扫描/编译。
- [x] 3.4 A 复跑容器内 `go test ./...`、`go vet ./...`、`npm run spec:validate`、`npm run check`；完成验证：Go 两条 exit 0；规约 passed；check exit 0，且记录明确不含 govulncheck/数据库/AI/完整业务门禁。
- [x] 3.5 A 按证据核查表复核镜像摘要、Go/扫描器版本、退出码、否定用例、check 边界和业务 API 未改；完成验证：核查记录逐项有命令/输出，5.2 可勾选，5.3 在 5.1/5.2 完成后更新状态。

## 4. 任务 1.3 首批推进

- [x] 4.1 A 复核 4 个“导入”SQL 与 48 个“1.3 适配/人工合并”文件的归档哈希及落点；完成验证：52/52 大小与 SHA-256 一致，落点冲突清单为空。
- [x] 4.2 A 将 4 个 SQL 按原始字节导入 `backend/migrations/`（`000_base.sql`、`001_knowledge.sql`、`002_chunk_note.sql`、`003_prompt_skills_and_sessions.sql`），建立 1.3 导入账本；完成验证：目标文件哈希与源一致，账本记录 4 项已导入、48 项待适配，未复制任何排除文件。
- [x] 4.3 A 运行与首批导入匹配的 Go test/vet、前端构建、契约与规约检查；完成验证：命令与退出码记录在案；登录/班级/讲义业务回归未实现则明确标为未执行，1.3 不勾选。
- [x] 4.4 A 记录 1.3 下一批适配顺序与仍缺的门禁；完成验证：交付说明含已完成范围、未完成项和阻断清单。

## 5. 校验与交付

- [x] 5.1 A 运行 `npm run spec:validate`，并用 `rg` 复查残留的“另一成员结论/Codex Review 前置”硬性措辞；完成验证：严格校验 passed，残留仅为历史事实或可选评审说明。
- [x] 5.2 A 最终核对 Git 状态、暂存区、固定快照、原课程仓库与 `v0.0.1-skeleton` 标签；完成验证：未提交/未暂存，快照哈希不变，标签仍指向 `431e1b1faa5098b6cc98463aba613dfcae64cb43`。
- [x] 5.3 A 输出变更、验证结果、任务状态与未完成事项；完成验证：报告不虚构成功，失败/未执行项有原因，未声称创建 PR 或发送外部消息。
