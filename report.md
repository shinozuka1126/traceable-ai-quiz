# 项目报告 · 知序 · 智能组卷

- 项目：知序 · 智能组卷——班级讲义驱动的可溯源组卷与练习系统
- 成员与分工（两人共用同一提交账号，git 作者名不区分个人，分工按改动目录与 reports/ 记录归属）：徐高鹏（后端与规约——改动集中在 `backend/internal/quiz/`、`backend/migrations/`、`openspec/`、`scripts/`、`Makefile`）；徐旎（前端与交互——改动集中在 `frontend/src/features/quiz/`、`frontend/src/features/practice/`、`frontend/src/features/handouts/`、`frontend/src/features/classes/`，浏览器验收与视觉记录在 `docs/verification.md` 与 `reports/`）
- 仓库地址：https://github.com/xugaopeng0/traceable-ai-quiz
- 演示视频下载地址：`（待填：百度网盘分享链接）`
- 使用的 Harness：DeepSeek Harness（dsh），模型 `deepseek-flash`
- 支撑记录目录：`reports/`（评审记录、高风险三查、压测、门禁证据）
- 提交日期：2026-12-06

## 1 一句话介绍（10 分）

知序 · 智能组卷面向本班教师与学生，解决练习前按讲义圈定重点、控制题量并保留原文出处的问题：教师上传讲义、圈定本次重点，系统生成带原文出处的题目，教师审核后发布，学生登录作答、每人一次交卷。

## 2 AI 写了什么（20 分）

AI 生成的产物：本组全部代码、规约与文档均由 AI 生成——这是本课程默认做法，一句带过。代码与规约之外的 AI 产出：

- 规则文件：`AGENTS.md`——内容：SDD 流程、Scenario 四段式（前置条件/操作/可观测结果）、密钥与权限边界、页面四状态、验证要求与不造假约定
- 测试用例：`backend/internal/quiz/focus/focus_test.go`、`backend/internal/quiz/httpapi/practice_test.go`、`backend/internal/quiz/authz/authz_test.go`、`backend/migrations/migrations_test.go`、`scripts/practice-acceptance.mjs` 等——内容：重点归一化与匹配、答案校验边界、鉴权负例、迁移登记、学生做题 19 项与讲义阅读 19+10+13 项端到端
- 评审记录初稿：`reports/review-01.md`～`review-04.md`——内容：AI 自审与脚本发现的问题清单（四条见第 3 节），人工确认后定稿
- 高风险三查记录：`reports/risk-concurrency.md`、`reports/risk-transaction.md`、`reports/risk-authz.md`——内容：用例设计、判据、结果与原始日志
- 压测脚本与报告：`scripts/bench.mjs` 与 `reports/bench.md`——内容：`GET /api/classes/{class_id}/practice/papers`，C=10、N=300，P95 25.3 ms、655.6 req/s
- 验证命令编排：`Makefile` 的 `check`/`check-fast`/`check-security`，`scripts/check.mjs`、`scripts/gate.mjs`、`.github/workflows/gate.yml`——内容：规约、契约、Go、前端、骨架容器的步骤编排与 0/1/2 退出码
- 自动化部署脚本：`scripts/deploy.mjs` 与 `Makefile` 的 `deploy`——内容：预检 `.env`/Docker/Compose → 构建 → `up -d --wait`（含迁移）→ 轮询 `/api/readyz` 与首页 → 失败打印日志并退出 1；实测 21.4 秒，证据 `reports/deploy.md`
- 持续交付：`.github/workflows/release.yml`——内容：合并到 main 或手动触发后，按 api/worker/web 三个 target 自动构建并推送 GHCR（`:sha` 与 `:latest`），镜像参数取自 `.env.example`
- 接口契约：`docs/openapi.json`（OpenAPI 3.1）与 `node scripts/sync-openapi.mjs`——内容：路由、schema、鉴权与错误响应，和嵌入副本双向比对
- 压测与验收脚本：`scripts/practice-acceptance.mjs`、`scripts/risk-concurrency.mjs`、`scripts/risk-transaction.mjs`、`scripts/bench.mjs`——内容：可复跑的判据，不靠人工读代码
- README：仓库根目录 `README.md`——内容：环境准备、Compose 启动与验证命令

