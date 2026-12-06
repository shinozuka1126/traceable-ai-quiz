# 评测指标口径

本文件说明评测运行会自动算出哪些指标、每个指标的分母是什么、哪些必须靠人工标注。

## 1. 自动指标（不需要人工标注）

运行完成后立即写入 `eval_runs.metrics_json`：

| 指标 | 口径 | 何时为 null |
| --- | --- | --- |
| `delivery_completion` | 已接受题数 / 请求题数（出题用例） | 没有出题用例，或请求题数为 0 |
| `results_succeeded` | 成功结果数 / 全部结果数（含 invalid） | 没有结果 |
| `recall_at_4` | 每条问答用例：`|相关切片 ∩ top4| / |相关切片|`，再对样本取均值 | 没有任何用例声明 `relevant_chunk_ids` |
| `mrr_at_4` | 每条问答用例：首个相关切片排名倒数（未命中为 0），再取均值 | 同上 |
| `refusal_accuracy` | （可答且未拒 + 不可答且拒） / 全部问答样本 | 没有问答用例 |
| `false_refuse_rate` | 可答但被拒 / 全部问答样本 | 同上 |
| `missed_refuse_rate` | 不可答却作答 / 全部问答样本 | 同上 |
| `annotation_sample_size` | 已完成裁定的样本数 | 标注前为 0 |

**空分母一律给 `value: null` 并带 `missing_reason`，不写成 0 或 100%。**

## 2. 问答用例的输入约定

要让检索指标有意义，数据集作者必须填写 ground truth：

```json
{
  "id": "qa-001",
  "task_kind": "qa",
  "input": { "question": "HTTP 默认端口是多少？", "handout_ids": ["<讲义ID>"] },
  "expected": {
    "answerable": true,
    "relevant_chunk_ids": ["<真实切片ID>"]
  }
}
```

`relevant_chunk_ids` 必须是**真实切片 ID**（可从 `POST /classes/{id}/knowledge/search` 的结果里取，人工核对后固化），不能是 `synthetic-xxx` 之类的占位值——否则交集永远为空，召回率为 0。

`answerable=false` 的样本用来算拒答指标：问答返回 `no_matches` 或 `no_ready_documents` 视为「已拒绝」。

## 3. 人工标注指标（已实现）

裁定或一致的标注一旦存在，读取运行详情、报告或冻结基线时都会自动重算下列指标并写回 `metrics_json`：

| 指标 | 口径 |
| --- | --- |
| `answer_accuracy` | 最终标签中 `answer_correct=true` 的比例 |
| `source_accuracy` | `source_correct=true` 的比例 |
| `unambiguous_rate` | `unambiguous=true` 的比例 |
| `difficulty_match_rate` | `difficulty_match=true` 的比例 |
| `labeled_coverage` | 已有最终标签的结果数 / 结果总数 |
| `annotation_sample_size` | 参与计算的结果数 / 结果总数 |

最终标签的取法：**有裁定用裁定标签；两独立标注一致时用其中之一；有分歧且未裁定的不计入分母**（未裁定视为缺失，不按通过处理）。

## 3.1 人工标注指标

`answer_correct` / `source_correct` / `unambiguous` / `difficulty_match` / `duplicate_group` / `topic_labels` 这些字段**必须人工标注并完成裁定**才会进入指标。标注流程见 `docs/annotation-guide.md`。

自动指标不能替代这些判断：系统能算出「检索命中了吗」「该拒答时拒了吗」，但判断不了「这道题本身好不好」。

## 3.2 拒答样本的标签口径

不可答样本（`answerable=false`）被判为正确拒答时：

- `answer_correct=true`（正确行为就是拒答）
- `source_correct=true`（**不适用**：没有引用对象，不按「无引用」惩罚）
- `unambiguous=true`、`difficulty_match=true`

若系统对不可答问题给出了内容，则 `answer_correct=false`、`source_correct=false`。

该口径来自 2026-12-06 holdout 裁定的实际分歧，此前 rubric 未定义。

## 4. 门禁阈值

冻结基线时可对任意指标设阈值：

```json
{
  "thresholds": {
    "delivery_completion": { "value": 0.8 },
    "recall_at_4": { "value": 0.7 },
    "refusal_accuracy": { "value": 0.9 }
  }
}
```

规则：

- 任一指标缺失（`value` 为 null）→ 门禁 `blocked`；
- 任一指标低于阈值 → `failed`；
- 全部达标 → `passed`。

## 5. 已知局限

- 检索指标只衡量 top4 命中，不衡量答案是否正确——答案正确性靠人工标注。
- `repeat_count > 1` 时问答用例只执行一次（当前实现每例一条问答结果），出题用例按重复次数展开。
- 评测问答使用直答场景，结论对应「直答行为」。
