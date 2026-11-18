# 上游快照独立复核记录（2026-11-18，完全权限）

## 1. 环境、权限与工作区保护

- 工作台策略：`danger-full-access`；审批提示禁用，无需申请权限升级。`pwsh`、Git、Python、Node、npm、Docker 均可执行，未再出现 2026-11-04 的 `SetNamedSecurityInfoW` ACL 错误。
- 工具版本：Git 2.49.0.windows.1；Python 3.13.1；Node 24.21.0；npm 11.19.0；Docker 29.8.0；Docker Compose v5.5.1；OpenSpec 1.13.1。
- 仓库状态：分支 `main`；`HEAD` 与 `v0.0.1-skeleton` 均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；起始 `git status --porcelain=v1 -uall` 显示 6 个已跟踪修改、15 个未跟踪文件（合计 21 行），与协调者记录一致。本轮新增 `scripts/test_verify_upstream_snapshot.py` 并修改 define tasks 后为 7 修改 + 16 未跟踪；初始改动全部保留。
- 本轮没有 reset、覆盖、暂存或提交任何既有改动；没有修改 `.local/upstream/a798813/source.zip`、`manifest.json`、本机课程仓库或 `v0.0.1-skeleton` 标签。
- `git check-ignore -v` 确认 `.env`（`.gitignore:2`）、`.local/`（`.gitignore:7`）、`tmp/`（`.gitignore:31`）均被忽略；快照 ZIP 与 manifest 未进入 Git。

## 2. 固定快照校验

执行命令：

```powershell
python scripts/verify-upstream-snapshot.py `
  --archive .local/upstream/a798813/source.zip `
  --manifest .local/upstream/a798813/manifest.json `
  --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 `
  --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 `
  --expect-files 256
```

实际输出（exit 0）：

```text
archive.sha256            5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697
manifest.sha256           5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5
manifest.archive_sha256   5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697
commit                    a798813fe06b0657b86e0ab84285adec2fdf2875
tree                      627d2613f5de6bc038ca98837a0704226ff699c0
manifest.file_count       256
manifest.files            256
expect.files              256
archive.files             256
verified                  256/256
RESULT           PASS（归档、清单、数量、路径、逐文件大小、SHA-256、blob OID 均一致）
```

| 项目 | 本轮结果 |
| --- | --- |
| 归档 SHA-256 | `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697` |
| 清单文件 SHA-256 | `5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5` |
| 清单声明 `archive_sha256` | `5145d9c8...`（与归档一致） |
| 文件数 | 清单 256、归档 256、唯一路径 256 |
| 逐文件 | 256/256 的路径、大小、SHA-256、Git blob OID 一致 |
| 路径 | 无缺失、重复、额外文件或大小写别名 |

清单文件哈希与清单内 `archive_sha256` 分开输出；上一版把后者误标为 `manifest.sha256` 的问题已修正。上表全部是本轮重算值，不沿用 2026-11-04 记录。

## 3. 指定提交与归档的来源绑定

本机课程仓库：`E:\projects\互联网开发课程项目`（`origin` 指向 `github.com/xugaopeng0/courseproject-smartteachingwebsite.git`）。只执行只读 Git 命令，未修改其工作树。

```powershell
git -C 'E:\projects\互联网开发课程项目' rev-parse 'a798813fe06b0657b86e0ab84285adec2fdf2875^{commit}'
# a798813fe06b0657b86e0ab84285adec2fdf2875 ; exit 0

git -C 'E:\projects\互联网开发课程项目' cat-file -p a798813fe06b0657b86e0ab84285adec2fdf2875
# tree 627d2613f5de6bc038ca98837a0704226ff699c0
# parent dd04c3651e6ec1782d82bd61506b91cef723cb72
# author xugaopeng <xugaopeng0@gmail.com> 1793148814 +0800
# committer xugaopeng <xugaopeng0@gmail.com> 1793148814 +0800
# docs(report): add captured-payload screenshots ... ; exit 0

