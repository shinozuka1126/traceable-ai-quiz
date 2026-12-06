# 评审记录 02：契约与迁移一致性（脚本门禁发现）

- 手段：脚本（门禁步骤 `contract`、`go`、`migrations`）
- 时间：2026-12-06
- 范围：`docs/openapi.json`、`backend/internal/quiz/httpapi/handler.go`、`backend/migrations/008_practice_submissions.sql`、`backend/migrations/embed.go`

## 查了什么

1. 新增学生做题三个端点后，契约是否同步、路由与契约是否双向一致。
2. 新迁移是否登记到 `verifyKnown`，能否重复执行。

## 发现的问题

| # | 问题 | 依据 | 处理 |
| --- | --- | --- | --- |
| 1 | 新端点未登记契约时 `TestOpenAPI` 失败：路由多出、已实现操作数不符 | `go test ./internal/platform/legacyapp/ -run TestOpenAPI` | 在 `docs/openapi.json` 补 3 个路径与 schema，`node scripts/sync-openapi.mjs` 同步嵌入副本，计数 66→69，quiz 24/28 |
| 2 | 迁移 008 未登记 `verifyKnown` 时，迁移测试拒绝未知版本 | `go test ./migrations/` | 在 `embed.go` 增加 008 分支，校验 `practice_submissions` 表 |

## 判据与结果

```powershell
cd backend
go test ./internal/platform/legacyapp/ -run TestOpenAPI
go test ./migrations/
```

- 判据：契约与路由双向一致、计数匹配；迁移版本登记完整、可重复执行。
- 结果：通过。完整门禁 `npm run check` 退出码 0，日志 `reports/gate-green.log`。
- 关联提交：`c3033fb`（实现）、`ec7a862`（门禁与脚本）、`5655b7b`（归档同步）。

## 说明

这两类问题都是「脚本先红、改完再绿」的真实拦截点，不是事后补的说明。门禁演练的red/green日志另外保存在 `reports/gate-red.log`、`reports/gate-green.log`。
