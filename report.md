# 项目报告：知序 · 智能组卷

- 仓库：https://github.com/xugaopeng0/traceable-ai-quiz
- 演示录屏：`（待填：百度网盘分享链接）`
- 分工：徐高鹏——Go 服务端、OpenSpec 规约、门禁与验收脚本、Compose 部署；徐旎——React 界面与交互（组卷工作台、考点覆盖与换题对比、学生做题、讲义阅读、班级首页）、浏览器验收与视觉。依据：`backend/` 与 `frontend/` 的目录归属、`openspec/changes/archive/` 的变更归档、`reports/` 记录。

## 1. 一句话介绍

给中小学教师在课堂练习前用：教师上传本班讲义并圈定本次重点，系统生成带原文出处的题目，教师审核后发布，本班学生登录作答并交卷。

## 2. AI 写了什么

代码与规约全部由 AI 生成（本课程默认前提）。除此之外的产出：

| 产出 | 内容 | 位置 |
| --- | --- | --- |
| 规则文件 | 技术栈、密钥不入库、失败必须可复核等约定 | `AGENTS.md` |
| 测试用例 | 重点归一化/匹配、答案校验、并发、契约比对、迁移校验 | `backend/internal/quiz/focus/focus_test.go`、`backend/internal/quiz/httpapi/practice_test.go`、`backend/internal/quiz/authz/authz_test.go`、`backend/internal/platform/legacyapp/openapi_test.go`、`backend/migrations/migrations_test.go` |
| 验收编排脚本 | 学生做题 19 项、讲义阅读 19+10+13 项、真实停库 6 项 | `scripts/practice-acceptance.mjs`、`scripts/handout-reader-acceptance.mjs`、`scripts/handout-reader-edge.mjs`、`scripts/handout-reader-failure-states.mjs`、`scripts/handout-reader-dependency-failure.mjs` |
| 压测脚本 | C=10、N=300 的 P50/P95/吞吐 | `scripts/bench.mjs` → `reports/bench.md` |
| 门禁编排 | 执行器（0/1/2 退出码）、步骤表、Makefile 与 CI | `scripts/gate.mjs`、`scripts/check.mjs`、`Makefile`、`.github/workflows/gate.yml` |
| 评审记录 | 3 份（AI 自审、脚本发现、人工确认） | `reports/review-01.md`、`reports/review-02.md`、`reports/review-03.md` |

- Harness：DeepSeek Harness（会话内驱动，模型 `deepseek-flash`），规则来自 `AGENTS.md` 与 `openspec/`。
- 七类核查清单（每类的手段/判据/结果）：`reports/checks.md`。

## 3. 审核记录

| 记录 | 手段 | 发现 | 结果 |
| --- | --- | --- | --- |
| `reports/review-01.md` | AI 自审 + `go test ./internal/quiz/authz/` | 标注放宽写权限时读权限被一并打开，学生可读评测结果 | 改为读=owner、标注提交=成员写，负例入测试 |
| `reports/review-02.md` | 脚本（`TestOpenAPI`、`go test ./migrations/`） | 新端点未登记契约、迁移未登记 `verifyKnown` | 补契约与嵌入副本（已实现 66→69），补迁移分支，门禁转绿 |
| `reports/review-03.md` | 人工确认（浏览器翻页、语义）+ 新脚本 | PDF 第二页与版式、换题只换目标题 | 补 `scripts/risk-transaction.mjs` 断言，任务 2.2 据此勾选归档 |

三份记录都写了手段、判据与结果；其中两份由 AI 自审或脚本发现。

## 4. 高风险三查

| 风险 | 命令 | 结果 |
| --- | --- | --- |
| 并发（交卷唯一性） | `node scripts/risk-concurrency.mjs` | 10 路并发 → 1×201、9×200、数据库 1 行；不同答案 → 1×201、7×409、1 行 |
| 事务（换题原子应用） | `node scripts/risk-transaction.mjs` | 版本不匹配 409 且无部分写入；正确应用只改目标题；预览重放 409 |
| 权限（班级逐资源） | `node scripts/practice-acceptance.mjs` | 他班 403、跨班 404、学生调教师端点 403、退班 403、删除 404 |

记录与日志：`reports/risk-concurrency.md`、`reports/risk-transaction.md`、`reports/risk-authz.md`，原始输出同目录 `*.log`。

## 5. 门禁与演示

- 门禁执行器与步骤：`scripts/gate.mjs`、`scripts/check.mjs`；一键命令 `npm run check`（等价 `make check`，见 `Makefile`）。
- 先红：注入失败用例后 `npm run check -- --unit-only` 退出码 1，在 `go` 步骤停止（`reports/gate-red.log`）。
- 后绿：移除用例后 `npm run check` 退出码 0，含隔离容器骨架（`reports/gate-green.log`）。
- CI：`.github/workflows/gate.yml`，push/PR 跑 `make check` 与 `make check-security`。**未验证**：CI 首次运行结果以 GitHub Actions 页面为准（本机不冒充已通过）；`main` 分支保护需在仓库设置中开启，本机无管理员令牌，未宣称已生效。
- 本机 Windows 没有 `make`，实际跑的是同一条 `npm run check`；CI 在 Ubuntu 上跑 `make check`。
- 演示录屏（≤3 分钟）：按 `reports/demo-runbook.md` 依次跑 `npm run check`、`node scripts/practice-acceptance.mjs`、`node scripts/handout-reader-acceptance.mjs`，再登录系统走「上传讲义 → 圈重点组卷 → 审核发布 → 学生作答交卷 → 打开阅读讲义」。地址：`（待填）`。

## 6. 复盘：代价最大的一次返工

**换题从「盲换」返工为「预览—确认—应用」**。最初实现是学生/教师点「换成某重点」后直接生成并覆盖原题，问题是一旦生成失败或内容不合适，已审核的题已被替换，无法挽回。返工把链路拆成：预览生成候选并落 `007_replacement_previews` 草稿（30 分钟过期）→ 教师并排看新旧题与引用 → 确认后按 `preview_id` 原样应用。代价是重写 `backend/internal/quiz/worker/regenerate.go`、新增迁移与两个端点、契约两处、前端对比弹层与 E2E；期间还踩到两个只在真实链路暴露的 bug：预览响应超过服务端 10 秒写超时被 nginx 截断（改为对该响应单独延长写截止），以及预览 ID 按值传递未回传导致应用永远 422（改为指针）。这次返工让「保留已审好的题」从口号变成可验证的行为（`reports/risk-transaction.md`）。
