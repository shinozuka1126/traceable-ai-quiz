# PR 准备：复核固定上游快照与逐文件导入清单

## 状态

- **未创建 PR、未提交、未推送、未发送外部消息。**
- Base：`main`（当前引用 `431e1b1f...`）；Head：当前工作区；未创建分支。
- 主题：只处理任务 1.2 的上游快照复核、逐文件裁定、校验脚本与回归测试。
- 任务 1.3 已启动首批 4 个 SQL 导入，但未复制任何业务代码；不改固定快照字节，不改 `v0.0.1-skeleton` 标签。
- 当前结论：**256 项字节、commit/tree 来源绑定、路径反例和 4/48/204 裁定均已按本次复跑通过；任务 1.2 已勾选。** 独立评审未执行，仅作为可选复核，不构成阻断。Go 1.26.11 扫描结果见 [Go 单主题 PR](go-toolchain-pr.md)，不属于本 PR 的验收范围。

## 变更范围

| 文件 | 变更 | 目的 |
| --- | --- | --- |
| `docs/upstream.md` | 更新 2026-11-18 本轮哈希/来源绑定/反例/Go 结果；保留历史记录 | 让 256 项裁定与证据边界可复核 |
| `docs/upstream-authorization.md` | 失效的第 12 节链接已修正；声明所有者确认不证明快照来源 | 避免把授权记录当成来源证明 |
| `scripts/verify-upstream-snapshot.py` | 强制路径逐字一致、拒绝重复/别名、分开输出清单文件哈希；新增 `--git-repo` 只读对象绑定 | 修复错误路径可按哈希唯一匹配通过的问题，并把 ZIP 绑定到 commit/tree |
| `scripts/test_verify_upstream_snapshot.py` | 11 个标准库 unittest：正常、改名、重复、`./` 别名、大小写别名、篡改、缺项、清单加项/重复/别名/字段改动 | 让路径与清单失败语义可独立复跑 |
| `docs/reviews/upstream-verification.md` | 本轮环境、快照、来源绑定、反例与结论 | 供独立复现 |
| `docs/reviews/upstream-import-pr.md` | 本 PR 文案 | 交付材料 |
| `openspec/changes/define-traceable-quiz-platform/tasks.md` | 1.2 按本次证据勾选，补证据说明；1.3 记录首批启动 | 任务状态与证据同步 |

文件数为 7（≤20）。人工修改行数见下方“规模与分块评审”。

## 证据摘要

- 固定快照：`source.zip` SHA-256 `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697`；`manifest.json` 文件 SHA-256 `5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5`；清单声明 `archive_sha256` 与归档一致。
- 256/256：路径、大小、SHA-256、Git blob OID 全部一致；无缺失、重复、额外文件或大小写别名。
- 来源绑定：本机课程仓库 `git cat-file -p a798813...` 得到 tree `627d261...`；`git ls-tree -r` 256 个 blob 与清单 256/256 一致；`git archive`（`core.autocrlf=false`、`core.eol=lf`）导出 ZIP 的 SHA-256 与 `source.zip` **完全相同**。
- 反例：改名、重复、`./` 别名、大小写别名、字节篡改、归档缺项、清单加项/重复/大小写别名/字段改动均退出 1；`scripts/test_verify_upstream_snapshot.py` 11/11 通过。
- 静态计数：第 5 节 256 行，导入 4 / 1.3 适配或人工合并 48 / 排除 204；分组小计 256。
- 敏感排除：`browser-requests.json`、`capture-panels.json`、含邀请码截图、课程 PDF、`scripts/knowledge-test.mjs`、上游 `docs/verification.md`。
- 第三方/种子：Swagger UI 7 个 Apache-2.0 文件、favicon 无独立许可、`seeds/` 只有说明文件；所有者确认不覆盖第三方或未跟踪课程材料。

## 规模与分块评审

规模：**7 个文件，约 1704 行**。其中 6 个新增/未跟踪文件 1703 行（`docs/upstream.md` 765 行、`scripts/verify-upstream-snapshot.py` 444 行、`scripts/test_verify_upstream_snapshot.py` 213 行、`docs/reviews/upstream-verification.md` 160 行、本文件 99 行、`docs/upstream-authorization.md` 23 行）；`openspec/changes/define-traceable-quiz-platform/tasks.md` 为 +1/−1。文件数 7≤20，但行数超过默认 400 行；原因是固定快照的 256 行逐文件表、来源绑定命令与失败反例记录本身即超过 400 行，不能为满足上限删掉可复核证据。