git -C 'E:\projects\互联网开发课程项目' rev-parse 'a798813fe06b0657b86e0ab84285adec2fdf2875^{tree}'
# 627d2613f5de6bc038ca98837a0704226ff699c0 ; exit 0
```

`git ls-tree -r -z --full-tree a798813...` 返回 256 个 blob；快照脚本的 `--git-repo` 模式逐项比较 mode、type、blob OID，结果：

```text
git.commit.resolved       a798813fe06b0657b86e0ab84285adec2fdf2875
git.commit.tree           627d2613f5de6bc038ca98837a0704226ff699c0
git.tree.resolved         627d2613f5de6bc038ca98837a0704226ff699c0
git.files                 256
git.verified              256/256
```

实际导出命令（exit 0）：

```powershell
git -C 'E:\projects\互联网开发课程项目' -c core.autocrlf=false -c core.eol=lf `
  archive --format=zip `
  --output='E:\projects\互联网小组项目\tmp\upstream-source-binding\git-archive-a798813-lf.zip' `
  a798813fe06b0657b86e0ab84285adec2fdf2875
```

- 导出文件大小：`3794154` 字节。
- 导出文件 SHA-256：`5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697`，与 `.local/upstream/a798813/source.zip` **完全相同**。
- 对该导出文件再跑快照脚本（带 `--git-repo`）：`git.verified 256/256`、`verified 256/256`、`RESULT PASS`、exit 0。

注意：在同一 Windows 仓库直接执行不带 `-c core.autocrlf=false -c core.eol=lf` 的默认 `git archive`，会得到不同的归档字节（CRLF 转换）。这只说明导出配置必须固定，不说明固定快照有误；上面记录的是可复现出原始 SHA-256 的命令。

这组证据形成“commit 对象 → tree → 256 blob → 导出 ZIP 字节 → manifest”的完整链。manifest 自报 commit/tree 仍不是独立证明，但已与本机 Git 对象和归档字节三方一致。未使用公开 `main`、相邻工作树或重新克隆的默认分支替代固定提交。

## 4. 脚本反例（独立临时副本）

反例仅在 `tmp/upstream-source-binding/cases/` 生成，未改动 `.local/upstream/**` 原件。每个反例都返回非零退出码：

| 反例 | 构造 | 退出码 | 关键结果 |
| --- | --- | ---: | --- |
| 改名 ZIP 条目 | `renamed/<原路径>` | 1 | `归档条目不在清单中` + `MISSING` |
| 重复 ZIP 条目 | 同一文件写入两次 | 1 | `归档存在重复路径`，文件数 257 ≠ 256 |
| `./` 别名 | `./<原路径>` | 1 | `包含空段、. 或 ..`，且不在清单 |
| 大小写别名（ZIP） | 原文件 + 全大写副本 | 1 | `归档存在仅大小写不同的路径别名` |
| 字节篡改 | 在条目末尾加 1 字节 | 1 | size 7≠6、SHA-256 与 blob OID 均不一致 |
| 归档缺项 | 删除一个 ZIP 条目 | 1 | 文件数 255≠256、`MISSING` |
| 清单多出路径 | 追加不存在的合法条目 | 1 | 清单 257≠256、`MISSING` |
| 清单重复路径 | 追加同一 path | 1 | `清单存在重复路径` |
| 清单大小写别名 | 追加仅大小写不同的 path | 1 | `清单存在仅大小写不同的路径别名` |
| 清单字段篡改 | 改一个 `sha256` | 1 | 逐文件 SHA-256 差异；清单文件 SHA-256 变化 |

结论：脚本不再用“哈希唯一匹配”替代路径匹配；重复路径、`./`/`..`/反斜杠/绝对路径、大小写别名、字节篡改和清单缺项/重复/改动都会失败关闭。

可重复的回归测试：`python scripts/test_verify_upstream_snapshot.py` 运行 11 个标准库 unittest（正常、改名、重复、`./` 别名、大小写别名、篡改、缺项、清单加项/重复/别名/字段改动），结果 `Ran 11 tests ... OK`，exit 0。手工反例与 unittest 相互独立，unittest 不触碰固定快照。

## 5. 逐文件裁定复核

- 第 5 节逐文件表 256 行，编号 1–256 连续；结论计数为 **导入 4 / 1.3 适配或人工合并 48 / 排除 204**，分组小计 7+7+40+57+19+12+9+91+13+1=256。
- 4 个导入项均为 SQL；本任务未复制。48 个适配项覆盖认证、班级、讲义、知识库、提示词、worker、前端、Compose 与依赖锁；1.3 必须人工合并，不能整体覆盖。
- 敏感项仍排除：`docs/reports/evidence/browser-requests.json`、`capture-panels.json`、含邀请码的 `01-quiz-app.png`、课程 PDF、`scripts/knowledge-test.mjs`、上游 `docs/verification.md`。
- 第三方与种子边界不变：Swagger UI 7 个 Apache-2.0 文件、favicon 无独立许可、`seeds/README.md` 不是可公开材料；所有者确认不扩展到第三方或未跟踪课程材料。
- 静态计数只证明文档内部一致；本轮新增的字节/哈希/Git 对象证据才是快照完整性证据。裁定不是导入许可，1.3 才允许按清单复制。

