# 评审记录 01：权限边界复核（AI 自审 + 脚本）

- 手段：AI 自审（Harness 按 `AGENTS.md` 与 `openspec/specs/` 执行）+ 脚本 `go test ./internal/quiz/authz/`
- 时间：2026-12-06
- 范围：`backend/internal/quiz/authz/authz.go`、`backend/internal/quiz/authz/http.go`、评测标注相关路由

## 查了什么

1. 标注提交最初要求班级 `owner` 写权限，学生无法标注——是否应放宽为成员写。
2. 放宽后，评测结果、标注视图的读权限是否被一并放开。
3. 每个路由实际挂载的 level 是否与「谁该看到什么」一致。

## 发现的问题

| # | 问题 | 依据 | 处理 |
| --- | --- | --- | --- |
| 1 | 标注提交只允许 owner，学生实际无法参与标注 | 标注接口返回 403，与「两名学生交叉标注」的评测方案冲突 | 新增 `levelMemberWrite`，标注提交改用成员写 |
| 2 | 放宽写权限时，读权限一度也被打开到成员，学生可读评测结果 | `authz_test.go` 的负例（学生访问 owner-only 读路由）失败 | 读权限保持 owner；仅标注视图与裁定路径使用 `levelMemberRead` |
| 3 | 类注释与 level 常量容易混用 | 自审发现 `levelMemberRead` 与 `levelMemberWrite` 注释未写清适用面 | 补注释与测试用例，明确「读=owner，标注读=member」 |

## 判据与结果

- 判据：`go test ./internal/quiz/authz/` 全绿；越权反例返回 403；正常教师/学生路径不受影响。
- 结果：通过。同一结论在端到端里复验：`node scripts/practice-acceptance.mjs` 的「教师端点仍拒绝学生」为 PASS。
- 关联提交：`c3033fb`（feat(backend)），复核记录随 `ec7a862` 入仓。

## 结论

权限不是靠隐藏按钮，而是每个路由的服务端 level 决定；读与写在标注场景必须分开授权。该结论已固化到 `backend/internal/quiz/authz/authz_test.go` 的负例中。