使用的 Harness：DeepSeek Harness（dsh），模型 `deepseek-flash`。七类核查清单文件：`reports/checks.md`。

| 类 | 核查问题 | 检查手段 |
| --- | --- | --- |
| 接口入口 | 参数校验、状态码、鉴权是否齐 | 脚本 `go test ./internal/platform/legacyapp/ -run TestOpenAPI` + `scripts/practice-acceptance.mjs`（401/403/404/422） |
| 业务逻辑 | 状态流转与分支是否符合规约场景 | AI 自审对照 `openspec/specs/` 场景 + 脚本 `scripts/practice-acceptance.mjs`、`scripts/risk-transaction.mjs` |
| 数据库 | 迁移、唯一键、事务边界 | 脚本 `go test ./migrations/`、`scripts/risk-concurrency.mjs`、`scripts/risk-transaction.mjs` |
| 公共函数 | 边界值与空值是否处理 | 脚本 `cd backend && go test -cover ./internal/quiz/focus/ ./internal/quiz/httpapi/` |
| 错误处理 | 错误码与降级路径是否完整 | 脚本 `scripts/handout-reader-failure-states.mjs`、`scripts/handout-reader-dependency-failure.mjs` |
| 安全 | 越权、密钥与依赖 | 脚本 `npm run security:go`、`npm run security:test` + 越权反例 |
| 性能 | P95、吞吐是否在阈值内 | 脚本 `scripts/bench.mjs` + 阈值写进 `reports/bench.md` |

## 3 审核记录（25 分）

| # | 用什么手段查 | 查了什么 | 怎么判的 | 结果 |
| --- | --- | --- | --- | --- |
| 1 | AI 自审 + 脚本 `go test ./internal/quiz/authz/` | 标注放宽为成员写时，读权限是否被一并打开 | 学生访问 owner-only 读路由必须 403 | 测试报出学生可读评测结果 → 读保持 owner，仅标注视图用 `levelMemberRead`，负例常驻。记录：`reports/review-01.md` |
| 2 | 脚本 `go test ./internal/platform/legacyapp/ -run TestOpenAPI`、`go test ./migrations/` | 新增 `/practice/` 端点与新迁移是否登记契约与 `verifyKnown` | 契约与路由双向一致、计数匹配；迁移版本可识别 | 红：路由多出、已实现操作数不符 → 补契约并同步嵌入副本（66→69），补迁移 008 分支 → 绿。记录：`reports/review-02.md` |
| 3 | 脚本 换题端到端（经 nginx 同源入口） | 预览是否返回 201 与 `preview_id`；应用是否只改目标题 | 预览 201 且带 id、新题与引用；应用 200 且兄弟题不变 | 红：客户端收到 503 而 API 实为 201（预览 11 秒超过服务端 10 秒写超时）；`preview_id` 为空（结构体按值传递）→ 延长写截止 + 改指针 → 9/9 PASS。记录：`reports/review-04.md` |
| 4 | 人工确认 | PDF 两页的实际翻页与版式；换题「只换一题」的语义 | 真实浏览器可翻到第二页、版式正常；兄弟题修订号不变 | 确认通过；补 `scripts/risk-transaction.mjs` 断言并据此勾选归档任务。记录：`reports/review-03.md` |

四条里三条由 AI 自审与脚本门禁发现，只有第 4 条由人工确认；人工确认后立即补了常驻用例（`scripts/risk-transaction.mjs`），下次不再需要人判断。

## 4 高风险三查（25 分）

