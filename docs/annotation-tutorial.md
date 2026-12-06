# 人工标注教程（详细版）

本教程从零开始，把「两个人独立标注 → 裁定 → 冻结基线」走完。全程用一条命令做一件事，不需要手写 HTTP 请求。

---

## 0. 先搞清楚在做什么

评测运行已经产出了待标样本（问答的回答、出题的题目）。标注就是让两个人各自判断这些样本好不好，再用裁定解决分歧，最后把结果固定成基线，门禁才有意义。

**三条硬规则**：

1. **两人独立**：甲、乙各自判断，标注期间不要商量、不要看对方结果。
2. **裁定人不是标注者**：分歧由教师裁定；两人一致时**不需要**裁定。
3. **holdout 只用于最终评估**：标注 holdout 时绝对不能拿它调提示词。

---

## 1. 检查环境

在项目根目录执行：

```powershell
Invoke-WebRequest -Uri http://127.0.0.1:18080/api/readyz -UseBasicParsing | Select-Object StatusCode
```

返回 `200` 才能继续。如果报连接失败，先启动栈：

```powershell
docker compose --profile platform up -d
```

---

## 2. 拿到本次标注的三个参数

需要：班级 ID、运行 ID、邀请码。**上一次评测跑完时已经生成好了**：

| 参数 | 值 |
| --- | --- |
| 班级 ID | `b67d096f533b8e5de7054faa6ba45ee8` |
| 班级教师 | `dsmxap4rs5` / `verify-teacher-pass` |
| 邀请码 | `793762C4B7` |
| development 运行 | `63d3d2da6ac4f9dfedb662c03042849f` |
| holdout 运行 | `f7bdc82180b91a74332390e845442d88` |

> 如果这些 ID 失效（比如重建了数据库），运行 `npm run eval:prepare:real` 会重新生成班级与两次运行，然后把新的 ID 记下来。

---

## 3. 建两个标注者账号（只做一次）

```powershell
node scripts/annotation-console.mjs setup `
  --class b67d096f533b8e5de7054faa6ba45ee8 `
  --invite 793762C4B7 `
  --teacher dsmxap4rs5 `
  --teacher-pass verify-teacher-pass
```

输出：

```
PASS 标注者 a：ann_a_b67d09（标注者甲）已入班
PASS 标注者 b：ann_b_b67d09（标注者乙）已入班
PASS 教师：dsmxap4rs5
```

脚本会注册两个学生账号、用邀请码入班，并把账号记在 `tmp/annotate/state.json`（本地文件，不提交）。

**分工**：甲运行所有命令时加 `--as a`，乙加 `--as b`。两个人分别在**不同机器/不同终端**上跑，或者同一个人按顺序扮演，但要保证不自相矛盾。

---

## 4. 看题（每次看 5 条）

甲执行：

```powershell
node scripts/annotation-console.mjs pending `
  --class b67d096f533b8e5de7054faa6ba45ee8 `
  --run 63d3d2da6ac4f9dfedb662c03042849f `
  --as a --limit 5
```

输出示例（问答类）：

```
—— 结果 5fa5d079…（qa，第 1 次）——
  问题：OSI 参考模型共有几层？
  期望：可回答=true；参考答案=七层
  期望要点：七层
  系统作答：结论：OSI 参考模型共有 **七层**。依据：材料[1]指出……
  引用切片：f5b3d561…, 15394ba1…
  期望相关切片：f5b3d561…
  待填标签模板：tmp/annotate/63d3…-5fa5…-a.json
  提交命令：node scripts/annotation-console.mjs submit … --result 5fa5…
```

出题类会直接打印题目、选项、答案、解析，不需要再去别处找。

**看什么**：

- 问答类：系统答的内容是否被引用材料支持？问题本身是否可答（讲义里到底有没有）？
- 出题类：题干和选项是否讲得通？标准答案对不对？引用的原文是不是真的支持这道题？

---

## 5. 填标签（六个字段）

每条结果都会生成一个模板文件 `tmp/annotate/<运行>-<结果>-<甲/乙>.json`，内容：

```json
{
  "answer_correct": null,
  "source_correct": null,
  "unambiguous": null,
  "difficulty_match": null,
  "duplicate_group": null,
  "topic_labels": []
}
```

把它改成 `true` / `false`：

| 字段 | 怎么判断 | 例子 |
| --- | --- | --- |
| `answer_correct` | 答案**事实上正确**，且能被引用的原文支持 | 问「OSI 几层」，答「七层」→ `true`；答「五层」→ `false` |
| `source_correct` | 引用的切片确实能支撑这道题 | 引用的是同一份讲义但讲的是别的话题 → `false` |
| `unambiguous` | 题干和选项只有一种合理解读 | 选择题两个选项都说得通 → `false` |
| `difficulty_match` | 标注难度与题位要求一致 | 要求 easy 但实际要推理 → `false` |
| `duplicate_group` | 语义重复的题写同一个字符串，否则 `null` | 两道题都问「默认端口」→ 都写 `"port"` |
| `topic_labels` | 1–5 个知识点 | `["OSI 分层"]` |

**判断题额外注意**：答案是 `false` 时，原文必须**明确否定**这个说法；「原文没提」不能作为正确答案的依据。

**问答类还要看**：`期望相关切片` 与系统实际引用的切片是否对得上；期望是空数组的样本属于「应该拒答」的样本，系统如果答了内容就该判 `answer_correct=false`。

填好保存，例如：

```json
{
  "answer_correct": true,
  "source_correct": true,
  "unambiguous": true,
  "difficulty_match": true,
  "duplicate_group": null,
  "topic_labels": ["OSI 分层"]
}
```

---

## 6. 提交

```powershell
node scripts/annotation-console.mjs submit `
  --class b67d096f533b8e5de7054faa6ba45ee8 `
  --run 63d3d2da6ac4f9dfedb662c03042849f `
  --as a --result 5fa5d079538edacab3cf1d5dab556059
```

