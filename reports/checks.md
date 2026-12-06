# 七类核查清单（AI 自审 + 脚本 + 人工确认）

每类写清：手段、查了什么、判据、结果、可复跑命令。命令均在仓库根目录执行。

| # | 核查类 | 手段 | 判据 | 结果 |
| --- | --- | --- | --- | --- |
| 1 | 接口入口 | 脚本：OpenAPI 路由比对 + 接口用例 + 鉴权反例 | 契约与路由双向一致；未登录 401、非成员 403、跨班 404、非法参数 422 | 通过（见 §1） |
| 2 | 业务逻辑 | AI 自审对照 OpenSpec 场景 + 脚本场景用例 | 每条场景有对应用例且为绿 | 通过（见 §2） |
| 3 | 数据库 | 脚本：迁移校验、唯一键并发、事务回滚 | 迁移可重复执行；并发只落一行；失败无部分写入 | 通过（见 §3） |
| 4 | 公共函数 | 脚本：Go 单元测试 + 覆盖率 | 关键纯函数有边界用例；覆盖率达阈值 | 通过（见 §4，httpapi 覆盖率偏低已注明） |
| 5 | 错误处理 | 脚本：故障注入（停库、断网、503、预览过期） | 错误码与降级路径有断言，失败可重试或明确拒绝 | 通过（见 §5） |
| 6 | 安全 | 脚本：govulncheck、密钥与依赖扫描、越权反例 | 可达漏洞 0；仓库无密钥；越权反例为绿 | 通过（见 §6） |
| 7 | 性能 | 脚本：压测 + 阈值 | P95 与吞吐在阈值内，报告进 `reports/bench.md` | 通过（见 §7） |

## 1. 接口入口

- 手段：脚本 `go test ./internal/platform/legacyapp/ -run TestOpenAPI`（契约与路由双向比对）、`node scripts/practice-acceptance.mjs`（鉴权与状态码）。
- 查了什么：新增的 `/practice/` 三个端点是否都登记在 `docs/openapi.json`；未登录、非成员、跨班、非法参数的状态码。
- 判据：契约与路由数量一致（已实现 69、计划 4；quiz 24 路径/28 操作）；401/403/404/422 与契约一致。
- 结果：通过。`practice-acceptance` 19/19，含「他班学生 403」「他班按 ID 取卷 404」「教师端点拒绝学生 403」。

## 2. 业务逻辑

- 手段：AI 自审（对照 `openspec/specs/` 场景）+ 脚本 `node scripts/practice-acceptance.mjs`、`node scripts/handout-reader-acceptance.mjs`、`node scripts/risk-transaction.mjs`。
- 查了什么：发布→学生看到题卷→交卷→回执→改答拒绝；讲义阅读三种格式与返回恢复；换题只换目标题。
- 判据：每条规约场景能找到对应用例，且用例为绿。
- 结果：通过。覆盖场景见 `openspec/specs/class-student-practice/spec.md`、`handout-reading/spec.md`、`teacher-workbench/spec.md`。

## 3. 数据库

- 手段：脚本 `go test ./migrations/`、`node scripts/risk-concurrency.mjs`、`node scripts/risk-transaction.mjs`。
- 查了什么：迁移登记与可重复执行；`practice_submissions` 唯一键在并发下是否只落一行；换题事务失败是否整体回滚。
- 判据：迁移测试通过；并发 10 路只有 1 行；版本不匹配 409 且题修订号与试卷版本不变。
- 结果：通过。并发 10 路同内容 → 1×201、9×200、1 行；不同答案 → 1×201、7×409、1 行；换题 409 后目标题修订号不变。

## 4. 公共函数

- 手段：脚本 `cd backend && go test -cover ./internal/quiz/focus/ ./internal/quiz/httpapi/`。
- 查了什么：重点归一化/匹配、答案校验（漏题、重复题位、越界选项、判断类型、空填空）、答案哈希稳定性。
- 判据：关键分支有边界用例；覆盖率达标。
- 结果：通过但如实记录差异——`focus` 覆盖 82.5%；`httpapi` 覆盖 3.2%，因为多数行为依赖真实数据库与浏览器，由 E2E 覆盖而非单测。该差异已写入报告第 2 节与本节，不作为「已达标」隐瞒。

## 5. 错误处理

- 手段：脚本 `node scripts/handout-reader-dependency-failure.mjs`（真实停 MySQL）、`node scripts/handout-reader-failure-states.mjs`（503/403/404/断网）、`node scripts/handout-reader-edge.mjs`（删除后 404、退班后 403）。
- 查了什么：依赖不可达、权限丢失、资源删除、预览过期与重复应用。
- 判据：503 带 `request_id` 且恢复后可重试；403/404 不渲染正文；过期预览 409 且不写入。
- 结果：通过。停库返回 503、恢复后 200；PDF 503 显示错误与重试、不渲染空框；TXT 断网可重试。

## 6. 安全

- 手段：脚本 `npm run security:go`（镜像内 govulncheck）、`npm run security:test`、`git ls-files` 密钥核对、越权反例。
- 查了什么：可达漏洞、密钥入库、跨班与退班访问、学生调用教师端点。
- 判据：`govulncheck` 无可达漏洞；仓库只有 `.env.example` 没有 `.env`；越权返回 403/404。
- 结果：通过。`security:go` 与 `security:test` 退出码 0；`git ls-files` 仅 `.env.example`。

## 7. 性能

- 手段：脚本 `node scripts/bench.mjs`（C=10、N=300）。
- 查了什么：学生做题列表 `GET /api/classes/{class_id}/practice/papers` 的延迟与吞吐。
- 判据：P95 < 100 ms、失败率 0。
- 结果：通过。P50 13.7 ms、P95 25.3 ms、655.6 rps、0 失败；明细 `reports/bench.md` 与 `reports/bench.log`。

门槛说明：以上第 1、3、4、6、7 类由脚本判据；第 2 类以规约场景对照为主；第 5 类同时有真实故障注入。人工确认只用于语义问题，见 `reports/review-03.md`。
