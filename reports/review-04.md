# 评审记录 04：真实链路 E2E 发现的两个缺陷（脚本）

- 手段：脚本（换题端到端：预览 → 确认 → 应用，经 nginx 同源入口）
- 时间：2026-12-06
- 范围：`backend/internal/quiz/httpapi/replacement.go`、`POST .../replacement-previews`、`POST .../replacement`

## 查了什么

1. 预览在真实链路上是否返回 `201`、`preview_id`、新题与引用原文。
2. 用预览返回的 `preview_id` 应用后，是否只改目标题。

## 发现的问题

| # | 现象 | 根因 | 判据 |
| --- | --- | --- | --- |
| 1 | 客户端收到 nginx 的 `503 DEPENDENCY_UNAVAILABLE「API 暂时不可达」`，但 API 日志里该请求实际已返回 201 | 服务端默认写超时 10 秒；预览要调用模型约 11 秒，响应在写完前连接被断开，nginx 把上游失败转成 503 | 同一请求 API 记 201、客户端记 503；改为对预览响应单独延长写截止时间（`http.NewResponseController(w).SetWriteDeadline`，120 秒）后客户端得到 201 |
| 2 | 应用请求返回 `422 preview_id 必填` | `insertPreview` 按值接收结构体，生成的 ID 写在副本上，调用方拿到的 `preview.ID` 仍为空 | 预览响应里 `preview_id` 为空；改为指针接收后响应带上 ID，应用返回 200 |

## 处理与验证

- 修复：写截止时间只对预览响应延长（不影响其它接口的 10 秒默认）；`insertPreview` 改为 `*replacementPreview`。
- 修复后同一端到端脚本 9 项全 PASS：预览 201（含 new/sources）、应用 200、其余题修订号不变、覆盖矩阵随换题翻转、草稿用后失效 409。
- 常驻回归：`node scripts/risk-transaction.mjs`（9/9），日志 `reports/risk-transaction.log`。

## 结论

这两个问题只在真实链路暴露：单元测试不经过 nginx 与服务端写超时，也不检查 ID 是否回传。教训是「预览类接口必须做端到端」，已写进本轮评审记录，并在 `reports/checks.md` 的「错误处理」类下补了超时与重试检查。