成功会打印 `PASS 标注者 a 已提交 …`，并自动显示当前进度。

乙对**同一条结果**也要做一遍（换 `--as b`，用乙的模板文件）。

> 提交时脚本会检查四个布尔字段是否都已填；还是 `null` 会直接报错，不会提交半成品。

---

## 7. 裁定（只有分歧才需要）

两人都标完后：

```powershell
node scripts/annotation-console.mjs adjudicate `
  --class b67d096f533b8e5de7054faa6ba45ee8 `
  --run 63d3d2da6ac4f9dfedb662c03042849f `
  --result 5fa5d079538edacab3cf1d5dab556059 `
  --reason "两位在 difficulty_match 上分歧：题位要求 easy，实际偏 medium，按 false 计"
```

- 如果两人一致，会提示 **「两位标注一致，无需裁定」**（服务端返回 409 `NO_DIVERGENCE`），直接跳过即可。
- 有分歧时，先把最终标签写到 `tmp/annotate/final-<运行>-<结果>.json`，再执行上面命令（可用 `--labels` 指定路径）。
- `--reason` 必填，写清楚为什么这样判。

---

## 8. 看进度

```powershell
node scripts/annotation-console.mjs status `
  --class b67d096f533b8e5de7054faa6ba45ee8 `
  --run 63d3d2da6ac4f9dfedb662c03042849f
```

输出：

```
运行 63d3d2da…
  状态：awaiting_annotation；标注进度（服务端）：partial
  结果 39 条；甲已标 1，乙已标 1，两人都标 1
```

当所有结果都有两人标注（分歧的已裁定）时，服务端进度变成 `complete`。

---

## 9. 冻结基线

先准备阈值文件 `tmp/annotate/thresholds.json`：

```json
{
  "recall_at_4": { "value": 0.8 },
  "refusal_accuracy": { "value": 0.8 },
  "delivery_completion": { "value": 0.9 }
}
```

然后：

```powershell
node scripts/annotation-console.mjs baseline `
  --class b67d096f533b8e5de7054faa6ba45ee8 `
  --run 63d3d2da6ac4f9dfedb662c03042849f `
  --reason "首次人工基线：39 条 development 样本，双人标注并裁定"
```

输出 `PASS 基线已冻结：版本 1，门禁 passed`（或 `failed` / `blocked`）。

**门禁规则**：指标缺失（`value` 为 null）→ `blocked`；任一指标低于阈值 → `failed`；全部达标 → `passed`。

---

## 10. 常见问题

| 现象 | 原因与处理 |
| --- | --- |
| `401 请先登录` | 账号密码不对；删掉 `tmp/annotate/state.json` 重新 `setup` |
| `403 需要班级教师权限` | 用了学生账号做教师操作（裁定/冻结）；裁定必须用教师账号 |
| `422 expected_annotation_version` 冲突 | 同一人重复标同一条；改用 `submit` 重试（脚本会自动用版本 1） |
| `409 NO_DIVERGENCE` | 两人一致，正常现象，不用裁定 |
| 读标签文件报 `Unexpected token '﻿'` | 文件带 BOM；用编辑器另存为「UTF-8 无 BOM」，脚本已兼容但仍建议 |
| 中文乱码 | PowerShell 写文件请用 `Set-Content -Encoding utf8`，或直接用编辑器保存 |

---

## 11. 纪律与工作量

- **标注期间不要改 rubric**（`eval/spec/annotation.md`）：改了前半批就作废。
- **holdout 只标不调**：不能拿 holdout 的结果去改提示词。
- 工作量参考：一条问答 2–3 分钟，一条出题 3–5 分钟；development 39 条 × 2 人约 4–6 人时，holdout 15 条 × 2 人约 2 人时。

---

## 12. 一句话流程

```
setup → 甲 pending/submit → 乙 pending/submit → 分歧就 adjudicate → status 看进度 → baseline 冻结
```
