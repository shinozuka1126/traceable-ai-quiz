# Proposal

## Why

`docs/annotation-guide.md` 的第 1 节此前写着「今天无法开始标注」：系统缺三个接口（创建评测运行、结果列表、冻结基线），`evalimport` 也没有 HTTP 入口。没有评测运行就没有 `eval_results`，没有结果列表就看不到待标样本，最后也无法冻结基线——「双人独立标注」在产品上是不可执行的。

本轮把这条链路补齐，并用真实模型端到端验证。

## What Changes

- 新增 `POST /quiz/eval/datasets`：整批导入评测集（复用 `evalimport` 的行级校验、5 MiB / 500 行上限与幂等）。
- 新增 `POST /quiz/eval/runs`：创建并异步执行评测，逐例驱动 worker，落 `eval_results` 并汇总指标。
- 新增 `GET /quiz/eval/runs/{id}/results`：返回带 `input` / `expected` / `metrics` 的结果列表，供标注者判定。
- 新增 `POST /quiz/eval/baselines`：事务内校验运行完成、比较阈值算门禁、写基线版本并回填 `baseline_id`。
- 授权调整：标注开放给班级成员（`memberWrite`），读与其余写操作仍限班级所有者。
- 契约：新增上述路径与 `EvalResult` 模型；`AnnotationView` 补 `id`（裁定需要）。

## Capabilities

### Modified Capabilities

- `quality-evaluation`：评测执行、结果读取、标注与基线冻结的完整可执行链路。

## Impact

影响 `backend/internal/quiz/{evalcampaign,evaldriver,httpapi,authz}`、`cmd/api`、`docs/openapi.json`、`backend/internal/platform/legacyapp/openapi_test.go` 与 `backend/internal/transport/httpapi/openapi_quiz_test.go` 的计数断言（已实现操作 64 个、计划操作 4 个、契约 22 路径 / 26 操作）。

## Non-goals

- 问答类用例以直答场景执行；「解题引导」场景不在评测范围。
- 不实现 Kappa 一致性系数。
- 不把数据集主键改成 `(id, class_id)`（当前 `dataset_id` 全局唯一，多班需不同 key）。
- 不做执行补偿：进程重启后 `running` 的运行不会自动恢复。