`docs/verification.md` 的 2026-11-18 记录与 `docs/reviews/codex-review-1.2-go.md` 是跨两个主题的共享证据，未计入上表；实际提交时应把上游段落放本 PR，或单独提交 docs-only 复核 PR，避免与 Go 主题混在一起。

分块评审顺序：1) `verify-upstream-snapshot.py` + `test_verify_upstream_snapshot.py`（先确认失败关闭）；2) `docs/upstream.md` 第 2/9 节的 256 项与来源绑定；3) 第 5 节 4/48/204 逐文件裁定与敏感项；4) 授权记录与 PR 文案。脚本与反例必须同块评审，不能拆成无法验证的两半。

## 验收 Scenario 对照

| Scenario | 当前状态 | 证据/缺口 |
| --- | --- | --- |
| 固定提交/tree 与 design D1 一致 | passed | commit `a798813...`；tree `627d261...`；本机 Git 对象读取 |
| 256 路径字节、SHA-256、blob OID 一致 | passed | `verified 256/256`；`git.verified 256/256` |
| 无缺失、重复、额外文件 | passed | 脚本反例均 exit 1；正常快照 256/256 |
| 逐文件 4/48/204 且有理由 | 静态 passed | 256 行、计数与分组小计一致 |
| 不把哈希清单当导入许可 | 静态 passed | 文档明确“裁定不是已导入” |
| 敏感项被排除 | 静态 passed | 关键敏感文件逐项列明 |
| 第三方/种子权利边界 | 静态 passed | Swagger 7、favicon、seeds 说明 |
| 任务 1.2 已勾选、1.3 已启动首批但未验收 | passed | `tasks.md` 与导入账本一致 |
| 独立评审（可选） | pending | 未执行独立评审；仅作建议，不构成阻断；未创建子代理、未发送外部消息 |
| 环境与权限 | passed | `danger-full-access`；Docker 恢复后 29.8.0；Git/Python/Node 命令实际执行 |

## 复跑命令

```powershell
git status --porcelain=v1 -uall
git branch --show-current
git rev-parse HEAD
git rev-parse 'v0.0.1-skeleton^{commit}'

python scripts/test_verify_upstream_snapshot.py
python scripts/verify-upstream-snapshot.py `
  --archive .local/upstream/a798813/source.zip `
  --manifest .local/upstream/a798813/manifest.json `
  --git-repo 'E:\projects\互联网开发课程项目' `
  --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 `
  --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 `
  --expect-files 256

git -C 'E:\projects\互联网开发课程项目' rev-parse 'a798813fe06b0657b86e0ab84285adec2fdf2875^{commit}'
git -C 'E:\projects\互联网开发课程项目' cat-file -p a798813fe06b0657b86e0ab84285adec2fdf2875
```

来源绑定导出（仅在需要复核时，写入被忽略的 `tmp/`）：

```powershell
git -C 'E:\projects\互联网开发课程项目' -c core.autocrlf=false -c core.eol=lf `
  archive --format=zip --output=tmp/upstream-source-binding/review.zip `
  a798813fe06b0657b86e0ab84285adec2fdf2875
# 期望 SHA-256：5145d9c8...，与 source.zip 相同
```

## 回退

- 只回退本 PR 的文档/脚本/测试改动，保留 `.local/upstream/a798813/**`、`.git` 历史、`v0.0.1-skeleton` 标签和其他未提交成果。
- 不删除快照、不改 manifest、不重置工作区；若脚本修正被回退，1.2 的勾选应重新评估，不能沿用本次证据。
- 不把 Go 修复的回退混入本 PR；Go 工具链升级与复扫见 [Go 单主题 PR](go-toolchain-pr.md)。

## 未完成与可选复核

- 已完成：任务 1.2 证据复跑与勾选；1.3 首批 4 个 SQL 导入与账本。
- 未完成：1.3 的 48 项适配、登录/班级/讲义回归、真实 MySQL/Qdrant 门禁；未创建 PR，未提交、推送或发送外部消息。
- 可选复核重点：来源绑定是否足够、脚本是否真正失败关闭、4/48/204 是否有漏项、敏感/第三方/种子边界是否成立。复核意见作为建议，不作为勾选前置。
- 跨两项变更的问题与结论清单见 [独立评审清单](codex-review-1.2-go.md)。
