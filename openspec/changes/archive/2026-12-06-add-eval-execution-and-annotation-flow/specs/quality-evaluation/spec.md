# Spec Delta

## Purpose

规定评测执行、结果读取、标注与基线冻结的可执行链路，确保「双人独立标注」在系统中真实可跑。

## ADDED Requirements

### Requirement: 评测集整批导入

系统 SHALL 提供 `POST /quiz/eval/datasets` 整批导入 JSONL 评测集；单批最多 500 行与 5 MiB，任一行不合法则整批不写入，同内容重复导入幂等。

#### Scenario: 合法批次

**前置条件**：JSONL 每行含 `id`、`split`、`task_kind`、`input`、`expected`，且 split 与请求一致
**操作**：提交导入
**可观测结果**：返回 201 与 `dataset_id`、`cases`、`hash`；数据集与用例可被运行引用

#### Scenario: 行级错误

**前置条件**：批次中有一行缺少 `task_kind`
**操作**：提交导入
**可观测结果**：返回 422 与行级错误列表（最多 100 条），**一条用例也不写入**

#### Scenario: 超大批次

**前置条件**：批次超过 5 MiB
**操作**：提交导入
**可观测结果**：返回 413 `PAYLOAD_TOO_LARGE`

### Requirement: 评测运行执行

系统 SHALL 提供 `POST /quiz/eval/runs` 创建并异步执行评测：逐例驱动生成、落 `eval_results`、汇总指标，最终状态为 `completed`（或 `failed` 并带原因）。

#### Scenario: 正常执行

**前置条件**：数据集已导入，提示词版本存在，网关可用
**操作**：提交运行并轮询
**可观测结果**：202 返回运行 ID；运行进入 `awaiting_annotation`（已完成、待标注）；每条生成用例有一条 `succeeded` 结果

#### Scenario: 执行失败可见

**前置条件**：执行过程中出现基建错误（如外键约束）
**操作**：轮询运行
**可观测结果**：状态变为 `failed`，`report` 中带错误原因；不停留在 `running`

#### Scenario: 问答用例不执行

**前置条件**：数据集中含 `task_kind=qa` 的用例
**操作**：执行运行
**可观测结果**：该用例结果为 `invalid`，`metrics.reason` 为 `qa_execution_not_implemented`，不计入指标分母

### Requirement: 评测结果读取

系统 SHALL 提供 `GET /quiz/eval/runs/{eval_run_id}/results`，返回每条结果的 `id`、`case_id`、`repeat_no`、`status`、`metrics`、`input`、`expected`。

#### Scenario: 标注者可取结果

**前置条件**：运行已有结果
**操作**：请求结果列表
**可观测结果**：200 且每条结果包含足以判定的题目输入与期望

### Requirement: 双人独立标注

系统 SHALL 允许班级成员（教师或学生）提交标注，标注者身份取自会话，不接受客户端指定；同一标注者重复标注同一结果时按版本号乐观锁处理。

#### Scenario: 两名成员标注

**前置条件**：两名学生已通过邀请码加入班级
**操作**：两人分别提交同一结果的标注
**可观测结果**：两条标注均 201/200，运行标注进度为 `partial`

#### Scenario: 非成员标注

**前置条件**：用户不属于该班级
**操作**：提交标注
**可观测结果**：404（不泄露班级是否存在）

### Requirement: 裁定与完成

系统 SHALL 支持第三人裁定：裁定人不能是独立标注者；每条结果有两条标注且完成裁定后，运行标注进度为 `complete`。

#### Scenario: 分歧裁定

**前置条件**：同一结果有两名标注者的标注
**操作**：教师提交 `annotation_ids` 与 `final_labels`
**可观测结果**：200；该结果完成裁定；全部结果完成后运行显示 `complete`

#### Scenario: 标注者自裁

**前置条件**：裁定人是该结果的标注者之一
**操作**：提交裁定
**可观测结果**：403 `FORBIDDEN`，提示裁定人不能是独立标注者

