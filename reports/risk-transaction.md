# 高风险二：事务（定向换题的原子应用）

- 手段：脚本
- 命令：`node scripts/risk-transaction.mjs`
- 证据：`reports/risk-transaction.log`

## 查了什么

「预览—确认—应用」链路在并发与陈旧数据下的行为：

1. 预览已生成后，用**错误修订号**应用（模拟别处已改过该题）。
2. 用正确版本应用，检查只有目标题变化。
3. 同一预览再次应用（模拟重复点击/重放）。

## 判据

- 版本/修订不匹配：409，目标题修订号、试卷版本、兄弟题均不变（无部分写入）。
- 正确应用：目标题修订号 +1，兄弟题不变；草稿内应用不改变发布版本（版本只在发布时递增）。
- 重放：409，不重复写入。

## 结果

```text
PASS 生成换题预览 | status=201
PASS 版本不匹配返回 409 | status=409
PASS 失败后目标题未改 | revision=4
PASS 失败后试卷版本未改 | version=1
PASS 正确应用返回 200 | status=200
PASS 目标题修订号 +1 | revision=5
PASS 其余题修订号不变 | revision=1
PASS 草稿内应用不改试卷发布版本 | version=1
PASS 同一预览不可重放 | status=409
```

## 结论

应用在单个事务内完成：写题内容与来源、插入新的自检记录、把审核状态置回 `draft`、同步 `question_paper_items` 的修订号；任一前置校验失败即整体拒绝。失败路径与成功路径都由同一脚本复跑，不依赖人工观察。

实现位置：`backend/internal/quiz/worker/regenerate.go`（`PreviewReplacement`/`ApplyReplacement`）、`backend/internal/quiz/httpapi/replacement.go`、迁移 `backend/migrations/007_replacement_previews.sql`。
