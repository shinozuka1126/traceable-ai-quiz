# Proposal

## Why

现在的组卷是「题目生成后由教师逐题审核」，但教师真正关心的是**本次练习有没有覆盖我要的重点**：

- 组卷请求里没有「本次重点」这个概念，模型只能自由发挥，考点分布不可控。
- 生成后题目卡上虽然带知识点，但要在十几道题里逐个核对「我要求的重点考到了没有」，没有整体视图。
- 发现某个重点没考到，当前只有两条路：整卷重新生成（已审好的题白审了），或逐题盲换（换了之后仍不保证覆盖该重点）。

结果是：教师要么接受覆盖不全，要么整卷重来。需要一条「圈重点 → 看覆盖 → 只换没覆盖的那道，其余保留」的路径。

## What Changes

- 组卷请求新增可选 `focus_points`（本次重点考点，1–10 个）；每个题位按序号轮流绑定一个重点，提示词要求该题考查这个重点。
- 生成后的候选必须声明所绑定的重点：`knowledge_points` 与目标重点比对（归一化后包含匹配），不匹配按题位拒绝并计入尝试预算。
- 试卷详情新增 `focus_points` 与 `coverage`：按重点分组列出覆盖它的题目，并标出未覆盖的重点。
- 逐题替换拆成两步：先 `replacement-previews` 生成并暂存候选（返回新旧题并排对比 + 引用原文），教师确认后再 `replacement` 应用该草稿；其余题目（含已审核状态）保持不变。
- 契约：`GenerationRequest.focus_points`、`RegenerateItemRequest.focus_point`、`PaperDetail.focus_points` 与 `PaperDetail.coverage`。
- 前端：组卷表单可填重点；试卷页显示覆盖矩阵与「换题」入口。

## Capabilities

### Modified Capabilities

- `generation-runs`：提交时声明重点，题位按重点分配。
- `question-quality`：候选必须覆盖目标重点，否则拒绝。
- `teacher-workbench`：覆盖视图与定向换题。
- `api-contract`：新增字段与响应结构。

## Impact

影响 `backend/internal/quiz/{plan,httpapi,worker,prompt}`、`docs/openapi.json`、`frontend`（组卷表单与试卷视图）。**不新增表结构**：重点随 `generation_runs.parameters_json` 落库，覆盖视图由题目知识点实时计算。

## Non-goals

- 不做知识点的自动聚类或标准化词表：重点与知识点都是自由文本，用归一化后的包含匹配。
- 不改变已发布试卷的不可变规则：发布后仍不能换题。
- 不做「一次替换多道题」的批处理：一次只换一道，保证原子性与可回滚。
- 不把覆盖度当成质量指标写进评测门禁：它是教师侧的操作视图，不是质量结论。
