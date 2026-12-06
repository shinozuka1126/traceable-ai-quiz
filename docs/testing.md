# 测试约定、门禁与隔离配置

本文件是 [AGENTS.md](../AGENTS.md) 与 [project-standards.md](project-standards.md) 第 4 节的执行细则：规定用例分类、目录与命名、判定信号、隔离配置，以及 `npm run check` 的退出码语义。

## 1. 一键门禁

```sh
npm run check               # 完整门禁
npm run check -- --unit-only # 跳过隔离容器骨架验收
npm run check -- --list     # 只列出步骤与所需工具
npm run test:gate           # 单独跑门禁执行器自身的单元测试
```

门禁按顺序执行下列步骤，任何一步退出码非 0 即整体失败：

| 步骤 | 内容 | 所需工具 |
| --- | --- | --- |
| gate-selftest | `scripts/gate.test.mjs`，校验门禁自身的通过/失败/阻断语义 | node |
| spec | `openspec validate --all --strict` | node、openspec |
| contract | `scripts/sync-openapi.mjs --check`，OpenAPI 与 JSON Schema 副本一致性 | node |
| go | 固定 Go 镜像内 `go test ./... && go vet ./...` | docker |
| frontend | 固定 Node 镜像内 `tsc --noEmit && vite build` | docker |
| skeleton | 隔离 Compose 项目的骨架验收（`--unit-only` 时跳过） | node、docker |

**退出码**（与 [evaluation.md](evaluation.md) 的门禁口径一致）：

| 码 | 含义 | 触发条件 |
| ---: | --- | --- |
| 0 | passed | 全部步骤退出码 0 |
| 1 | failed | 某个步骤退出码非 0；后续步骤不再执行 |
| 2 | blocked | 必需工具缺失、Docker 守护进程不可达，或门禁配置不合法 |

**未实现的检查不得冒充通过**：步骤必须登记真实命令；`command` 为空、`implemented: false` 或 `id` 重复都会让 `assertRunnable` 在运行前抛错，最终以 2 退出。本门禁**不**声称覆盖数据库、真实模型与完整质量评测——这些由各自任务的门禁补齐，见第 5 节。

## 2. 用例分类与目录约定

每个功能按三类用例组织，命名直接写进测试函数名，便于检索与评审：

| 类别 | 关注点 | 命名后缀 | 典型内容 |
| --- | --- | --- | --- |
| 正常 | 合法输入走通主路径 | `...Normal` / 描述性名称 | 创建、读取、发布成功分支 |
| 失败 | 应当被拒绝 | `...Failure` 或 `...Rejects...` | 参数非法、无权限、资源不存在、依赖不可达 |
| 边界 | 阈值与极端值 | `...Boundary` / `...Enforces...` | 数量 0/1/30/31、分页 0/1/100/101、`start=end`、越界、emoji、版本冲突 |

现有示例：`backend/migrations/quiz_migration_test.go` 的 `TestQuizCoreUpgradesExistingSchema`（正常）、`TestQuizCoreRejectsCrossClassLinks`（失败）、`TestQuizCoreEnforcesUniqueKeys`（边界）。新用例照此命名，不再引入第二套分类。

夹具目录遵循同一分类：

```text
<package>/testdata/normal/      合法输入样本
<package>/testdata/failure/     应被拒绝的样本
<package>/testdata/boundary/    阈值与极端值样本
```

`testdata/` 不会被 Go 编译，也不得存放真实讲义、学生数据或模型原始输出；需要真实数据的用例使用隔离环境并留在 `tmp/`（不提交）。

## 3. 判定信号

每例开始前先固定判定信号，不用“HTTP 200”或“页面没报错”单独判定成功：

| 信号 | 记录方式 |
| --- | --- |
| HTTP 状态与业务码 | 响应 `status` 与 `code` 字段 |
| 持久化状态 | 任务/题目/题卷/审核的状态、`revision`、`version` |
| 数据变化 | 相关表行数增量，跨班泄露为 0 |
| 外部调用 | 网关调用次数（故障注入时应为 0） |
| 附件可读性 | 失效来源返回 410/404，正文不可读出 |
| UI 状态 | 加载/正常/错误/空四状态与重试入口 |

日志与请求号只用于关联，不作为通过依据。

## 4. 隔离配置

固定使用下列环境变量，不写死口令、不连演示数据：

| 变量 | 用途 |
| --- | --- |
| `MYSQL_MIGRATION_TEST_DSN` | 迁移测试专用库；未设置时相关用例 `t.Skip` |
| `MYSQL_TEST_DSN` | 基础平台集成测试库 |
| `MYSQL_TEST_DSN_NGRAM3` | ngram 守卫负例（`ngram_token_size=3`） |
| `QDRANT_TEST_URL` | 独立 Qdrant 实例 |
| `BROWSER_ARTIFACT_DIR` | 浏览器回归截图与原始结果，默认落在 `tmp/` |
| `BASE_URL` / `ADMIN_USERNAME` / `ADMIN_PASSWORD` | 已启动实例的回归目标 |

隔离要求：

- 每个包在测试开始时重建自己的表结构，因此**多个需要数据库的包必须串行执行**：`go test -p 1 ./...`。并行时后启动的包会删掉前一个包正在用的表，表现为 `MIGRATION_SCHEMA_MISMATCH`。
- 每次运行使用独立的数据库/schema 或唯一资源前缀，并在用例结束时只清理本轮标识；禁止指向演示或实际数据卷。
- 讲义文件只写测试临时目录；Qdrant 使用独立集合。
- 故障注入只作用于隔离环境，结束后恢复。
- 缺少账号、服务或工具时以非零退出或 `t.Skip` 明确记录，不得跳过业务段后声称通过。

## 5. 尚未纳入一键门禁的检查

下列检查各自有独立任务，当前**不在** `npm run check` 内，也不得以空命令冒充：

| 检查 | 现有入口 | 归属任务 |
| --- | --- | --- |
| 真实 MySQL 迁移与约束 | `go test ./migrations/`（需 `MYSQL_MIGRATION_TEST_DSN`） | 1.6 / 1.7，已完成 |
| 依赖漏洞扫描 | `npm run security:go` | 8.7 |
| 浏览器回归 | `npm run test:browser` | 6.8 / 8 |
| 16 例 AI 快速集 | 待实现 | 2.5 |
| 质量评测与回归门禁 | 待实现 | 7 |

`npm run check` 只覆盖表中已实现的部分；完整业务门禁在对应任务落地后逐项并入，并入时同样登记为真实步骤并遵循第 1 节的退出码语义。
