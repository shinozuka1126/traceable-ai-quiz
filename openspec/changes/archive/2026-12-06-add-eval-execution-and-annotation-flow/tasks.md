# Tasks

## 1. 评测集导入

- [x] 1.1 暴露 `POST /quiz/eval/datasets` 并复用 `evalimport` 的行级校验、上限与幂等。**2026-12-06 完成：** `httpapi/eval_import.go`；真实栈导入 2 例返回 201。
- [x] 1.2 行级错误整批拒绝、超限返回 413。**2026-12-06 完成：** `evalimport` 既有语义 + 处理器映射；错误体含行级明细。

## 2. 评测执行

- [x] 2.1 新增 `evalcampaign` 包：读数据集用例、逐例驱动 `evaldriver`、落结果、汇总指标。**2026-12-06 完成：** `evalcampaign/{store,campaign}.go`。
- [x] 2.2 `POST /quiz/eval/runs` 异步执行并返回 202。**2026-12-06 完成：** goroutine + 30 分钟超时；真实栈运行进入 `awaiting_annotation`。
- [x] 2.3 执行失败落 `failed` 并带原因，不静默停留 `running`。**2026-12-06 完成：** 首版吞错导致卡在 `running`，已修为记录日志并写失败终态。
- [x] 2.4 修复 `generation_runs.created_by` 外键失败。**2026-12-06 完成：** 执行器接收发起人 ID；E2E 出题用例 2/2 成功。
- [x] 2.5 问答类用例标记 `invalid` 并写明原因，不计入指标。**2026-12-06 完成：** `qa_execution_not_implemented`。
- [x] 2.6 问答类用例真实执行：抽取 `AnswerKnowledge` 供评测复用，`QARunner` 接口 + `qaBridge` 适配，结果落 `answer`/`citations`/`chunk_ids`。**2026-12-06 完成：** 端到端实测 `answer=HTTP 默认端口是 80。[1]`、`chunk_ids=1`；评测以直答场景运行。
- [x] 2.8 真实数据集迁移：45 条问答映射到真实切片，development / holdout 各跑一次。**2026-12-06 完成：** `npm run eval:prepare:real`；映射 45/45；dev `recall_at_4=1.0`、`mrr_at_4=0.944`、`refusal_accuracy=0.848`，holdout `0.75`；缺口 `missed_refuse_rate` 0.15 / 0.25 已如实记录。
- [x] 2.7 自动检索指标：执行期收集样本，收尾调用 `evalmetrics` 的 `RecallAt4`/`MRRAt4`/`RefusalAccuracy`，空分母给 null。**2026-12-06 完成：** 实测 `recall_at_4=1`、`mrr_at_4=1`、`refusal_accuracy=1`（样本量 1）；口径写入 `docs/eval-metrics.md`。

## 3. 结果与标注

- [x] 3.5 人工标签聚合：裁定优先、一致次之、未裁定不计分母；读取运行/报告/冻结前刷新；基线理由落库。**2026-12-06 完成：** `RefreshAnnotationMetrics`；实测 dev `answer_accuracy=0.872`、`labeled_coverage=1.0`；基线 v3 门禁 passed，reason 已存入 `approvals_json`。
- [x] 3.4 标注可用性：出题结果携带题目内容、结果列表对成员开放、新增标注控制台与教程。**2026-12-06 完成：** `eval_results.metrics.items`；`memberRead` 授权级别；`scripts/annotation-console.mjs`（setup/pending/submit/adjudicate/status/baseline）；`docs/annotation-tutorial.md`；真实栈冒烟通过。
- [x] 3.1 新增结果列表接口，返回 input/expected/metrics。**2026-12-06 完成：** `GET /quiz/eval/runs/{id}/results`；契约新增 `EvalResult`。
- [x] 3.2 标注开放给班级成员，读与其余写操作仍限所有者。**2026-12-06 完成：** `authz` 新增 `memberWrite` 级别与 `MemberWriteMiddleware`；`authz` 测试全 PASS。
- [x] 3.3 `AnnotationView` 补 `id`，使裁定可用。**2026-12-06 完成：** 契约与处理器同步；裁定从 422 变为 200。

## 4. 基线

- [x] 4.1 `POST /quiz/eval/baselines`：完成态校验、阈值比较、事务写版本、回填基线。**2026-12-06 完成：** `FreezeBaseline` + `ComputeGate`；单测覆盖三态与空分母。
- [x] 4.2 门禁缺失指标按 `blocked` 处理，不当作 0 或 100%。**2026-12-06 完成：** `ComputeGate` 单测含空分母用例。

## 5. 验证与记录

- [x] 5.1 Go test/vet、契约检查、前端构建、门禁全绿。**2026-12-06 完成：** `go test ./...`、`go vet`、`npm run check` exit 0；契约计数断言已同步（64 已实现 / 4 计划 / 22 路径 26 操作）。
- [x] 5.2 端到端脚本固化并接入 npm。**2026-12-06 完成：** `scripts/eval-annotation-e2e.mjs`、`npm run eval:annotation:e2e`，17 项断言全 PASS。
- [x] 5.3 更新标注指南与验收矩阵。**2026-12-06 完成：** `docs/annotation-guide.md` 重写为可执行流程；`docs/acceptance.md` 增加「评测执行与标注链路」并调整未完成项说明。
