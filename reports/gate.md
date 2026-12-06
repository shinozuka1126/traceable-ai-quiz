# 门禁：先红后绿

## 门禁是什么

- 执行器：`scripts/gate.mjs` + `scripts/check.mjs`（退出码 0 passed / 1 failed / 2 blocked；某步失败即停，不允许空步骤冒充通过）。
- 一键入口：`npm run check`（等价于 Makefile 的 `make check`）。
- 覆盖步骤：门禁自测 → 评测 fixture 三态 → 规约严格校验 → 契约与嵌入副本一致 → Go 测试与 vet（容器内）→ 前端类型检查与构建 → 隔离容器骨架验收。
- CI：`.github/workflows/gate.yml`，`push`/`pull_request` 到 `main` 时执行 `make check` 与 `make check-security`。

## 先红：门禁挡住了一次

演练方式：在 `backend/internal/quiz/focus/gate_drill_test.go` 注入一个必然失败的用例，执行快速门禁：

```powershell
npm run check -- --unit-only
```

结果：退出码 **1**，门禁在 `go` 步骤停止，后续步骤不再执行。

```text
==> [gate-selftest] 门禁执行器单元测试
✔ 当前仓库里的基线是待跑状态，门禁应阻断
...
FAILED: [go] 退出码 1
ERROR: failed to build: ... go test ./... && go vet ./... did not complete successfully: exit code: 1
```

完整日志：`reports/gate-red.log`。

## 后绿：移除失败用例后完整门禁通过

```powershell
npm run check
```

结果：退出码 **0**，包含骨架容器在内的全部步骤通过。

```text
Totals: 14 passed, 0 failed (14 items)
==> [contract] 契约与嵌入副本一致性
==> [go] 容器内 go test 与 go vet
==> [frontend] 前端类型检查与构建
==> [skeleton] 隔离容器骨架验收
门禁通过；不含数据库、真实模型与完整质量评测，见 docs/testing.md。
```

完整日志：`reports/gate-green.log`。

## 如实说明

1. 本机是 Windows，未安装 `make`；`make check` 与 `npm run check` 是同一条命令，本地跑的是后者，CI 跑前者（Ubuntu runner）。这一点不隐瞒。
2. ~~CI 工作流已随仓库提交，但分支保护规则需要在 GitHub 仓库设置里启用，未验证保护是否已生效。~~ **2026-12-06 已启用并实测**，见下节。

## CI 与分支保护（2026-12-06 验证）

- GitHub Actions 共 6 次运行（`gate` 工作流）：最近一次 push 到 `main` 为运行 #6（`actions/runs/47654463187`，success）；PR #1 的 `pull_request` 运行为 #5（`actions/runs/47654439515`，success），PR #1 在检查通过后合入（合并提交 `95fc15e`）。
- 直接 push 受保护分支的实测：

```text
remote:
remote: - Changes must be made through a pull request.
remote:
! [remote rejected] protection-check -> main (push declined due to repository rule violations)
error: failed to push some refs to 'https://github.com/xugaopeng0/traceable-ai-quiz.git'
```

- 结论：`main` 已保护，改动必须经 PR 合入；本文件这次更新同样通过 PR 提交，而不是直接推 `main`。
3. 红绿演练的失败是注入的演练用例，不是历史事故；目的是证明门禁确实会阻断，而不是走形式。

## 相关文件

- `scripts/gate.mjs`、`scripts/check.mjs`：门禁执行器与步骤表。
- `Makefile`：`check` / `check-fast` / `check-security`。
- `.github/workflows/gate.yml`：CI 门禁。
- `reports/gate-red.log`、`reports/gate-green.log`：两次运行的原始输出。