## 6. 结论（门槛修订前，历史；当前见第 8 节）

下表是门槛修订前的状态，已被第 8 节取代，保留用于审计。

| 项目 | 状态 |
| --- | --- |
| 工作区保护、Git 基线、忽略规则 | passed（起始 6 修改 + 15 未跟踪全部保留；本轮后 7+16；HEAD/tag `431e1b1`） |
| 归档/清单/256 项字节 | passed（256/256；archive `5145d9c8...`；manifest `5543f3c5...`） |
| commit/tree 来源绑定 | passed（`a798813...` → tree `627d261...`；`git archive` 复现相同 SHA-256） |
| 路径/重复/别名/篡改反例 | passed（均 exit 1） |
| 4/48/204 静态裁定 | passed（仅文档内部一致） |
| **任务 1.2** | **证据已补齐，仍不勾选；等待 Codex Review** |
| 任务 1.3 | 未启动 |
| Go 安全修复 | **本轮 `security:go` 失败：`GO-2026-6859`，修复版本 Go 1.26.11；不能记通过** |
| PR | 未创建；未提交、推送、发布或发送外部消息 |

## 7. 复现入口

```powershell
git status --porcelain=v1 -uall
git branch --show-current
git rev-parse HEAD
git rev-parse 'v0.0.1-skeleton^{commit}'
git check-ignore -v .env .local/upstream/a798813/source.zip .local/upstream/a798813/manifest.json

python scripts/test_verify_upstream_snapshot.py

python scripts/verify-upstream-snapshot.py `
  --archive .local/upstream/a798813/source.zip `
  --manifest .local/upstream/a798813/manifest.json `
  --git-repo 'E:\projects\互联网开发课程项目' `
  --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 `
  --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 `
  --expect-files 256
```

反例生成器与临时归档在 `tmp/upstream-source-binding/`（被忽略），不进入 Git。完整命令与退出码另见 [上游文档第 9 节](../upstream.md#9-验证记录) 和 [独立评审清单](codex-review-1.2-go.md)。

## 8. 门槛修订后复核结论（2026-11-18 本次复跑，当前）

第 6 节是门槛修订前的状态记录，已被本节取代；历史命令与结果保留，不覆盖。

- 任务 1.2 已按本次可复核证据勾选，不再等待另一成员结论。勾选依据：
  - `python scripts/test_verify_upstream_snapshot.py`：11/11，exit 0。
  - `python scripts/verify-upstream-snapshot.py ... --git-repo ... --expect-files 256`：`verified 256/256`、`git.verified 256/256`、`RESULT PASS`，exit 0。
  - `git archive`（LF 配置）导出 ZIP：3794154 字节，SHA-256 `5145d9c8...`，与 `source.zip` 相同。
  - 4/48/204 裁定：256 行编号连续、计数一致；4 个“导入”SQL 已按原始字节导入，48 个“适配/人工合并”已核哈希暂存，204 个排除项未复制。
  - 敏感/第三方/种子边界：与第 5 节一致；未把所有者确认扩展到第三方或未跟踪课程材料。
- 任务 1.3 已启动首批 4 个 SQL 导入，账本见 [docs/upstream-import-ledger.md](../upstream-import-ledger.md)；48 项适配、登录/班级/讲义回归和真实 MySQL/Qdrant 门禁未完成，1.3 不勾选。
- 独立评审未执行；仅作为可选复核，不构成阻断。未把“未执行评审”写成“评审通过”。
- 本次原始日志：`tmp/acceptance-20261118/01-upstream-tests.log`、`02-upstream-verify.log`、`04-manifest-check.log`、`05-ledger.log`、`06-selected-52.log`。未提交、推送、发布、创建 PR 或发送外部消息。
- **索引更正（2026-11-18）：** 本节旧版曾引用不存在的 `03-git-archive.log`。实际证据是归档产物 `tmp/acceptance-20261118/git-archive-a798813-lf.zip`（3794154 字节，SHA-256 `5145d9c8...`）；本轮复跑的新命令日志为 `tmp/task13-20261118/03-git-archive-rerun.log`（exit 0）。不补造旧日志，也不把归档产物写成命令日志。