**并发（脚本）**：`node scripts/risk-concurrency.mjs` 对同一份已发布试卷并发提交。判据：同内容 10 路并发只允许一次 201、数据库只落一行；不同答案并发只允许一份成功。结果：1×201、9×200、`rows=1`；不同答案 1×201、7×409、`rows=1`。唯一键 `UNIQUE(paper_id, student_id)` 加冲突后比对 `answers_hash` 生效，用例常驻。记录：`reports/risk-concurrency.md`。

**事务（脚本）**：`node scripts/risk-transaction.mjs` 对换题「预览—确认—应用」注入陈旧修订号并重放预览。判据：版本不匹配返回 409 且目标题修订号、兄弟题、试卷版本均不变；正确应用只让目标题修订号 +1；同一预览不可重放。结果：409 后无部分写入，应用后兄弟题不变，重放 409。记录：`reports/risk-transaction.md`。

**权限（脚本）**：`node scripts/practice-acceptance.mjs` 与 `node scripts/handout-reader-edge.mjs` 用他班账号、被移出成员、已删除讲义做反例。判据：他班访问本班做题列表 403、跨班按 ID 取卷 404、学生调教师端点 403、退班后读讲义 403、讲义删除后 404，且拒绝路径不返回内容。结果全部符合。记录：`reports/risk-authz.md`。

三条都靠脚本复跑，人工只在设计判据时出现；判据确认后固化成用例，之后每次提交由门禁自动执行。

## 5 门禁与演示（20 分）

验证命令：`npm run check`（与 `make check` 同一条命令；本机 Windows 未安装 `make`，CI 在 Ubuntu 上跑 `make check`）退出码 0；`npm run security:go` 与 `npm run security:test` 退出码 0、高危 0 条。先红后绿的全程证据在 `reports/gate-red.log`（注入失败用例，`go` 步骤退出码 1，门禁停止）与 `reports/gate-green.log`（移除后完整通过，含隔离容器骨架），说明见 `reports/gate.md`。CI 已生效：GitHub Actions 在 push 与 PR 上共运行 6 次，最近一次 push 到 `main` 的运行 #6（`actions/runs/47654463187`）与 PR #1 的 `pull_request` 运行 #5（`actions/runs/47654439515`）均为 success；`main` 分支保护已开启并实测：2026-12-06 用本地提交直接 push `main` 被拒绝——`remote: Changes must be made through a pull request` / `push declined due to repository rule violations`，所有改动必须经 PR 合入。

演示录屏（时长控制在 3 分钟之内；开头带一段介绍，等待长的环节可以快进）：`（待填：百度网盘分享链接）`。内容为把上面的验证命令依次跑一遍并展示结果（`npm run check` 全绿、`node scripts/practice-acceptance.mjs` 19/19、`node scripts/handout-reader-acceptance.mjs` 19/19），再登录系统走一遍核心功能：上传讲义 → 圈本次重点组卷 → 查看覆盖 → 换题对比确认 → 发布 → 学生作答交卷 → 打开讲义阅读。逐分钟脚本见 `reports/demo-runbook.md`。

## 6 复盘（不计分 · 仍要写）

代价最大的一次返工：**换题从「盲换」返工为「预览—确认—应用」**。最初点「换成某重点」就直接生成并覆盖原题，生成失败或内容不合适时，已审核的题已经被替换、无法挽回；返工后预览先生成候选并落 `007_replacement_previews` 草稿（30 分钟过期），教师并排看新旧题与引用原文，确认后按 `preview_id` 原样应用。代价是重写 `backend/internal/quiz/worker/regenerate.go`、新增一张表与两个端点、契约两处、前端对比弹层，并把 9 项端到端重做一遍。期间还踩到两个只在真实链路暴露的问题：预览要调用模型约 11 秒，超过服务端默认 10 秒写超时，客户端看到的是 nginx 的 503 而 API 实际已返回 201；以及 `insertPreview` 按值接收结构体，生成的 `preview_id` 没有回传，应用永远 422。修复后才从 503/422 变成 201/200（`reports/review-04.md`）。这次返工让「保留已经审好的题」从口号变成 `reports/risk-transaction.md` 里可复跑的断言。
