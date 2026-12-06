# 人工标注操作指南

本文件说明本项目的「导入评测集 → 执行评测 → 双人独立标注 → 裁定 → 冻结基线」怎么实际跑起来。

## 1. 前置条件

- Compose 栈已启动（`docker compose --profile platform up -d`），`/api/readyz` 返回 200。
- 课程网关可用（出题评测会真实调用模型）。
- 需要三类身份：
  - **班级教师**（班级所有者）：导入数据集、创建评测运行、裁定、冻结基线；
  - **两名标注者**：注册为学生并用邀请码加入班级，各自独立标注；
  - 说明：裁定人不能是标注者本人，所以标注交给学生、裁定交给教师，正好满足规则。

## 2. 执行评测

### 2.1 准备讲义

评测用例引用的是**真实讲义 ID**。先上传讲义并建好索引（页面上完成，或用知识库接口）。

### 2.2 导入评测集

`POST /api/classes/{class_id}/quiz/eval/datasets`

```json
{
  "dataset_key": "quiz-qa",
  "version": 1,
  "split": "development",
  "rubric_version": "v1",
  "content": "{\"id\":\"gen-001\",\"split\":\"development\",\"task_kind\":\"generation\",\"input\":{...},\"expected\":{...}}\n..."
}
```

要点：

- `content` 是 JSONL 文本，**单批最多 500 行 / 5 MiB**，任一行不合法则整批 0 写入。
- 同一批次重复导入是幂等的（按内容哈希）。
- 一批只能是一种 split：`development` 与 `holdout` 要分两次导入。
- **数据集 ID 是全局唯一的**（`{dataset_key}@v{version}`）。不同班级导入同名同版本会冲突，请给 dataset_key 带上班级或批次标识。

### 2.3 创建评测运行

`POST /api/classes/{class_id}/quiz/eval/runs`

```json
{
  "dataset_id": "quiz-qa@v1",
  "dataset_version": 1,
  "prompt_version": "v2",
  "semantic_check": false,
  "repeat_count": 1
}
```

- 返回 202，后台执行；用 `GET /quiz/eval/runs/{id}` 轮询。
- 状态含义：`running` → `awaiting_annotation`（结果已产出，等待标注）或 `completed`；`failed` 会带原因。
- 生成类用例会真实调用模型并驱动 worker；问答类用例会走知识库检索并以**直答场景**调用模型，结果中带 `answer`、`citations` 与 `chunk_ids`（标注时判断 `answerable` 与相关切片用）。

### 2.4 取结果

`GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/results`

每条结果包含 `id`（标注时的 `result_id`）、`case_id`、`repeat_no`、`status`、`metrics`（含每次尝试的状态与错误码）、`input`、`expected`。

## 3. 标注

### 3.1 分工

- 两名标注者各自用**自己的账号**提交，身份由登录令牌决定，无法冒用。
- 两人独立完成，中途不交流。

### 3.2 判定字段

| 字段 | 判定要点 | 常见错法 |
| --- | --- | --- |
| `answer_correct` | 答案事实正确**且**被引用原文支撑 | 用「常识上对」代替证据 |
| `source_correct` | 引用定位与字符区间确实支撑考查内容 | 引用同段但与本考点无关 |
| `unambiguous` | 题干与选项只有一种合理解读 | 把「难度高」当「有歧义」 |
| `difficulty_match` | 相对该题位要求的难度一致 | 脱离题位单独评价 |
| `duplicate_group` | 语义重复归同一字符串，否则 `null` | 同一切片不同考点判成重复 |
| `topic_labels` | 1–5 个知识点 | 写成整段描述 |

问答样本另需 `answerable` 与 `relevant_chunk_ids`：`answerable=true` 时相关切片不能为空，反之必须为空。

判断题答案为 `false` 时，原文必须**明确否定**该说法；「原文没提到」不能作为依据。

### 3.3 提交

`POST /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/annotations`

```json
{
  "result_id": "…",
  "rubric_version": "v1",
  "labels": {
    "answer_correct": true,
    "source_correct": true,
    "unambiguous": true,
    "difficulty_match": true,
    "duplicate_group": null,
    "topic_labels": ["OSI 分层"]
  },
  "expected_annotation_version": 0
}
```

- 返回体带 `id`（标注 ID），裁定时要引用它。
- `expected_annotation_version` 是乐观锁：首次填 0；冲突时接口报版本错误，重读后重试。

## 4. 裁定

`POST /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/adjudications`

```json
{
  "result_id": "…",
  "annotation_ids": ["标注A的id", "标注B的id"],
  "final_labels": { "…": "…" },
  "reason": "两位在 difficulty_match 上分歧：题位要求 easy，实际偏 medium，按 false 计"
}
```

规则：

- **裁定人不能是独立标注者**，必须由第三人（教师）提交；
- `annotation_ids` 必须是该结果的标注，1–10 个；
- `reason` 必填（1–1000 字）。

## 5. 进度与基线

- 每条结果有 2 条标注且已完成裁定时，运行状态为 `complete`；否则显示 `partial`。
- 冻结基线：`POST /api/classes/{class_id}/quiz/eval/baselines`

```json
{
  "completed_eval_run_id": "…",
  "thresholds": { "delivery_completion": { "value": 0.5 } },
  "reason": "首次真实基线：…"
}
```

门禁判定规则：

- 任一指标缺失（`value` 为 null，例如分母为 0）→ `blocked`；
- 任一指标低于阈值 → `failed`；
- 全部达标 → `passed`。

阈值形状与指标一致（`{"value": 数字}`）。只有 `completed` 状态的运行才能冻结。

## 6. 一键验证

`npm run eval:annotation:e2e` 会在真实栈上跑完整链路：建班 → 两名学生加入 → 导入 → 执行 → 标注 → 裁定 → 冻结基线，输出 17 项断言结果。需要 `ADMIN_USERNAME` / `ADMIN_PASSWORD`。

## 7. 工作量估算

| 环节 | 单条耗时 | 130 条 × 2 人 |
| --- | --- | --- |
| 问答类标注 | 2–3 分钟 | 约 9–13 人时 |
| 出题类标注（6 个字段） | 3–5 分钟 | 约 13–22 人时 |
| 分歧比对与裁定 | 约为标注量 1/4 | 约 6–9 人时 |

合计约 28–44 人时，建议分两个半天完成；中途不要修改 rubric。

## 8. 已知限制

- **问答类用例以直答场景执行**：评测不会套用「解题引导」，因此评测结论对应直答行为；引导场景的表现不在评测范围内。
- **数据集 ID 全局唯一**，多班需要用不同 dataset_key。
- **标注写入要求班级成员**：学生可标注，教师可标注但不能再裁定自己的标注。
- 一致性系数（Kappa）未实现，只能按字段手工算一致率。
