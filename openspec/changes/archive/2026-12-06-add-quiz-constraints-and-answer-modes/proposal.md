# Proposal

## Why

第 8 阶段接真实网关后暴露了三处「产品能力缺口」，它们是先改代码、后补规约的：按本仓库 SDD 约定，这三项必须在主规约里有对应条目，否则后续改动没有判定依据。

1. **生成侧无法表达证据强度要求**：教师或评测想要求「引用原文至少 N 个字符」「只能引用指定切片」，此前没有入口；想验证「系统会不会编造材料外内容」也没有可请求的开关。
2. **问答场景一刀切**：平台内置「解题引导」技能默认开启，问答一律回避直接答案。对学生合理，对教师查阅与自动评测错误，此前只能整班关闭技能。
3. **快速集无法在真实模型上跑**：仓库只有数据与判定实现，没有把真实响应喂进判定的执行脚本；16 例里有 3 例的输入字段在 API 中根本不存在。

## What Changes

- 组卷请求新增可选 `constraints`：`min_source_quote_chars`、`forced_chunk_ids`、`allow_outside_material`；提交期校验越界切片与拒绝位，生成后复核引用长度与切片归属。
- 问答请求新增可选 `mode`（`guided` 默认 / `direct`）：`direct` 只摘掉「解题引导」技能并追加直答指令，其余技能保留；一次性问答与 SSE 会话两条路径都支持。
- 新增真实模型快速集执行脚本 `scripts/quick-set-real.mjs` 与判定脚本 `scripts/quick-gate-real.mjs`，以 `npm run eval:quick:real` 串联；快速集 3 例改用产品支持的字段。
- 契约同步：`GenerationRequest.constraints`、`AskInput.mode`、会话消息请求体 `mode`。

## Capabilities

### Modified Capabilities

- `question-quality`：新增引用强度与限定切片的约束语义。
- `generation-runs`：新增提交期约束校验与拒绝编造的边界。
- `teacher-workbench`：问答支持按场景选择引导或直答。
- `quality-evaluation`：快速集可在真实模型上执行并按既有判定口径出结论。

## Impact

影响 `backend/internal/quiz/{generate,worker,httpapi,prompt}`、`backend/internal/platform/legacyapp/{answer,chat}.go`、`docs/openapi.json`、`frontend`（问答场景下拉）、`eval/datasets/quick/cases.jsonl`、新增两个 npm 脚本。不新增表结构，不改迁移。

## Non-goals

- 不实现 `POST /quiz/eval/runs` 与基线冻结接口（仍在 `plannedOperations` 中），因此真实基线数字仍不可得。
- 不改变「解题引导」的默认开启状态：直答必须由调用方显式选择。
- 不把快速集的关键词判定当作人工标注的替代；`真实基线数字` 与 `人工标注` 仍为未完成项。
