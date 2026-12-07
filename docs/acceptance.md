# 验收追踪矩阵

每行对应一条能力，`证据` 列指向可复核的位置。凡标注「未验证」的项，不得在答辩或文档中写成通过。

## 1. 基础设施与契约

| 能力 | 证据 | 状态 |
| --- | --- | --- |
| 迁移可重复执行、失败可修复、已应用不可改 | `go test ./migrations/`（12 例）、`docs/verification.md` 任务 1.7 节 | 已验证 |
| OpenAPI 3.1 与路由双向一致、嵌入副本不过期 | `npm run api:check`、`TestOpenAPIMatchesRoutes` | 已验证 |
| 契约规模与鉴权/失败响应 | `TestQuizContractDeclaresAuthAndFailures` | 已验证 |
| 运行时四类失败（401/403/404/422/503） | `internal/quiz/authz`、`internal/quiz/httpapi` 集成测试 | 已验证 |
| 门禁三态与退出码 | `npm run check`、`scripts/eval-gate.mjs`、`eval/fixtures/` | 已验证 |

## 2. 组卷与质量线

| 能力 | 证据 | 状态 |
| --- | --- | --- |
| 选材范围与候选切片 | `internal/quiz/sources` 测试 | 已验证 |
| 引用白名单与码点区间派生 | `internal/quiz/provenance` 测试 | 已验证 |
| 结构化报告与计数归约 | `internal/quiz/runner` + `quality` 测试 | 已验证 |
| 任务入队、幂等、限流 | `internal/quiz/plan`、`httpapi` 测试 | 已验证 |
| 领取、续约、退避、租约条件写 | `internal/quiz/jobs` 7 例 | 已验证 |
| 逐题生成与不可变提示词 | `internal/quiz/prompt`、`generate` 测试 | 已验证 |
| 三次预算与崩溃记账 | `internal/quiz/attempts` 6 例 | 已验证 |
| 语义评审与去重 | `internal/quiz/quality` 21 例 | 已验证（桩） |
| 真实模型生成（DeepSeek） | 2026-12-07 真实对话模型端到端：2/2 接受、逐题审核、发布、两版导出、整卷重生成（`tmp/acceptance-20261207/real-e2e.log`） | 已验证 |
| 真实模型快速集 | 2026-12-07 真实对话模型 + 本地嵌入替身，正式门禁 **16/16 passed**（`quick-real-2.log`、`quick-gate.log`） | 已验证（小样本、关键词判定） |
| 真实嵌入模型与检索质量 | 当前仍用本地 4 维确定性嵌入替身；真实 Embedding API 尚未配置 | **未验证**（需真实 Embedding API） |
| 生成约束（引用长度/指定切片/拒绝编造） | 5 个单测 + 真实模型 quick-12/14/16 | 已验证 |

## 3. 教师工作台

| 能力 | 证据 | 状态 |
| --- | --- | --- |
| 表单、轮询、四状态 | `tmp/ui-regression.mjs` 14 项 | 已验证（浏览器） |
| 题卡、来源高亮、自检原因 | `tmp/ui-itemcard.mjs` 6 项 | 已验证（浏览器） |
| 编辑、重新自检、审核 | `tmp/ui-63.mjs` 5 项 + `recheck` 集成 4 例 | 已验证 |
| 逐题原子替换 | `regenerate` 集成 4 例 | 已验证 |
| 发布事务、快照、并发 | `papers` 集成 8 例 | 已验证 |
| 导出两种格式与两版 | `export` 集成 5 例 | 已验证 |
| 三档响应式布局 | `tmp/ui-shots/`、浏览器断言 | 已验证 |
| 超过 5 MiB 导出报错 | `export_test.go` `TestExportRejectsOver5MiBWithoutTruncation`（6 MB 引文 → 422 `EXPORT_LIMIT`，无附件头、无截断正文） | 已验证 |

## 4. 评测台

