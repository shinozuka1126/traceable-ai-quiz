# Design

## D1 重点随运行参数落库，不新增列

`focus_points` 是 `GenerationRequest` 的字段，提交时随整份请求序列化进 `generation_runs.parameters_json`。worker 与试卷详情都从这份快照读，不需要迁移，也不存在「改了题库导致历史运行的重点变化」。

## D2 题位按序号轮流绑定重点

第 i 个题位（ordinal 从 0 起）绑定 `focus_points[i % len]`。

- 为什么不是随机：教师需要可预期的分布；轮转保证每个重点至少出现在 ⌊n/len⌋ 个题位。
- 为什么不是让模型自己分配：模型倾向挑最好写的点，覆盖不可控，且违反时无法归因。

## D3 覆盖视图由服务端按知识点计算

`coverage` 在试卷详情里返回，规则：

1. 取出该试卷所有题目的 `knowledge_points`；
2. 与每个 `focus_point` 做归一化比较（去空白、忽略大小写、互相包含即视为命中）；
3. 输出 `[{point, item_ids, covered}]`，顺序与 `focus_points` 一致。

客户端只渲染，不自己判断包含关系，避免前后端两套口径。

## D4 换题是「原子替换 + 重点约束」

复用现有 `Worker.RegenerateItem` 的原子替换：新候选通过结构、来源与重点校验后，在单事务内替换；任何一步失败旧题保持不变。

- 新增可选 `focus_point`：必须属于该运行声明的重点，否则 422。
- 新候选的 `knowledge_points` 必须命中该重点，否则以 `FOCUS_POINT_MISSED` 拒绝（失败即回滚）。
- 未指定 `focus_point` 时行为与现在完全一致。

## D5 只重置被替换题目的审核状态

替换只影响目标题：`revision+1`、`review_state` 回到 `draft`、`check_state` 回到 `pending`，并写一条检查记录。其余题目的 `revision`、`review_state` 与 `check_state` 不动——这是「保留已审好的题」的硬保证，用测试断言。

## D6 契约增量

| 位置 | 字段 | 语义 |
| --- | --- | --- |
| `GenerationRequest` | `focus_points?: string[]` | 1–10 个，每个 1–50 字，去重后不得为空串 |
| `RegenerateItemRequest` | `focus_point?: string` | 必须是该运行声明的重点之一 |
| `PaperDetail` | `focus_points?: string[]` | 本次运行声明的重点；无重点时省略或空数组 |
| `PaperDetail` | `coverage?: [{point,item_ids,covered}]` | 与 `focus_points` 同序 |

## D7 失败语义

- 提交阶段：`focus_points` 超过 10 个、含空串、重复 → 422。
- 生成阶段：候选未覆盖目标重点 → 该次尝试失败（`FOCUS_POINT_MISSED`），消耗预算，三次后题位失败。
- 替换阶段：重点不属于本次运行 → 422；候选未覆盖 → 422 `REGENERATE_FAILED`，旧题不变。

## D8 换题改为「预览 → 确认」两步，草稿落库

直接替换的问题：教师确认的不是他看到的。模型每次生成不同，预览后再生成一次会得到另一道题，等于「闭眼换题」。

因此：

1. `POST .../replacement-previews` 生成候选并**完整校验**（结构、来源、重点），校验通过后把候选与引用原文写入 `question_replacement_previews`，返回 `preview_id` 与并排对比所需的全部字段；
2. `POST .../replacement` 只接受 `preview_id`，在事务内把这份**已经看过的**候选应用到题目上，随后删除草稿；
3. 草稿默认 30 分钟过期；同一题目可有多个草稿，但应用后其余草稿作废。

不通过校验的候选**不入库**，直接返回校验失败原因，避免教师确认一道本身就是废题的候选。

## D9 覆盖视图给出「每个重点几道题」

`coverage[].item_ids` 保留（逐题定位用），前端据其长度直接显示「路由选择 5 题」。题目侧新增 `focus_points` 反查：每题命中的重点列表，供题卡显示标签与「换成 X」下拉。

## D10 应用草稿只动一道题

应用事务与逐题替换共用同一段逻辑：目标题 `revision+1`、内容替换、来源重建、检查记录重写、`review_state` 回到 `draft`；其余题目的 `revision`、`review_state`、`check_state` 一律不动，并有测试断言。