### Requirement: 基线冻结

系统 SHALL 只允许已完成的运行冻结基线，按阈值比较指标得出 `passed` / `failed` / `blocked`，写入基线版本并回填运行的 `baseline_id` 与 `gate_status`。

#### Scenario: 指标达标

**前置条件**：运行 `completed`，阈值低于实际指标
**操作**：提交基线
**可观测结果**：201，`gate_status=passed`，运行带上 `baseline_id`

#### Scenario: 指标缺失

**前置条件**：阈值包含一个分母为 0、`value=null` 的指标
**操作**：提交基线
**可观测结果**：`gate_status=blocked`，不得记为通过

#### Scenario: 运行未完成

**前置条件**：运行仍在 `running`
**操作**：提交基线
**可观测结果**：409 `CONFLICT`

### Requirement: 自动检索指标

系统 SHALL 在评测运行收尾时按问答用例计算 `recall_at_4`、`mrr_at_4` 与拒答指标，空分母返回 `value: null` 并带 `missing_reason`，不得写成 0 或 100%。

#### Scenario: 有 ground truth

**前置条件**：问答用例的 `expected.relevant_chunk_ids` 为真实切片 ID，检索命中
**操作**：执行评测并读取运行指标
**可观测结果**：`recall_at_4` 与 `mrr_at_4` 有数值，`sample_count` 等于参与计算的样本数

#### Scenario: 没有 ground truth

**前置条件**：问答用例未填写 `relevant_chunk_ids`
**操作**：执行评测并读取运行指标
**可观测结果**：`recall_at_4` 的 `value` 为 null 且带 `missing_reason`；门禁引用该指标时为 `blocked`

#### Scenario: 拒答统计

**前置条件**：数据集中既有 `answerable=true` 也有 `false` 的问答用例
**操作**：执行评测
**可观测结果**：`refusal_accuracy`、`false_refuse_rate`、`missed_refuse_rate` 三项均有数值，分母为问答样本数
### Requirement: 标注可见性

系统 SHALL 让班级成员读取评测结果列表，并在出题类结果中携带生成的题目内容（题干、选项、答案、解析），使标注者无需额外权限即可完成判定。

#### Scenario: 学生标注者取结果

**前置条件**：学生已通过邀请码加入班级
**操作**：请求评测结果列表
**可观测结果**：200；出题类结果含 `items`（题干/选项/答案），问答类结果含 `answer` 与 `chunk_ids`

#### Scenario: 非成员取结果

**前置条件**：用户不属于该班级
**操作**：请求评测结果列表
**可观测结果**：404，不泄露班级是否存在

#### Scenario: 其余读操作仍限所有者

**前置条件**：学生尝试读取评测运行详情或题目
**操作**：调用对应接口
**可观测结果**：403 `需要班级教师权限`
### Requirement: 人工标签聚合

系统 SHALL 把最终标签（裁定优先，其次两份一致标注）聚合为 `answer_accuracy`、`source_accuracy`、`unambiguous_rate`、`difficulty_match_rate`、`labeled_coverage` 与 `annotation_sample_size`，并在读取运行、下载报告或冻结基线前刷新；有分歧且未裁定的结果不计入分母。

#### Scenario: 裁定后刷新

**前置条件**：某结果存在两份分歧标注且已完成裁定
**操作**：读取运行详情
**可观测结果**：`metrics_json` 出现 `answer_accuracy` 等指标，`annotation_sample_size` 的分母为结果总数

#### Scenario: 一致标注

**前置条件**：两份标注四个判定字段一致，未做裁定
**操作**：读取运行详情
**可观测结果**：该结果计入分母，使用一致标签

#### Scenario: 未裁定分歧

**前置条件**：两份标注存在分歧且尚未裁定
**操作**：读取运行详情
**可观测结果**：该结果不计入分母，`labeled_coverage` 相应下降