| 能力 | 证据 | 状态 |
| --- | --- | --- |
| 数据集清单与 split 校验 | `node --test scripts/eval-dataset.test.mjs` 16 例 | 已验证 |
| JSONL 导入与行级错误 | `evalimport` 集成 8 例 | 已验证 |
| 指标计算 | `evalmetrics` 10 例 | 已验证 |
| 标注与裁定机制 | `evalannotation` 6 例 | 已验证 |
| 基线冻结与审批 | `evalbaseline` 5 例 | 已验证 |
| 对比实验汇总 | `evalcompare` 6 例 | 已验证 |
| 真实基线数字 | `eval/baselines/baseline-v1.json`（`status=pending-first-run`） | **未验证** |
| 人工标注（机制） | development 39 条 + holdout 15 条，双人标注；14 条裁定 | 已验证 |
| 人工标注规模（100–150 条） | 当前 54 条（39 + 15） | **未完成** |
| 已冻结的基线 | development v3 `passed`；holdout v4 `failed`（refusal 0.75）；修复后复评 v5 `passed`（refusal 0.917） | 已验证 |
| 人工标签聚合进指标 | `answer_accuracy` 0.872、`source_accuracy` 0.872 等已写入运行指标 | 已验证 |
| 评测执行与标注链路 | `npm run eval:annotation:e2e` 22 项；`docs/annotation-tutorial.md` 与标注控制台 | 已验证 |
| 自动检索指标 | 45 条问答全映射真实切片；dev holdout 均已跑，`docs/eval-metrics.md` | 已验证 |
| 拒答门槛（相似度阈值） | 45 条逐条实测：误拒 0、漏拒 8→2；holdout 复评 0.917 | 已验证（阈值仅本语料标定） |
| 真实语料上的检索/拒答数字 | `recall_at_4` 1.0、`refusal_accuracy` 0.85 / 0.75、`missed_refuse_rate` 0.15 / 0.25 | 已验证（语料为本数据集专门编写） |

## 5. 集成交付

| 能力 | 证据 | 状态 |
| --- | --- | --- |
| 全量测试与构建 | `npm run check`、`go test -p 1 ./...` | 已验证 |
| Compose 端到端（生成→审核→发布→导出） | `tmp/p8-quiz-e2e.mjs` 19 项 | 已验证 |
| worker 重启恢复 | `tmp/p8-restart-*.mjs` | 已验证 |
| 非 root、只读根 | `docker inspect`（api/worker/web：65532/101 + read-only） | 已验证 |
| 私有文件不可匿名访问 | 端到端「未登录下载讲义被拒 401」 | 已验证 |
| 就绪探针 2 秒内失败 | MySQL 暂停后 1.48s 返回 503 | 已验证 |
| 停机预算 15s / 20s | 实测 api 0.41s、worker 0.63s | 已验证 |
| JSON 日志与无密钥 | 6/6 JSON、4 个密钥串均未出现 | 已验证 |
| 备份恢复与删除演练 | 备份 0.75s、恢复 7.03s、恢复后已删文件 404 | 已验证 |
| 依赖扫描 | 2026-12-05 `RESULT PASS`；2026-12-07 复跑因 `vuln.go.dev` 不可达 `BLOCKED` exit 2 | 已验证（历史）/本次阻断 |
| 旧功能回归（问答/SSE） | `scripts/regression-knowledge.mjs` 30 项 | 已验证（本地网关替身） |
| 问答场景可选（guided/direct） | `docs/verification.md`「解题引导」按场景可选节；真实模型 direct 12–13/13 | 已验证（小样本） |

## 6. 汇总

- 已验证：33 项
- 未验证：2 项（真实基线数字文件、真实嵌入模型与检索质量）
- 未完成：1 项（标注规模 100–150 条：已标 54 条）

未验证项在 `docs/verification.md` 对应小节中均有说明，不得当作通过。

### 重点覆盖与定向换题前端（2026-12-06）

| 验收流程 | 本次结果 | 范围 |
| --- | --- | --- |
| 填写本次重点 → 查看覆盖题数和标签 → 预览旧题、新题及原文 → 放弃或确认 → 局部刷新 | 浏览器回归通过 | 375 / 768 / 1440 px；隔离接口响应，含 409 冲突及覆盖刷新失败重试。命令及边界见 docs/verification.md 同日记录。 |

### 组卷任务控制端点（2026-12-06）

| 能力 | 证据 | 状态 |
| --- | --- | --- |
| 选材列表（仅已发布、活动代次、定位类型与边界） | `GET /quiz/sources` 集成测试；真实栈 `controls-smoke.mjs` | 已验证 |
| 任务详情（冻结参数、计数、错误码、时间线） | `GET /quiz/runs/{run_id}` 集成测试 | 已验证 |
| 取消任务（幂等、草稿保留、生成任务取消） | `POST /quiz/runs/{run_id}/cancel` 集成测试 | 已验证 |
| 整卷重生成（新任务/新草稿、旧卷不变、版本冲突 409） | `POST /quiz/papers/{paper_id}/regenerate` 集成测试与真实栈冒烟 | 已验证（端点与任务创建） |
| 工作台选材、任务详情、取消、整卷重生成入口 | `npm run test:quiz-controls`，375/768/1440 px | 已验证（隔离接口替身） |
| 整卷重生成后的实际题目质量与审核发布 | 需要真实课程网关 | 未验证 |
