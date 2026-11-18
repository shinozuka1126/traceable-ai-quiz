# Proposal

## Why

当前规约把“另一成员给出通过或阻断结论”写成勾选任务的硬性前提，导致已有可复核证据的任务 1.2 和 Go 安全修复仍停留在未勾选状态，后续 1.3 也无法按依赖启动。问题不在证据不足，而在于完成判定依赖个人结论；这会把可验证的工程门禁变成不可复现的等待条件。

## What Changes

- 新增 `acceptance-governance` 能力：任务完成与状态更新以可复核证据为准，独立评审改为可选复核，不再作为勾选前提。
- 定义统一证据记录：日期、环境与版本、命令、退出码、关键原始输出、覆盖范围、未执行项；区分本次复跑与历史结果。
- 保留安全、来源、权限、契约和测试等客观门禁；必需检查未执行、失败或依赖不可达时状态为 blocked/failed，不能写成通过。
- 风险例外仍须书面记录规则、理由、风险、补偿措施、责任人与到期日（默认最多 7 天），但不再要求另一成员审批；例外不能豁免跨班泄露、伪造来源或未审核发布，也不能把未执行/失败写成通过。
- 历史记录保留原日期与当时结论；新规则和本次复验结果只追加，不改写历史，不把历史通过当作本次复跑。
- 同步修订 `AGENTS.md`、`docs/project-standards.md`、`docs/development.md`、`docs/upstream.md`、`docs/verification.md`、`docs/reviews/` 及两个活动变更的相关工件。
- 依据证据复核任务 1.2 与 Go 安全修复；仅在客观条件满足时更新任务状态，并按依赖启动任务 1.3 的首批受控导入。

## Capabilities

### New Capabilities

- `acceptance-governance`: 规定任务完成、状态更新、证据记录、独立评审、阻断和风险例外的判定规则。

### Modified Capabilities

无。`project-skeleton` 的运行行为不变；`define-traceable-quiz-platform` 与 `harden-go-build-toolchain` 的 tasks/design/spec 只同步新的验收口径，不改变产品能力需求。

## Impact

- 受影响文档：`AGENTS.md`、`docs/project-standards.md`、`docs/development.md`、`docs/upstream.md`、`docs/verification.md`、`docs/reviews/*`。
- 受影响 OpenSpec 工件：本变更的四类工件；`define-traceable-quiz-platform` 的 tasks；`harden-go-build-toolchain` 的 proposal/design/spec/tasks。
- 受影响任务状态：任务 1.2、Go 修复 3.1/4.1–4.3/5.2–5.4；1.3 启动首批导入但不因部分完成而勾选。
- 不改变 API、数据库、前端行为、业务代码或已归档的 `v0.0.1-skeleton` 标签；不提交、不推送、不发布、不创建 PR、不发送外部消息。
