# 上游课程平台固定版本审查（任务 1.2）

> **状态（2026-11-18，门槛修订后复核）：** 固定快照已在本轮重新校验：归档 SHA-256 `5145d9c8...`、清单文件 SHA-256 `5543f3c5...`、256/256 项路径/大小/SHA-256/blob OID 全部一致；本机课程仓库 commit `a798813fe06b0657b86e0ab84285adec2fdf2875` 的 tree 为 `627d2613f5de6bc038ca98837a0704226ff699c0`，`git archive`（`core.autocrlf=false`、`core.eol=lf`）导出的 ZIP 与固定归档 SHA-256 完全相同。快照回归 11/11（exit 0），路径改名、重复、`./` 别名、大小写别名、字节篡改、清单缺项/重复/改动反例均退出 1。任务 1.2 已按可复核证据勾选，**不再等待另一成员结论**；任务 1.3 已启动首批 4 个 SQL 导入，48 个适配项待合并，1.3 尚未验收。Go 1.26.11 本次复扫 0 个代码可达漏洞、exit 0；1.26.10 的 `GO-2026-6859` 失败保留为历史记录。详见 [Go 复验记录](reviews/go-toolchain-verification.md) 与 [1.3 导入账本](upstream-import-ledger.md)。
>
> 第 1–7 节保留上一轮静态结论并标注复核边界；第 8–12 节已用 2026-11-18 的实际命令与退出码更新，其中 8.2/8.3 是 1.26.10 阶段的历史记录，8.4 是当前 1.26.11 复验。附录 A 保留公开远端不可达的历史证据，附录 B 记录 ACL 阻断与 2026-11-18 完全权限解除。历史事实不被删除或改写，但历史通过不能替代本轮复跑。

## 1. 审查对象与方法

| 项目 | 内容 |
| --- | --- |
| 上游仓库 | `https://github.com/xugaopeng0/courseproject-smartteachingwebsite` |
| 设计指定提交 | `a798813fe06b0657b86e0ab84285adec2fdf2875` |
| Git tree | `627d2613f5de6bc038ca98837a0704226ff699c0` |
| 指定依据 | `openspec/changes/define-traceable-quiz-platform/design.md` D1 |
| 固定归档 | `.local/upstream/a798813/source.zip`（被 Git 忽略，仅本机保存） |
| 原始清单 | `.local/upstream/a798813/manifest.json`，256 个受版本控制文件，记录 path/mode/blob OID/size/SHA-256 |
| 本轮复核日期 | 2026-11-18（Asia/Shanghai；完全权限） |
| 复核范围 | 逐文件表 256 行、结论计数、授权/第三方/种子/敏感项、拟落点与链接；重算归档/清单/256 项字节；读取 Git commit/tree 并复现归档；执行路径/重复/别名/篡改反例；复验 Go 门禁 |
| 来源绑定 | **已补齐**：本机课程仓库 `git cat-file` 读取 commit/tree，`git ls-tree` 逐项比对，`git archive`（LF 配置）复现相同归档 SHA-256 |
| 未执行/失败 | 未运行上游业务代码；未复制 48 个适配文件，仅导入 4 个 SQL 并建立账本；1.3 业务适配与登录/班级/讲义回归未完成；未提交、推送、创建 PR 或发送外部消息。Go 1.26.11 本轮扫描通过；1.26.10 的 `GO-2026-6859` 失败保留为历史记录 |

上一轮方法（2026-11-04 只执行了文档静态复核；步骤 2、3 未复跑）。2026-11-18 本轮已重跑步骤 2、3，见第 2 节与第 9 节：

1. 以固定归档和清单为唯一输入，不使用公开 `main`、相邻工作目录或子模块替代。
2. 用 `scripts/verify-upstream-snapshot.py`（Python 3 标准库）重算归档 SHA-256、文件数、逐文件 SHA-256、大小与 Git blob OID，并与清单逐项比对。
3. 把归档解压到被忽略的 `tmp/upstream-a798813/` 做内容审查；扫描 UTF-8 文本中的凭证、个人资料、私有地址与长密钥模式；对 PNG 读取尺寸/文本块，对 PDF 读取元数据与首两页文本，对关键截图做目视抽查。
4. 按 design D1、AGENTS.md、项目规范与本仓库骨架逐文件给出“导入 / 1.3 适配/人工合并 / 排除”结论，并写明理由。
5. 证据不足、敏感或权利不清的文件一律排除；哈希一致不等于准许导入。

## 2. 固定来源与哈希复核

### 2.1 归档与清单

| 检查项 | 复核值 | 结果 |
| --- | --- | --- |
| 提交 | `a798813fe06b0657b86e0ab84285adec2fdf2875` | 与 design D1、清单、本机课程仓库 Git commit 对象一致（本轮独立读取） |
| tree | `627d2613f5de6bc038ca98837a0704226ff699c0` | 与 Git commit 对象、清单一致（本轮独立读取） |
| `file_count` | 256 | 清单数组 256、归档文件 256、唯一路径 256 |
| 归档 SHA-256 | `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697` | 本轮重算；`git archive` 复现相同值 |
| 清单文件 SHA-256 | `5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5` | 本轮重算；与 `archive_sha256` 分开 |
| 逐文件 SHA-256 | 256 个 | 本轮 256/256 一致 |
| 逐文件大小 | 256 个 | 本轮 256/256 一致 |
| Git blob OID | 256 个 | 本轮 256/256 一致；并与 commit tree 逐项一致 |
| 路径集合 | 256 个 | 本轮 256/256；无缺失、重复或大小写别名 |

2026-11-18 本轮执行记录（命令见下，exit 0）：

```text
archive.sha256            5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697
manifest.sha256           5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5
manifest.archive_sha256   5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697
commit                    a798813fe06b0657b86e0ab84285adec2fdf2875
tree                      627d2613f5de6bc038ca98837a0704226ff699c0
manifest.file_count       256
manifest.files            256
expect.files              256
git.commit.resolved       a798813fe06b0657b86e0ab84285adec2fdf2875
git.commit.tree           627d2613f5de6bc038ca98837a0704226ff699c0
git.tree.resolved         627d2613f5de6bc038ca98837a0704226ff699c0
git.files                 256
git.verified              256/256
archive.files             256
verified                  256/256
RESULT           PASS（归档、清单、数量、路径、逐文件大小、SHA-256、blob OID 均一致）
exit 0
```

完整命令：

```powershell
python scripts/verify-upstream-snapshot.py `
  --archive .local/upstream/a798813/source.zip `
  --manifest .local/upstream/a798813/manifest.json `
  --git-repo 'E:\projects\互联网开发课程项目' `
  --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 `
  --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 `
  --expect-files 256
```

历史说明：2026-11-04 的上一轮输出曾把清单内部字段 `archive_sha256` 误标为 `manifest.sha256`；本轮脚本已分别输出 `manifest.sha256`（清单文件自身）与 `manifest.archive_sha256`（清单声明值），因此上表两个值不再相同。上一轮未执行结果不再作为本轮证据；本轮实际值如上。

哈希口径：对**固定提交中受 Git 版本控制的原始文件字节**计算 SHA-256，小写十六进制；不规范化换行、不使用 Git blob SHA-1、不混入公开 `main` 的哈希。归档解压后保留原始字节。2026-11-18 在本机课程仓库直接执行默认 `git archive` 时，受本机 CRLF 转换影响得到不同的归档字节；改用 `-c core.autocrlf=false -c core.eol=lf` 后，`git archive` 输出与 `source.zip` 的 SHA-256 完全相同（`5145d9c8...`）。因此导出命令必须带该配置，不能用默认导出替代。

### 2.2 来源绑定（2026-11-18 已补齐）

本轮在本机课程仓库 `E:\projects\互联网开发课程项目` 执行只读 Git 对象查询，实际命令与结果：

```powershell
git -C 'E:\projects\互联网开发课程项目' rev-parse 'a798813fe06b0657b86e0ab84285adec2fdf2875^{commit}'
# a798813fe06b0657b86e0ab84285adec2fdf2875 ; exit 0

git -C 'E:\projects\互联网开发课程项目' cat-file -p a798813fe06b0657b86e0ab84285adec2fdf2875
# tree 627d2613f5de6bc038ca98837a0704226ff699c0
# parent dd04c3651e6ec1782d82bd61506b91cef723cb72
# author/committer xugaopeng <...> 1793148814 +0800
# docs(report): add captured-payload screenshots ... ; exit 0

git -C 'E:\projects\互联网开发课程项目' rev-parse 'a798813fe06b0657b86e0ab84285adec2fdf2875^{tree}'
# 627d2613f5de6bc038ca98837a0704226ff699c0 ; exit 0
```

`git ls-tree -r -z --full-tree` 返回 256 个 blob；脚本逐项比对 mode、type 与 blob OID，结果 `git.files 256`、`git.verified 256/256`。随后执行：

```powershell
git -C 'E:\projects\互联网开发课程项目' -c core.autocrlf=false -c core.eol=lf `
  archive --format=zip --output='E:\projects\互联网小组项目\tmp\upstream-source-binding\git-archive-a798813-lf.zip' `
  a798813fe06b0657b86e0ab84285adec2fdf2875
# exit 0；输出 3794154 字节，SHA-256 5145d9c8...，与 source.zip 相同

python scripts/verify-upstream-snapshot.py `
  --archive tmp/upstream-source-binding/git-archive-a798813-lf.zip `
  --manifest .local/upstream/a798813/manifest.json `
  --git-repo 'E:\projects\互联网开发课程项目' `
  --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 `
  --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 `
  --expect-files 256
# RESULT PASS ; exit 0
```

这组证据把“commit 对象 → tree → 256 个 blob → 导出 ZIP 字节 → 清单”串成一条可独立复跑的链；manifest 的 commit/tree 仍只是自报字段，但已不再是唯一依据。公开 `main`、相邻工作树或重新克隆的默认分支不能替代该固定提交；其他成员仍须获得同一归档并核对同一 SHA-256。

### 2.3 与公开远端历史的关系

2026-11-04 对公开远端的核验曾得到：远端只有 `main`（`dd04c365...`）、没有标签或 pull ref；精确 SHA fetch 返回 exit 128 `not our ref`；提交页、raw、codeload、compare 与 jsDelivr 均 404。该历史证据见附录 A。

2026-11-18 已在本机课程仓库读取到设计指定的 commit/tree，并用同一 commit 的 `git archive` 复现相同归档；本机快照的来源绑定不再是缺口。**公开远端不可达不否定本机固定快照；本机快照也不改变“其他成员必须获得同一归档并核对同一 SHA-256”的要求。** 不得用公开 `main`、任何相邻工作树或重新克隆的默认分支替代该快照。

## 3. 权利依据与范围

- 项目所有者在 2026-11-04 的对话中确认“是我拥有啊”，记录于 [upstream-authorization.md](upstream-authorization.md)。该确认覆盖项目所有者有权处分的自有代码和自有文档，用于本小组项目的基础平台复用、修改与公开交付。
- 本审查不据此给上游仓库新增 MIT、Apache-2.0 或其他通用开源许可证；不把所有者确认扩展到第三方内容。
- 第三方组件遵守各自 LICENSE/NOTICE。快照中唯一的项目内许可证文件位于 `backend/swaggerui/`（Apache-2.0，Copyright SmartBear Software Inc.），只覆盖 Swagger UI 第三方资源，不覆盖上游自有 Go/React 代码、文档、图片或种子材料。
- 公开可见不等于获准复制、修改或再发布。若未来需要导入第三方静态资源，必须保留 LICENSE/NOTICE 并单独评审。
- 种子材料、图片、截图、PDF 与其他资料逐项核查来源；凭证、私有配置、个人资料和运行数据继续排除。
- 本文件是**导入计划与裁定**，不是已经完成的导入；1.3 执行时才复制被列为“导入”或“1.3 适配/人工合并”的文件，并须再次核对本文件哈希。

## 4. 逐文件裁定汇总

| 结论 | 数量 | 含义 |
| --- | ---: | --- |
| 导入 | 4 | 1.3 可按原始字节复制到指定落点；本任务未复制 |
| 1.3 适配/人工合并 | 48 | 纳入 1.3，但必须按本仓库分层、契约、配置、端口或范围裁剪后合并；不得整体覆盖 |
| 排除 | 204 | 不进入本仓库；含上游规划/工具、第三方资源、运行证据、Python 测试栈、MCP 工具桥、课程材料与无独立许可资产 |
| **合计** | **256** | 与固定快照受控文件数一致 |

分组统计：

| 组 | 导入 | 1.3 适配/人工合并 | 排除 | 小计 |
| --- | ---: | ---: | ---: | ---: |
| `.agents/` | 0 | 0 | 7 | 7 |
| 根目录文件 | 0 | 2 | 5 | 7 |
| `apitest/` | 0 | 0 | 40 | 40 |
| `backend/` | 4 | 32 | 21 | 57 |
| `docs/` | 0 | 4 | 15 | 19 |
| `frontend/` | 0 | 9 | 3 | 12 |
| `mcp-server/` | 0 | 0 | 9 | 9 |
| `openspec/` | 0 | 0 | 91 | 91 |
| `scripts/` | 0 | 1 | 12 | 13 |
| `seeds/` | 0 | 0 | 1 | 1 |
| **合计** | **4** | **48** | **204** | **256** |

本轮静态计数复核：用 `grep` 对第 5 节表格结论列分别匹配 `**导入**`、`**1.3 适配/人工合并**`、`**排除**`，得到 4、48、204 条；编号 1–256 连续，分组小计相加为 256。该计数只证明文档内部一致，不等于归档字节或哈希已重算，也不等于每个裁定都有充分的外部证据。

裁定原则：

- 上游 `backend/` 是扁平 `package main`，不能把单个 `.go` 文件原样放进本仓库 `internal/` 包；因此除 4 个 SQL 文件外，后端源码全部标为“1.3 适配/人工合并”。
- 上游前端是单文件 `main.tsx`，包含登录/班级/讲义/问答/工具等全部页面；必须按本仓库 `features/` 拆分并移除工具桥、出题入口，不能整体覆盖。
- `200` 余个排除项中，最多的是上游 OpenSpec 规划/归档（91）和 Python `apitest`（40）；它们不是平台基础源码，且会与本仓库规约/工具链冲突。
- MCP 工具桥（`mcp-server/` 及后端 `tool_*`、`orchestrate.go`、`jsonschema.go`、`004_tool_bridge.sql` 等）不在 1.3 平台基础范围；合并问答/提示词代码时须裁剪对工具桥的调用。
- 运行截图、浏览器请求、抓包面板、课程验证 PDF、课程材料测试脚本、第三方 Swagger UI 与无独立许可图标一律排除；不得以“已在公开仓库出现”推定可公开。

## 5. 逐文件清单（256 项）

说明：

- “字节”是归档中该文件的未压缩大小；“SHA-256”是对原始字节的计算值。
- “拟落点”是 1.3 的计划，不是本任务已创建的文件；“不落点”表示不进入本仓库。
- “权利依据”区分所有者确认的自有代码/文档、第三方 Apache-2.0 与上游运行证据。
- “敏感/第三方核查”记录文本扫描、截图/PDF 元数据与目视抽查结果；未做 OCR 的二进制文件按不可信处理。
- 结论以加粗标出；任何“导入”都不表示本任务已复制。

### A. 上游工具配置 `.agents/`（7）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 1 | `.agents/skills/.openspec-target` | 6 | `243b0dc9b847e66c440dca985e10fe0ce9e29c379b018ddd5747ba8948f84cc8` | 上游 OpenSpec 目标标记 | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置；与本仓库技能目录冲突 |
| 2 | `.agents/skills/openspec-apply-change/SKILL.md` | 10930 | `c50b84cb0016367fbbb38c9df943127cc8823fca6507926535f3c6d8061487f0` | 上游 OpenSpec 技能：openspec-apply-change | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置与本仓库技能/流程冲突；不导入 |
| 3 | `.agents/skills/openspec-archive-change/SKILL.md` | 14910 | `a6fdb8a1dee75270e8948228e70524de1a95f7c54acc7e3921f725b3ab696614` | 上游 OpenSpec 技能：openspec-archive-change | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置与本仓库技能/流程冲突；不导入 |
| 4 | `.agents/skills/openspec-explore/SKILL.md` | 23139 | `125d99cc4c4b4e78c5b1e7af689d41d01164b853d7372aa57e3697945e9a8011` | 上游 OpenSpec 技能：openspec-explore | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置与本仓库技能/流程冲突；不导入 |
| 5 | `.agents/skills/openspec-propose/SKILL.md` | 16312 | `58d0180986389fc8a2b679a82eac2468ec9e0c67fd93e391e3f6fb15dd6c9cd7` | 上游 OpenSpec 技能：openspec-propose | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置与本仓库技能/流程冲突；不导入 |
| 6 | `.agents/skills/openspec-sync-specs/SKILL.md` | 15826 | `5e6e70f71768b0c87c1ec1f7413a4709a93bef4f4a3a72fab9775d955ed739e8` | 上游 OpenSpec 技能：openspec-sync-specs | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置与本仓库技能/流程冲突；不导入 |
| 7 | `.agents/skills/openspec-update-change/SKILL.md` | 9616 | `84b260185af2bd77d9c33c88e2bcb1ba88b786ff260226f7999711c7dfa1f36f` | 上游 OpenSpec 技能：openspec-update-change | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游工具配置与本仓库技能/流程冲突；不导入 |

### B1. 根目录文件（配置与文档，4 项）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 8 | `.env.example` | 1578 | `19487258093c5f23eb83acd6abdca510a4ff9066835e4bca9264caf7f6266517` | 上游环境变量模板 | .env.example（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 密钥/口令字段为空；未发现真实凭证 | **1.3 适配/人工合并** | 保留本仓库服务/端口/镜像变量；只合并基础 DB/管理员/网关占位，不导入 MCP/工具项 |
| 9 | `.gitignore` | 436 | `52b2936ab0deda75cbf24dc155d67b2e28c370bc2f84a2b6610cd4713d350843` | 上游 Git 忽略规则 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 .gitignore 为权威；避免覆盖或放宽忽略 |
| 10 | `AGENTS.md` | 2828 | `30e0c1eed86698e46cc71d45e59ec7ca3242902cc61b86ac2584d21dc5007ce7` | 上游常驻规则 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 与本仓库 AGENTS.md 冲突；不复制另一套规则 |
| 11 | `README.md` | 17318 | `13988a8d3a87bc2a58a754a84a1ad354921a53a34fcadff4d4832cb53a2db6d9` | 上游运行、架构与工具说明 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 README 为权威；上游端口/拓扑/MCP 说明不适用 |

### C. 上游 Python 接口测试 `apitest/`（40）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 12 | `apitest/README.md` | 5416 | `67c5beaf6427a1f57691acda7270f455f3e4c1c44087be1c2721713422dba172` | Python 接口测试说明 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | Python 测试栈与上游 API 耦合；1.3 不采用 |
| 13 | `apitest/cases/api/auth/login/POST.py` | 1626 | `febe54f6f5dff24c15b54527a569bd3b014bddef1bca86d0ad8e5a117318a322` | 接口用例：POST /api/auth/login | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 14 | `apitest/cases/api/auth/token/POST.py` | 2367 | `df902693a9caecb5418b9a626236d4369ad110c045f7f02cc3d7a65c950779d8` | 接口用例：POST /api/auth/token | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 15 | `apitest/cases/api/classes/{id}/apps/GET.py` | 753 | `ed85f5bb09163c5af8cf7cf2498af67781b90dc73d648c170f7548ddb2b2477d` | 接口用例：GET /api/classes/{id}/apps | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 16 | `apitest/cases/api/classes/{id}/apps/case.json` | 86 | `69ca6389892cda279e02b34a0fe1dc1edb71e6cd5224e9c2c4b40aabe4150a9f` | 接口用例元数据：/api/classes/{id}/apps | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 17 | `apitest/cases/api/classes/{id}/knowledge/search/POST.py` | 4059 | `de4f622b2262982df0522fdf33a61fb172ca9a289433bc8264018a3f3a729767` | 接口用例：POST /api/classes/{id}/knowledge/search | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 18 | `apitest/cases/api/classes/{id}/knowledge/search/case.json` | 89 | `f206824148ade7eeb81f443512f0b7f0ef788fe2166a596a64b2bc0c521b7e48` | 接口用例元数据：/api/classes/{id}/knowledge/search | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 19 | `apitest/cases/api/classes/{id}/prompts/GET.py` | 1593 | `cc35cf510a57ea923ae2e80a63dff15f3531fd78cdaba366e18b5618d2b313d8` | 接口用例：GET /api/classes/{id}/prompts | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 20 | `apitest/cases/api/classes/{id}/prompts/PUT.py` | 4260 | `91f5306fdff6c338a31313c45c1c997c8b54063b34fe6c38aba9368b722ee896` | 接口用例：PUT /api/classes/{id}/prompts | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 21 | `apitest/cases/api/classes/{id}/prompts/case.json` | 86 | `31ab55b2518e6e60e65716b7993faa69dae7169ee695c4232e2e9ecd80199219` | 接口用例元数据：/api/classes/{id}/prompts | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 22 | `apitest/cases/api/classes/{id}/sessions/POST.py` | 1795 | `bbb7110a41253362b9dd6e009d2e8122db21e529c6e9e02ceedf74af45b97c79` | 接口用例：POST /api/classes/{id}/sessions | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 23 | `apitest/cases/api/classes/{id}/sessions/case.json` | 86 | `aaad54d186d6125ef6ddbbee7e3646f20bc28500de89f0d10619bef166cb07b1` | 接口用例元数据：/api/classes/{id}/sessions | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 24 | `apitest/cases/api/classes/{id}/sessions/{sid}/messages/POST.py` | 5221 | `8b1bb521b33bb923bf1477d81c3a1181916f78b46fef70b67e9f8317a59f7425` | 接口用例：POST /api/classes/{id}/sessions/{sid}/messages | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 25 | `apitest/cases/api/classes/{id}/sessions/{sid}/messages/case.json` | 122 | `e9ff31d8e7b470a1f261ceacf7e1cd9bd90fc445e54d942895d742d7a6123b8d` | 接口用例元数据：/api/classes/{id}/sessions/{sid}/messages | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 26 | `apitest/cases/api/classes/{id}/skills/import/POST.py` | 2348 | `bb1ee57aaeffc4f37ac7d48ae4a78cd6dcd051a234bf60248e270ac73559a552` | 接口用例：POST /api/classes/{id}/skills/import | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 27 | `apitest/cases/api/classes/{id}/skills/import/case.json` | 86 | `7cd3df87facc19242d826f28388247d712c1f1e4c9c926a4e4fff36ac6e0caee` | 接口用例元数据：/api/classes/{id}/skills/import | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 28 | `apitest/cases/api/health/GET.py` | 604 | `e3d0c6abe13c62006afe03b7fded0852767e5962c3bff6d616a8f791ca338483` | 接口用例：GET /api/health | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 29 | `apitest/cases/api/tool-calls/GET.py` | 1714 | `3ce49e71cc15f470b1a453f02bee80847be93e0006f4bf95a16a9f5f4b5fb1db` | 接口用例：GET /api/tool-calls | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 30 | `apitest/cases/api/tool-calls/case.json` | 18 | `f95ee7abc44d31665957e838b979c12b557a42acc43a9498780332c4f8f4a9a5` | 接口用例元数据：/api/tool-calls | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 31 | `apitest/cases/api/tool-flow/POST.py` | 4121 | `3c4c7e34d9902e91003b66ee0f510ec14e297be54621094654d5e9a701694139` | 接口用例：POST /api/tool-flow | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 32 | `apitest/cases/api/tool-flow/case.json` | 72 | `7b7fa23fb1d4752dac65dfd6b7d86480e818b31d19b3aa01f14f5a3043ca98aa` | 接口用例元数据：/api/tool-flow | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 33 | `apitest/cases/api/tool-servers/GET.py` | 1515 | `8d07c1aa0476840caf4d8352d09ec5f3b26b52006c5e0a9f597d6b5cd41b639e` | 接口用例：GET /api/tool-servers | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 34 | `apitest/cases/api/tool-servers/POST.py` | 2576 | `b6bfffebd27ff24142a5691b22a5becc4df6e46b80a27784c48222497958a223` | 接口用例：POST /api/tool-servers | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 35 | `apitest/cases/api/tool-servers/case.json` | 18 | `c57f905022032dbf384debea09aebc276608c23ad81000c61f6f66e331d8e1e2` | 接口用例元数据：/api/tool-servers | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 36 | `apitest/cases/api/tool-servers/{id}/DELETE.py` | 1084 | `42da662371902f2a51f208727c4ea5539c2664a9f6609f203af5d151dcaa2506` | 接口用例：DELETE /api/tool-servers/{id} | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 37 | `apitest/cases/api/tool-servers/{id}/case.json` | 98 | `e1f39c2c9d3d7d7f2f87b6408647544bb048ae6f3fbfc5f8616fbb95ac3be01d` | 接口用例元数据：/api/tool-servers/{id} | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 38 | `apitest/cases/api/tool-servers/{id}/connect/POST.py` | 2459 | `ce9a72f1d7d5b1c3b36a06334d2b8819eaafeaaaf47b19ce1a2633428ef2fa10` | 接口用例：POST /api/tool-servers/{id}/connect | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 39 | `apitest/cases/api/tool-servers/{id}/connect/case.json` | 98 | `8bd82d8dfffa9cfc48ae90c0476822e612d1823c3633f4627fd7974d22643aa8` | 接口用例元数据：/api/tool-servers/{id}/connect | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 40 | `apitest/cases/api/tool-servers/{id}/disconnect/POST.py` | 1211 | `8cfc9f2600b7f9d6fc0805f3ef97552d27d24367df5e65f5cbd10b31b892cf67` | 接口用例：POST /api/tool-servers/{id}/disconnect | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 针对上游 API 与工具桥；1.3 不采用 Python 用例 |
| 41 | `apitest/cases/api/tool-servers/{id}/disconnect/case.json` | 98 | `3ed8d7d01afbaacb00655204b61efe4033abb249231e4453eda08405bca9fbe2` | 接口用例元数据：/api/tool-servers/{id}/disconnect | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 42 | `apitest/lib/__init__.py` | 488 | `1c82ac7c185a324bbd7dc5ebbc2e1f8f4ab60cf8b1de8d96775a00386bae72a8` | Python 测试库包标记 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 43 | `apitest/lib/client.py` | 5487 | `c8fcb3a02d2706025e21f6faae912c37bf8431c0b8c535e87d813d04da8590b7` | HTTP/SSE 测试客户端 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 44 | `apitest/lib/db.py` | 10037 | `4a0c297258bfa2356df7199eef284aa5458d839db1d5f64dc0a3daf4c202cc3c` | MySQL 测试库访问 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 45 | `apitest/lib/fixtures.py` | 8175 | `c0c0bb6dcb3b50dff84ce40ed1ac990e542ee3c89e6507550a1e94af1e24de96` | 测试班级/用户/讲义夹具 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 46 | `apitest/lib/report.py` | 4565 | `c9ef5cccef38c4e545cb40662cd7919f0345f15bcf2ac1fbb597cc0df5dd00a3` | 测试报告生成 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 47 | `apitest/lib/runner.py` | 7626 | `4397097e4105c8c389ee25060c445797c6c459e9b3e5faffb80e9f4943b19400` | 用例编排与上下文 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 48 | `apitest/lib/single.py` | 1383 | `d24a1a3442975e58d14624fb92885846bfdd2bfbffc78c23373a283839273522` | 单用例执行 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 1.3 不采用 Python 测试栈；运行时读取环境凭证，无硬编码真实凭证 |
| 49 | `apitest/requirements.txt` | 115 | `83f24ba62dcf19fdfc63302140bd383b2746bb718e1b65f03ee1d53d8c4aa6cc` | Python 测试依赖 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 不引入 Python 测试栈；依赖不锁定到本仓库 |
| 50 | `apitest/run_all.py` | 7678 | `ff2b1df7cd43874b9b890c6efde84f9a23a610a6d4998dcb45cccf448043a30a` | Python 接口测试全量入口 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |
| 51 | `apitest/selfcheck.py` | 7172 | `03a0670fcdec80b0301bb24d971852949d3372d0c635d567e3f4008a5861b155` | Python 接口测试环境自检 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入 |

### D. 后端 `backend/`（57）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 52 | `backend/.dockerignore` | 24 | `3b772fdcdeaf7a22aaa3f8db1755389b04464e492cf95a8c343a890ad58a0487` | 后端构建上下文忽略规则 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库构建上下文以根 .dockerignore 与 Dockerfile 为准 |
| 53 | `backend/Dockerfile` | 545 | `43de8969283df07e1bdec3d3eb3ab53e964b78f728dad3c8fc41a4b249156a11` | 上游后端独立镜像构建 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 Dockerfile 为唯一构建入口，避免双构建路径 |
| 54 | `backend/answer.go` | 9709 | `bc348f793e785ef26463d0796e9142277248e547d0081b33bef68357f24ba1e9` | 单次问答：检索、提示组装、引用与降级 | backend/internal/application/qa/answer.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 需适配本仓库分层、配置与错误码；不可原样放入 internal 包 |
| 55 | `backend/answer_test.go` | 16882 | `ebf415f5e9a5af249f35e226bb9fe03cf8cae0e9244348457d24e6ffed273926` | 单次问答规则与引用测试 | backend/internal/application/qa/answer_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 answer.go 合并；依赖真实网关的用例需替身或跳过 |
| 56 | `backend/apidoc.go` | 3459 | `9d7bb01cb6079db9c104bbc4bd1534d3419a9d0915516c835eb7d184a45f091c` | OpenAPI 契约与 Swagger UI 资源服务 | backend/internal/transport/httpapi/apidoc.go（改写） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 上游嵌入 swaggerui 第三方资源；本仓库改为嵌入自有 docs/openapi.json，移除 Swagger UI |
| 57 | `backend/apps.go` | 3245 | `407c2864566df9e22e74c75389d7396161c161e4239552f7a9c68ac241c09f8b` | 内置 AI 应用预设与模板渲染 | backend/internal/application/qa/apps.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留 renderTemplate 与问答预设；移除 quiz/出题预设，避免把出题能力带入 1.3 |
| 58 | `backend/apps_test.go` | 5171 | `51dfe45294ea4b3cee73f987ec223de7e2ede607b82fcb8e95d801ad7c790d5e` | 应用预设与模板渲染测试 | backend/internal/application/qa/apps_test.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 apps.go 裁剪；删除 quiz 预设断言 |
| 59 | `backend/auth.go` | 4984 | `d1549a7485033249ec73b6f08aa61fda93c072192384af6d7792e954eac0120d` | 注册/登录、会话、Bearer 令牌与限流 | backend/internal/application/auth + transport（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 认证是平台基础；需接入本仓库配置、日志与错误码，不直接覆盖骨架 |
| 60 | `backend/chat.go` | 15414 | `3f11ed5e2ec4abe8fb09c1343649227ba7ed07fbab403b1419c9b5846b0e2f43` | 解题助手会话与 SSE 流式回答 | backend/internal/application/qa/chat.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留会话/SSE；裁剪对 orchestrate/tool_* 的调用，工具桥不在 1.3 范围 |
| 61 | `backend/chat_test.go` | 19205 | `dea796eeb25531485a71314d914afa96eb5a96ba286a8acb058e14b5e3494fc4` | 会话、SSE、取消与持久化测试 | backend/internal/application/qa/chat_test.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 chat.go 裁剪工具编排用例 |
| 62 | `backend/chunk.go` | 9271 | `e849a0b170f8417b6c5b1deb95f379487c76ae0f25a920233cd69b86f204ccbc` | 提取文本切片、字符区间与策略 | backend/internal/application/knowledge/chunk.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 切片协议需与本仓库 Unicode 码点/定位规则对齐 |
| 63 | `backend/classes.go` | 8909 | `b8e3451f6c0c9e0e80d2b8db70cefef8f8e203ef077709440e9fff6f2ba8c640` | 班级、成员、邀请码与归档 | backend/internal/application/classes + transport（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 班级是平台基础；需接入本仓库鉴权与契约 |
| 64 | `backend/cmd/gateway-stub/main.go` | 9160 | `71b83121bd84a322e4af24836b052e423d96b1c1e2442ccbb31fdc29c0c9b9ec` | 本地课程网关替身 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 开发替身不是平台基础；1.3 不引入第二个 main 包 |
| 65 | `backend/db_test.go` | 31791 | `70d04c4871cc3a5f9fbd4fa0a76108f33449c6416a1d0d9b6fed0887b8091a9b` | 真实 MySQL/Qdrant 测试夹具 | backend/internal/.../db_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 测试夹具可复用；需适配本仓库测试库与隔离前缀 |
| 66 | `backend/gateway.go` | 14500 | `a6b1fcb6c3ea311959f903dd0ba32eada84bfc36b3729234bf431adfc98235bd` | 课程网关嵌入/对话/流式客户端 | backend/internal/platform/gateway/gateway.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 网关客户端保留；需适配本仓库配置、超时与出站白名单 |
| 67 | `backend/gateway_stream_test.go` | 5644 | `c84731a9bfda3a0bdbaa946ed8876e20d822564cf935c4b4fc2a1713d32ddadb` | 网关流式与错误测试 | backend/internal/platform/gateway/gateway_stream_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 gateway.go 合并；网关替身数据不含真实密钥 |
| 68 | `backend/go.mod` | 170 | `08056f7c894db633978bbc2395b6fd8dfed5931fa096163f88de00121233c206` | 上游 Go 模块与依赖清单 | backend/go.mod（合并依赖） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 仅作为依赖输入；最终 module/toolchain/require 以本仓库为准，不覆盖 |
| 69 | `backend/go.sum` | 505 | `80eff4e0a002f639c726554dda30a2e0fcf8fe7e4df38c7e6c343b0637de7b2e` | 上游 Go 依赖校验和 | backend/go.sum（合并依赖） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 与 go.mod 同步合并；不直接覆盖本仓库校验和 |
| 70 | `backend/handouts.go` | 8439 | `f56e8262a064d189a6436475f945176680463aca42f9230e4ba8be241d911f19` | 讲义上传、下载、删除与权限 | backend/internal/application/handouts + transport（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 讲义是平台基础；需适配附件逐资源授权与文件存储 |
| 71 | `backend/handouts_test.go` | 2567 | `8d1191bf8e52acf3443f5acc89f7e33a7a665f0564947f0afc3b110ce3c40c43` | 讲义权限、文件与删除测试 | backend/internal/application/handouts/handouts_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 handouts.go 合并；测试文件使用临时目录 |
| 72 | `backend/jsonschema.go` | 4352 | `a6e3f964f6b9fa7a17a217fa59deb56516c4edddebdfbcef9d1354a5b1a8b036` | MCP 工具参数 JSON Schema 校验 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 仅服务于工具桥；工具桥不在 1.3 范围 |
| 73 | `backend/knowledge.go` | 25048 | `d812812f9b51a5cc94bf2d075c0db0163bf29c2d9e590367112fb357d9936de3` | 讲义解析、索引、检索与代次 | backend/internal/application/knowledge/knowledge.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 知识库是平台基础；需适配 MySQL/Qdrant 与来源代次规则 |
| 74 | `backend/main.go` | 17161 | `4d9674b43d83b6b85f2bc49119d3abe80b33efaffc78a52300ecac4b21ca8686` | 进程装配、配置、路由、健康与优雅退出 | backend/cmd/api/main.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 本仓库已有入口；必须人工合并配置、日志、健康与路由，不能覆盖 |
| 75 | `backend/main_test.go` | 2385 | `24a3b964e00623eb447ac03039b98f6cdcdd311c8aaae75f16e7178733036cbb` | 配置、健康与入口测试 | backend/cmd/api/main_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；含私有地址 192.168.1.20，不是真实凭证但会暴露网络信息 | **1.3 适配/人工合并** | 随 main.go 合并；1.3 必须把 192.168.1.20 替换为 TEST-NET-1（192.0.2.20），并复核无其他真实网络信息 |
| 76 | `backend/migrations/001_knowledge.sql` | 6258 | `0d0d2ec2fd8e2bcf88b838c2e719bb0d9a6376cd52fa2be34bd844e26e6e691a` | 知识库表、代次与全文索引迁移 | backend/migrations/001_knowledge.sql | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **导入** | 新增表且不改已应用迁移；本仓库尚无迁移编号冲突，可原字节导入 |
| 77 | `backend/migrations/002_chunk_note.sql` | 346 | `1545713361ac8cbf4bcf4ef71b1fe51f06c62754c84a1f3b2bcc3f31a2cbc815` | 切片策略与备注列迁移 | backend/migrations/002_chunk_note.sql | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **导入** | 追加列迁移，依赖 001；可原字节导入 |
| 78 | `backend/migrations/003_prompt_skills_and_sessions.sql` | 3439 | `1830ec3ab711e2cc72fb20018b600c8a8940832cc7e8a53e6a0b6039628f9a2b` | 提示词、技能与会话表迁移 | backend/migrations/003_prompt_skills_and_sessions.sql | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **导入** | 追加表迁移；保留 003 编号，后续本仓库迁移从 005 起 |
| 79 | `backend/migrations/004_tool_bridge.sql` | 2476 | `42b9556ffaa54d1605736c358df6ab139a61ec949fbfe275265b484448981ba2` | MCP 工具表与 prompts.tools 列迁移 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具桥不在 1.3 范围；导入会使 prompts 依赖未导入的工具列 |
| 80 | `backend/openapi.json` | 88941 | `bb36a29b5e0b3cc646c9a94bcb7556818962db0f3303d669897fa634f3040449` | OpenAPI 生成副本 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 机器契约以本仓库 docs/openapi.json 为唯一来源；避免双副本漂移 |
| 81 | `backend/openapi_test.go` | 7136 | `151459f195f85a5b8775332f6fb57361d643f53cb301f75546a8ce94870f9173` | 契约/路由双向一致性测试 | backend/internal/transport/httpapi/openapi_test.go（改写） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 测试思路可复用；需改写为本仓库路由与本仓库契约，不能直接运行 |
| 82 | `backend/orchestrate.go` | 11057 | `8e2ff52ee531fd12f8d7f609017a0c075d7ab7cced7569702f05b302d486689f` | MCP 工具调用编排 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具桥不在 1.3 范围；chat.go 合并时裁剪其调用 |
| 83 | `backend/prompt_api.go` | 12762 | `6ae859c473556ab73177cd2acbe34aec42ce917e858f1d42e1bb52d0c780922d` | 提示词/技能管理接口 | backend/internal/application/prompts/prompt_api.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留提示词/技能管理；移除 tools 列与 normalizeSkillTools 依赖 |
| 84 | `backend/prompt_api_test.go` | 12961 | `1b17b3f9d1264a4ae0efcbe0bd89aa6480d42da1653fa756694a7f79f07df452` | 提示词/技能接口测试 | backend/internal/application/prompts/prompt_api_test.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 prompt_api.go 裁剪工具引用用例 |
| 85 | `backend/prompts.go` | 8416 | `33f5df729327e564b362d6be273ab8a7e7b8ebe2a938e9304bfd0abd9a7c8fa7` | 平台/班级提示词与技能读取 | backend/internal/application/prompts/prompts.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留提示词/技能合并逻辑；移除 tools 列读取 |
| 86 | `backend/prompts_test.go` | 8888 | `896736a6b451b6504b644128b74740443f9310b3a85a4f58eb5cbc757e7d66f9` | 提示词/技能读取测试 | backend/internal/application/prompts/prompts_test.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 prompts.go 裁剪工具引用断言 |
| 87 | `backend/qdrant.go` | 6711 | `652c361388bec2cd6fd2ee892323599964baaac8a0f423006211c4981770251f` | Qdrant 集合、写入与检索 | backend/internal/platform/qdrant/qdrant.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 需适配本仓库内网地址、集合命名与回表校验 |
| 88 | `backend/routes.go` | 4352 | `6fc09fe32335298f6eddf3f13391833dd1b6b4f085a90a61229cc5953d9ad672` | 路由表与鉴权包装 | backend/internal/transport/httpapi/routes.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 本仓库已有路由与契约；必须逐路由合并并删除工具桥路由 |
| 89 | `backend/schema.sql` | 2853 | `dc4e5a4a802d91aaf56900320e5e8e1523bed2fa946231d966c8bed8daa42e77` | 用户/会话/班级/成员/讲义基础表 | backend/migrations/000_base.sql | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **导入** | 基础表结构可直接作为 000 基线；不修改已应用迁移 |
| 90 | `backend/seeds.go` | 5383 | `a8ae26439ea2182afcf3ebc282bf68c8e213a982b31603e467903dc53edd77bc` | 种子材料幂等导入 | backend/internal/application/seeds/seeds.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留导入机制但默认关闭；1.3 只允许合成/已授权材料，不导入课程材料 |
| 91 | `backend/skill_import.go` | 5103 | `bab238b8e3e5498ee679770031f89c3a2a84ae1e16dc1aea2667047b09ae6e8c` | 技能 .md/.json 导入 | backend/internal/application/prompts/skill_import.go（裁剪） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留文件解析与校验；移除工具引用解析 |
| 92 | `backend/swaggerui/LICENSE` | 11358 | `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30` | Swagger UI 第三方许可证 | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方分发物；仅确需自托管 Swagger UI 时单独导入并保留许可证 |
| 93 | `backend/swaggerui/NOTICE` | 55 | `0d20d1adef18aee3f40dd258172155521ce702ac445cb5f7b7d60ed32dad2fb2` | Swagger UI 第三方 NOTICE | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方分发物；基础导入不需要 |
| 94 | `backend/swaggerui/favicon-16x16.png` | 665 | `af24ad604dd7b3bcda8f975ab973075f4a2f70a4087944a12f8ef8b63a3e07c2` | Swagger UI 图标 | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方静态资源；基础导入不需要 |
| 95 | `backend/swaggerui/favicon-32x32.png` | 628 | `3ed612f41e050ca5e7000cad6f1cbe7e7da39f65fca99c02e99e6591056e5837` | Swagger UI 图标 | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方静态资源；基础导入不需要 |
| 96 | `backend/swaggerui/swagger-ui-bundle.js` | 1587262 | `6b3bfcaff3fc82c0e6992ca4b370c4f22970dec35fff60d229302b3ee7688715` | Swagger UI 打包脚本 | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方大体积静态资源；基础导入不需要 |
| 97 | `backend/swaggerui/swagger-ui-standalone-preset.js` | 267767 | `5243d492e14505e0cab87ac8b0195d0e615943e651743b2b698450a46eb470be` | Swagger UI 独立预设脚本 | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方大体积静态资源；基础导入不需要 |
| 98 | `backend/swaggerui/swagger-ui.css` | 186154 | `1ac324f7dcd27e4b9386b4bd6421271ec147e922a22c05ba24b11515e9aa6321` | Swagger UI 样式 | 不落点 | 第三方 Apache-2.0（backend/swaggerui/LICENSE、NOTICE，Copyright SmartBear Software Inc.） | 第三方 Swagger UI 资源；Apache-2.0 + NOTICE；基础导入不需要 | **排除** | 第三方静态资源；基础导入不需要 |
| 99 | `backend/token_test.go` | 9165 | `96e7f1b00ba7dcd058ad597bfa2a665dd964ed06fdefec47ed3edcffa63ac8f2` | Bearer 令牌生命周期测试 | backend/internal/application/auth/token_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 auth.go 合并；覆盖签发/过期/撤销/同源边界 |
| 100 | `backend/tool_api.go` | 11054 | `17424931bec566d7e5e9b230358758ebea3e5f3167463c0dac32406b7534a2ad` | MCP 工具服务器登记/连接/调用记录接口 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具桥不在 1.3 范围；不新增未规划业务入口 |
| 101 | `backend/tool_client.go` | 10926 | `f1bc6727c84ccf68d266067bab17c6a792ff4780f0d8e1a59f22a071b462a248` | MCP JSON-RPC 客户端与令牌加密 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具桥不在 1.3 范围；令牌加密逻辑不导入 |
| 102 | `backend/tool_extra_test.go` | 6804 | `c7672e616dad11baed53f418d67f889eed8d7e2b763d5512f4d4050d541ad634` | 工具桥边界测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 随工具桥一起排除 |
| 103 | `backend/tool_handlers.go` | 448 | `e3812936e918f435b3a06d714fccf92fbf8ab741a918d45d5e6845f2dc5fb36b` | 工具服务器 HTTP handler 包装 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 随工具桥一起排除 |
| 104 | `backend/tool_orchestration_test.go` | 11814 | `d220cfc59d46df78b3f03a9dcdf8dc39603f35b4bd43903ca8fc17c874df83f4` | 工具编排测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 随工具桥一起排除 |
| 105 | `backend/tool_registry_test.go` | 14580 | `fee0427aca13ac515c6da4737eb2b7a83bf386a9c90e07118da0dff006a61830` | 工具注册表测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 随工具桥一起排除 |
| 106 | `backend/tool_skill.go` | 5983 | `ec0d5d3f1f0e12cc464a83c2c108ecddf246c6ec5c8d0bf557e82b7ffc87336c` | 技能工具引用解析/校验 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 随工具桥一起排除；提示词/技能合并时裁剪引用 |
| 107 | `backend/worker.go` | 20288 | `a2b5671453dd165583d98ba1d2a33f642d1d377cdf85d52e78fdd5d6c263d611` | 知识库索引任务 worker（租约/重试） | backend/internal/worker/worker.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 需适配本仓库租约、幂等与优雅停机；不直接覆盖 |
| 108 | `backend/worker_test.go` | 17979 | `c9a7676063db8aa1dc5658f7ad76b396f7e568694bbe7c6b4e6b3ca8d3e98b52` | worker 租约、恢复与重试测试 | backend/internal/worker/worker_test.go（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随 worker.go 合并；真实 MySQL 用例按环境启用 |

### B2. 根目录文件（容器编排，1 项）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 109 | `compose.yaml` | 5441 | `e74a602159cbc54a48c20a0b4c53157b1f5f3e40ca7a154d368ee0dc47424325` | 上游五服务 Compose（MySQL/Qdrant/api/worker/web/MCP） | compose.yaml（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 合并 db/qdrant/api/worker 基础服务与本仓库 web；移除 mcp-demo、上游端口与旧镜像标签 |

### E. 文档与运行证据 `docs/`（19）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 110 | `docs/api.md` | 15626 | `c079d86686bae5586609607a80ecfb998aa837ab173dd61f237233e799185b74` | 上游 HTTP 接口说明 | docs/api-contract.md（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 作为契约参考；本仓库 docs/api-contract.md 与 openapi.json 为权威，不复制旧错误码 |
| 111 | `docs/architecture.md` | 5240 | `c69e9618731cea895f2c4a141ee524354e0af85455ace8fe63b19bdd9ea307f9` | 上游架构与模块说明 | docs/architecture.md（新建并合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 只合并与本仓库分层一致的部分；不引入上游工具桥架构 |
| 112 | `docs/knowledge-base.md` | 18625 | `7c9dd82ac080f32d19383f7d11278e460e2a7e27ab441001815da68014990ebf` | 知识库设计、索引与运维说明 | docs/knowledge-base.md（新建并合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留 MySQL/Qdrant/切片事实；更新为本仓库命令与端口 |
| 113 | `docs/openapi.json` | 88941 | `bb36a29b5e0b3cc646c9a94bcb7556818962db0f3303d669897fa634f3040449` | 上游 OpenAPI 3.1 契约 | docs/openapi.json（合并路径与 Schema） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 本仓库契约是唯一来源；只合并基础认证/班级/讲义/知识库路径，移除工具桥 |
| 114 | `docs/reports/evidence/01-quiz-app.png` | 118887 | `3d00e1f8a4e4561e9d74610cbfc59be4bb1a24b97b069283afea49e336a18ff2` | 运行证据截图：01-quiz-app.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 115 | `docs/reports/evidence/02-settings-tools-skills.png` | 97405 | `02df6c52ac1b9d49b6d87328b89a9738364e217077fc7a69548bc87108ae2a93` | 运行证据截图：02-settings-tools-skills.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 116 | `docs/reports/evidence/03-chat-tool-step.png` | 73063 | `6aef4c8da0748c86ed20713595304d89923af45197be1b9a824d10cfba8dcf0e` | 运行证据截图：03-chat-tool-step.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 117 | `docs/reports/evidence/04-tool-calls.png` | 72037 | `1ab97a3214e5c509752f79e72836fedadbedef3e4fc48ce759a79306d08c922d` | 运行证据截图：04-tool-calls.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 118 | `docs/reports/evidence/05-browser-requests.png` | 128818 | `da923130828c9a02ac7fc7bb14f9a065efe8926189e25f830a43627692f77ffd` | 运行证据截图：05-browser-requests.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 119 | `docs/reports/evidence/06-terminal-logs.png` | 107602 | `049ca843b173a904081d68baf704d18567d893a9f9b79aaecbacdc70a286bd8c` | 运行证据截图：06-terminal-logs.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 120 | `docs/reports/evidence/07-capture-request.png` | 255059 | `057aff7a15fe6ad953c0375d0a8f92386efc6329d488358044d8eaeabc8f2951` | 运行证据截图：07-capture-request.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 121 | `docs/reports/evidence/08-capture-response.png` | 51731 | `c1469b80506164c1e8aba1298d71cff1dcb0094d3dcb8e46bdf470727ff5fb32` | 运行证据截图：08-capture-response.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 122 | `docs/reports/evidence/09-capture-tools.png` | 192612 | `c8774bd2e317e02bf6a6113ce18352769273e20ffa0802bf10ef6235e176fcc2` | 运行证据截图：09-capture-tools.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 123 | `docs/reports/evidence/10-capture-stream.png` | 169451 | `b9fff5f7f2345543dfb8df519150490e5bd0fd8c5a7948f85633f73633909ed1` | 运行证据截图：10-capture-stream.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 124 | `docs/reports/evidence/11-capture-tool-round.png` | 176462 | `409433c725d3426fe907f2251e3e101de758299cd4b0fa7863ca2909b5074244` | 运行证据截图：11-capture-tool-round.png | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 运行截图；未做 OCR；可能含账号、邀请码或环境信息；排除 | **排除** | 运行截图含界面/环境信息，基础导入不需要；不导入二进制证据 |
| 125 | `docs/reports/evidence/browser-requests.json` | 10317 | `d419723a847f240b554a683d5a9c9e2f62e2d033f598cd5534ee612a393fe713` | 浏览器请求/响应证据 | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 含测试账号口令（值不复制）、请求/响应与会话数据；排除 | **排除** | 含测试口令与会话数据；即使为测试值也不进入公开仓库 |
| 126 | `docs/reports/evidence/capture-panels.json` | 6219 | `09255475dbda545968a078d733f7d13c9c4bdebfca41898842a687a49f0b5aa4` | 模型请求/响应抓包面板 | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 含模型原始提示词/响应与课程材料片段；排除 | **排除** | 含原始模型提示词、响应与课程材料片段；不导入 |
| 127 | `docs/reports/第6课项目验证报告.pdf` | 1388912 | `7593c7dd5b89a78b00aaf4b6f242cc12175eadc8bfc8e8f8813f91fabb39014a` | 上游第 6 课项目验证报告（17 页） | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 17 页课程验证报告；含仓库地址/提交、模型调用与课程内容；排除 | **排除** | 课程报告含仓库地址/提交与模型调用细节；基础导入不需要 |
| 128 | `docs/verification.md` | 49652 | `df35762379aa0caedcbffdc6dc1a3ed544323742efc6d5bf318a28cc4a0a4762` | 上游实现与部署验证记录 | 不落点 | 上游运行证据；项目自有但无独立许可声明 | 含演示账号、环境与验证叙述；排除 | **排除** | 上游证据不能替代本仓库验证；本仓库 docs/verification.md 独立维护 |

### F. 前端 `frontend/`（12）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 129 | `frontend/.dockerignore` | 32 | `9b7976aa05b51f989b1d27f92a1d7970d981f26cdcba6410b6c9e94bd1169ae2` | 前端构建上下文忽略规则 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库根 .dockerignore 与 Dockerfile 为唯一构建入口 |
| 130 | `frontend/Dockerfile` | 250 | `e4f300d6daeeccb6259e3827377f4bc12621bac76d1c59e211895c172f794045` | 上游前端独立镜像 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 Dockerfile 的 web 目标为唯一构建入口 |
| 131 | `frontend/index.html` | 380 | `bf285e1c435f1d7666f8b3f0f6e63052b6a007b06eddbe9ef7de4a684772fd5e` | HTML 入口与标题/元信息 | frontend/index.html（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留本仓库标题、图标与挂载点；不覆盖 |
| 132 | `frontend/nginx.conf` | 1156 | `7693daf8b893f51bbd8102ecd138d8d6160d214ec96f9b88e3f65950e615ed4d` | nginx 代理、SSE 不缓冲与静态资源 | frontend/nginx.conf（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留本仓库 /api 代理、错误适配与 SSE 不缓冲；按本仓库端口重写 |
| 133 | `frontend/package-lock.json` | 63019 | `4ebc39dca44b001ea515649c9f19de476c4c5040e017f47444e5809fbed98ec4` | 前端依赖锁 | frontend/package-lock.json（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 作为依赖输入；最终以本仓库 lock 为准，不直接覆盖 |
| 134 | `frontend/package.json` | 574 | `678c7dd78eca67a5b7b74fe9696090a1a404f38d6526c2f788b0ab7f08dd3ca7` | 前端依赖与构建脚本 | frontend/package.json（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 合并 React/lucide 等依赖；保留本仓库脚本与版本 |
| 135 | `frontend/public/favicon.svg` | 272 | `d63dcae1808e7085d514c4caa81d02141ff00148cb9f68592cf4897982bbea07` | 站点图标 SVG | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 项目自有用 SVG，无独立许可声明 | **排除** | 无独立许可声明；基础导入不需要，避免权利链不清 |
| 136 | `frontend/src/api.ts` | 9602 | `93b83b3747d2daadf874769e5e40c32ed1d35cf569c4e2a0321679302893091a` | 前端 API 客户端（同源 /api、SSE） | frontend/src/api/client.ts（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 需适配本仓库响应类型、错误码与请求号；不引入工具桥接口 |
| 137 | `frontend/src/main.tsx` | 108898 | `d44835761f2dea9dc946e93983a295ec375548780cd0856f58f05c70f9e7aa10` | 单文件 React 应用（登录/班级/讲义/问答/工具） | frontend/src/App.tsx + features（拆分合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 上游单文件包含全部页面；必须按本仓库 features 拆分，移除工具桥/出题入口 |
| 138 | `frontend/src/styles.css` | 41480 | `aca029246111d5064c40e18f363e8b1ed4399e7f28f7a5d384f511da7dca97e3` | 页面样式与视觉基线 | frontend/src/styles.css（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 合并白底红色强调与布局；按本仓库设计 token 调整，不整体覆盖 |
| 139 | `frontend/tsconfig.json` | 358 | `9157c23d656172edf105eb929b2816d6e44c126ddaff1d25ff295e6d1373c09c` | TypeScript 编译配置 | frontend/tsconfig.json（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留 strict 与本仓库路径；按需合并上游选项 |
| 140 | `frontend/vite.config.ts` | 396 | `358419957b01a13738f57ca587e8bd6a5df9777d2dfc1d3a4d6ab240f5c2d554` | Vite 构建与开发代理 | frontend/vite.config.ts（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 保留本仓库构建入口与代理；不引入上游端口假设 |

### G. MCP 工具服务 `mcp-server/`（9）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 141 | `mcp-server/Dockerfile` | 580 | `109faa68214f1df476f6fcb8a0cf27a285b5b4c4d792f90797af8eeacc7b1a26` | MCP 服务镜像 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | MCP 工具服务不在 1.3 范围 |
| 142 | `mcp-server/go.mod` | 27 | `af9d5772b6deb4d5593063ad22d677578ca636c338402d8c5be78ad98a9df8ea` | MCP 独立 Go 模块 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 独立模块与工具服务不导入 |
| 143 | `mcp-server/main.go` | 1426 | `e34d17b0b8877fc23e09689b0193f6eb875d9d4ba64aff851678460567988e52` | MCP HTTP 入口与令牌校验 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具服务不导入 |
| 144 | `mcp-server/rpc.go` | 7053 | `643b7ea95d28494a87e923dfe206a1a0837bb579560d9afceb9c0f9b3c10c362` | JSON-RPC 方法处理 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具服务不导入 |
| 145 | `mcp-server/rpc_test.go` | 7288 | `10d840b12fe94ae833a123cf6d52bbed6572575939c807d19973f826ae1d26c1` | JSON-RPC 测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 随工具服务排除 |
| 146 | `mcp-server/schema.go` | 4210 | `a0939e3583003bf22928ad0a08b185b7c5ec0bf4f897ef511c864ba56d666e29` | 工具参数 Schema 校验 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具服务不导入 |
| 147 | `mcp-server/schema_test.go` | 2413 | `64aac8864486c277dd0f1e959f3f3ad4cc710052132030e178ee661ddd9a1563` | Schema 校验测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 随工具服务排除 |
| 148 | `mcp-server/tools.go` | 7670 | `c699702e3024e47fc744005568e6572aabea77156133f4f76f16eefc6b576420` | 示例工具实现 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 工具服务不导入 |
| 149 | `mcp-server/tools_test.go` | 4970 | `fb4e258e335265774fe3d5ad94f351973c5320ae4d0e406ebac916dcced118b8` | 示例工具测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | 测试夹具；未发现真实凭证或个人资料 | **排除** | 随工具服务排除 |

### H. 上游 OpenSpec `openspec/`（91）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 150 | `openspec/changes/archive/.gitkeep` | 0 | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` | 上游目录占位文件 | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划目录占位；不导入 |
| 151 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/.openspec.yaml` | 40 | `5edc88a042fdda2550686e54689bdd6779b13445bcaf782a1af9426634b9b4fb` | 上游归档变更元数据：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 152 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/design.md` | 12540 | `51166de5eeb2bbdf6fa77f5a0fe3443693e12648cbc68965ad045e16ba59cffd` | 上游归档变更设计：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 153 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/proposal.md` | 2740 | `da52c7657da69a0cec8e034db5cc2fbb3e40cd98a1c83dff0bf51c12e53e5d3d` | 上游归档变更提案：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 154 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/specs/class-knowledge-search/spec.md` | 3992 | `18864b7e4f4e398885d94950ed2c862b9fa79f0b2aa32d61156c102ed31dd668` | 上游归档变更规约（class-knowledge-search）：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 155 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/specs/knowledge-ingestion/spec.md` | 4377 | `8a968ac11ebcc88019e56cdf2594197cc67dd89364d5956193fed7739c5b4bc8` | 上游归档变更规约（knowledge-ingestion）：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 156 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/specs/knowledge-provenance/spec.md` | 3326 | `b8b8a79dd9e6c8be6fcb1a184ed4851113ce8b62e06278c7631e1960d7c00faa` | 上游归档变更规约（knowledge-provenance）：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 157 | `openspec/changes/archive/2026-10-01-class-scoped-knowledge-search/tasks.md` | 5306 | `488c63734d1b69ecfd199248a937f76b0ff3934e6e8d80d52ee3900710f1c91a` | 上游归档变更任务：2026-10-01-class-scoped-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 158 | `openspec/changes/archive/2026-10-02-add-text-handouts/.openspec.yaml` | 40 | `d04b6ad7c1b1e5eb9e8ec8cfdae94bc49d29216b59b73cea7a3cc1de9d508463` | 上游归档变更元数据：2026-10-02-add-text-handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 159 | `openspec/changes/archive/2026-10-02-add-text-handouts/design.md` | 1518 | `ba99779d083d9dc4c2a0490327e7dd4b569c9d0303e332e48e83a82f25ef393d` | 上游归档变更设计：2026-10-02-add-text-handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 160 | `openspec/changes/archive/2026-10-02-add-text-handouts/proposal.md` | 982 | `a17e5d2dbc476354e9d6ddc6dfceaa5f332735c7544814fcc18ace2e86271981` | 上游归档变更提案：2026-10-02-add-text-handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 161 | `openspec/changes/archive/2026-10-02-add-text-handouts/specs/text-handouts/spec.md` | 1550 | `f83492fc0eb6eb79b19eaa52b2a00914a00d7f5a96c02558fadbdaab8201b4de` | 上游归档变更规约（text-handouts）：2026-10-02-add-text-handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 162 | `openspec/changes/archive/2026-10-02-add-text-handouts/tasks.md` | 496 | `06533377a57c81200bb066c669f08158ae6f6b5c651aee876bebe0d0b687320a` | 上游归档变更任务：2026-10-02-add-text-handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 163 | `openspec/changes/archive/2026-10-02-knowledge-answer-citations/.openspec.yaml` | 40 | `c51317fdb09f4c0096f955c8beeb5f19a56ba49530c79732bb429ad0f423004d` | 上游归档变更元数据：2026-10-02-knowledge-answer-citations | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 164 | `openspec/changes/archive/2026-10-02-knowledge-answer-citations/design.md` | 5230 | `a86187bb735e1df4d69fd9c188a1bde7d29a314cb2bb625cfcad01ac4b4e0ef3` | 上游归档变更设计：2026-10-02-knowledge-answer-citations | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 165 | `openspec/changes/archive/2026-10-02-knowledge-answer-citations/proposal.md` | 2473 | `590fcf283b84ffdb81dfe27f3218e5fbc8aa3fa9432682aa00bd9e94f2a23d8e` | 上游归档变更提案：2026-10-02-knowledge-answer-citations | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 166 | `openspec/changes/archive/2026-10-02-knowledge-answer-citations/specs/knowledge-answer/spec.md` | 5035 | `d4f2bb6eaece9738b416097f665fe6a697000c1f72998fa64d9c0accdf8ed813` | 上游归档变更规约（knowledge-answer）：2026-10-02-knowledge-answer-citations | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 167 | `openspec/changes/archive/2026-10-02-knowledge-answer-citations/tasks.md` | 2928 | `f1320ba2aae887437ff05dbcab1c781808354574e5b589df7a9ca86ae27137e8` | 上游归档变更任务：2026-10-02-knowledge-answer-citations | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 168 | `openspec/changes/archive/2026-10-02-knowledge-retrieval-modes/.openspec.yaml` | 40 | `c51317fdb09f4c0096f955c8beeb5f19a56ba49530c79732bb429ad0f423004d` | 上游归档变更元数据：2026-10-02-knowledge-retrieval-modes | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 169 | `openspec/changes/archive/2026-10-02-knowledge-retrieval-modes/design.md` | 5465 | `4538c6ac83dd8bfe3fabd1b857fc10de7a02873c3332e7cf66150f84686d7930` | 上游归档变更设计：2026-10-02-knowledge-retrieval-modes | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 170 | `openspec/changes/archive/2026-10-02-knowledge-retrieval-modes/proposal.md` | 2765 | `dcc624000f9f07e162a53e0c3fc163e4aea4cdae5fd2be2c76f614ee3cb569e3` | 上游归档变更提案：2026-10-02-knowledge-retrieval-modes | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 171 | `openspec/changes/archive/2026-10-02-knowledge-retrieval-modes/specs/class-knowledge-search/spec.md` | 6885 | `4dff6f8aea63f411fce355fb80cc712bb36c00afa6bd2c186b61e1e792402276` | 上游归档变更规约（class-knowledge-search）：2026-10-02-knowledge-retrieval-modes | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 172 | `openspec/changes/archive/2026-10-02-knowledge-retrieval-modes/specs/knowledge-provenance/spec.md` | 1161 | `d6cc0d85f85e73d6beb0b50d654aab9bcbfc8de89904b703da78399dffaa30aa` | 上游归档变更规约（knowledge-provenance）：2026-10-02-knowledge-retrieval-modes | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 173 | `openspec/changes/archive/2026-10-02-knowledge-retrieval-modes/tasks.md` | 3032 | `77dd9e4758fb88d5d079cb099f729e1f93a5c3ad8a3e1a24afd6155be64425c5` | 上游归档变更任务：2026-10-02-knowledge-retrieval-modes | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 174 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/.openspec.yaml` | 40 | `c51317fdb09f4c0096f955c8beeb5f19a56ba49530c79732bb429ad0f423004d` | 上游归档变更元数据：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 175 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/design.md` | 9101 | `94e3fb970d9a62ea560155fab32c70631a438306abbdaa98b5edf21dfa278cc7` | 上游归档变更设计：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 176 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/proposal.md` | 3063 | `f557c1502c5dbc90f83e2bfda4e4f66bba7831941654b013bff7bd50a7e64295` | 上游归档变更提案：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 177 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/specs/knowledge-chunking/spec.md` | 3599 | `ff94811a047ca8b37740b4dc4c802273f6fafc2d967150390bfbef1df91ad496` | 上游归档变更规约（knowledge-chunking）：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 178 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/specs/knowledge-data-platform/spec.md` | 4440 | `9e60ee9e42af3c260b29609785b47a3703c5de39ba26f407ed9cd4aad1da0689` | 上游归档变更规约（knowledge-data-platform）：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 179 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/specs/knowledge-ingestion/spec.md` | 2151 | `8fa90c94f1364fb01d844372e2e2a86b506805250c6b4b24cb38b135536720b7` | 上游归档变更规约（knowledge-ingestion）：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 180 | `openspec/changes/archive/2026-10-02-mysql-qdrant-platform/tasks.md` | 5731 | `9234654e0d89e08ffaaba55e006c169ca4b78bf8dec562b1fcdaf60fa89334f2` | 上游归档变更任务：2026-10-02-mysql-qdrant-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 181 | `openspec/changes/archive/2026-10-02-teaching-foundation/design.md` | 2320 | `0d1016de674b3c87ae735af2aab8297b8e1774fd44739231a1076d0ddbfee64f` | 上游归档变更设计：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 182 | `openspec/changes/archive/2026-10-02-teaching-foundation/proposal.md` | 1131 | `cc492d846b8edc906905870e775671bcb1ad51d1e59bef2ea1114cfb1f48d2d1` | 上游归档变更提案：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 183 | `openspec/changes/archive/2026-10-02-teaching-foundation/specs/authentication/spec.md` | 905 | `7e077a98a1ba8da8cf5c256b9f5a3b49d111ac837e7410a1be6c0dd744c2dcd4` | 上游归档变更规约（authentication）：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 184 | `openspec/changes/archive/2026-10-02-teaching-foundation/specs/classrooms/spec.md` | 961 | `2b25d34ab7603bdb3ed2f3b7eb821c46b7e0f37f610ab4ad873589de08c6fb5f` | 上游归档变更规约（classrooms）：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 185 | `openspec/changes/archive/2026-10-02-teaching-foundation/specs/deployment/spec.md` | 660 | `2daab836bbb4abb97b171852f0f4a9a04e009aadc83cf88ffc5c2f65ac1bd630` | 上游归档变更规约（deployment）：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 186 | `openspec/changes/archive/2026-10-02-teaching-foundation/specs/handouts/spec.md` | 976 | `85e2296a44a8b5c737cc2ff52d20fb0432be3dd02d40e28b051814a161711b13` | 上游归档变更规约（handouts）：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 187 | `openspec/changes/archive/2026-10-02-teaching-foundation/tasks.md` | 1048 | `329c62be0e82bdb98c4546109ded47b10b9a016e71385b504c3bca43dfd1bcb2` | 上游归档变更任务：2026-10-02-teaching-foundation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 188 | `openspec/changes/archive/2026-10-14-api-test-suite/.openspec.yaml` | 40 | `010447270992e8e9533b7bbfb4dbdecda78eab560f05c50428c80463aa9e0ec1` | 上游归档变更元数据：2026-10-14-api-test-suite | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 189 | `openspec/changes/archive/2026-10-14-api-test-suite/design.md` | 5549 | `0fdf664611c3ec8ee08a54fdba9304c3f81935724097d1292dffd0e2ff6b815c` | 上游归档变更设计：2026-10-14-api-test-suite | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 190 | `openspec/changes/archive/2026-10-14-api-test-suite/proposal.md` | 2461 | `ef228b704ad60682f7aa2e8316e160bc9ad3dda9a523762e92ab6385234e8160` | 上游归档变更提案：2026-10-14-api-test-suite | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 191 | `openspec/changes/archive/2026-10-14-api-test-suite/specs/api-test-suite/spec.md` | 3788 | `a20b4aa172395ff849fcd8a0b66715af2a493cc9972bfaae0740ba54c4533869` | 上游归档变更规约（api-test-suite）：2026-10-14-api-test-suite | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 192 | `openspec/changes/archive/2026-10-14-api-test-suite/tasks.md` | 6888 | `d53ce6b303f7656a37b995ed7b4ac26dd88b5b911ec05aec60028ccb32e262c6` | 上游归档变更任务：2026-10-14-api-test-suite | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 193 | `openspec/changes/archive/2026-10-14-openapi-swagger/.openspec.yaml` | 40 | `010447270992e8e9533b7bbfb4dbdecda78eab560f05c50428c80463aa9e0ec1` | 上游归档变更元数据：2026-10-14-openapi-swagger | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 194 | `openspec/changes/archive/2026-10-14-openapi-swagger/design.md` | 4269 | `2d33f6851f180b096cd1b200f67be9b8d4445ed086a089b6a1f29f32be4b17f1` | 上游归档变更设计：2026-10-14-openapi-swagger | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 195 | `openspec/changes/archive/2026-10-14-openapi-swagger/proposal.md` | 2175 | `54e5d720e006f70a5f6c5107abad58f1021fdc6ce26082abde899032fd7306ba` | 上游归档变更提案：2026-10-14-openapi-swagger | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 196 | `openspec/changes/archive/2026-10-14-openapi-swagger/specs/api-documentation/spec.md` | 2999 | `606b3afba74e854a169041018a6697f187fac9cf53c5223de660345ec6109d9c` | 上游归档变更规约（api-documentation）：2026-10-14-openapi-swagger | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 197 | `openspec/changes/archive/2026-10-14-openapi-swagger/tasks.md` | 4343 | `240df2dac0dd2b59ffe46119bdbb9811d1f23a8f9414402cb31e3916ba50722d` | 上游归档变更任务：2026-10-14-openapi-swagger | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 198 | `openspec/changes/archive/2026-10-14-solver-assistant/.openspec.yaml` | 40 | `010447270992e8e9533b7bbfb4dbdecda78eab560f05c50428c80463aa9e0ec1` | 上游归档变更元数据：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 199 | `openspec/changes/archive/2026-10-14-solver-assistant/design.md` | 7983 | `238b8dd5eaf9db197229980ada6ae849e1ebdc16e1305d89583236f4986b0490` | 上游归档变更设计：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 200 | `openspec/changes/archive/2026-10-14-solver-assistant/proposal.md` | 3003 | `20a8825a472237be262a231b851d73ef6c8cce2d2af175ca4b194494947e5bf6` | 上游归档变更提案：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 201 | `openspec/changes/archive/2026-10-14-solver-assistant/specs/authentication/spec.md` | 1790 | `2d07ab1348a7ed29fc428ca7377e287d34703a6515a6f8f28c6ff92f309bdad1` | 上游归档变更规约（authentication）：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 202 | `openspec/changes/archive/2026-10-14-solver-assistant/specs/chat-sessions/spec.md` | 3856 | `6c32917643791b42de79a9108aee338453a010482b1de5e1631d84760bff2d7b` | 上游归档变更规约（chat-sessions）：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 203 | `openspec/changes/archive/2026-10-14-solver-assistant/specs/prompt-skills/spec.md` | 2839 | `d4f21a1dbb6bb5eed041a3bd9f6c6d1854f5205f55b5fafe426de5f13f0c535d` | 上游归档变更规约（prompt-skills）：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 204 | `openspec/changes/archive/2026-10-14-solver-assistant/tasks.md` | 6452 | `6389a2d278d9b31bc6c376d60a650dc04179d84b464788b1f1aaf8f0479ca792` | 上游归档变更任务：2026-10-14-solver-assistant | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 205 | `openspec/changes/archive/2026-10-27-mcp-tool-server/.openspec.yaml` | 40 | `89901217d56bdfb49c20b541962dc5db50e8161beb30e5c2cae1d189e5d53eb5` | 上游归档变更元数据：2026-10-27-mcp-tool-server | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 206 | `openspec/changes/archive/2026-10-27-mcp-tool-server/design.md` | 6866 | `799093d454a5abe17c1e0ab0737246d2d49ba20aedee20441a8ad8e7461dffba` | 上游归档变更设计：2026-10-27-mcp-tool-server | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 207 | `openspec/changes/archive/2026-10-27-mcp-tool-server/proposal.md` | 2378 | `ad43f1b790faddeae4d1ba6224f0d9106a032b330c8faaf9055051130587dbea` | 上游归档变更提案：2026-10-27-mcp-tool-server | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 208 | `openspec/changes/archive/2026-10-27-mcp-tool-server/specs/mcp-tool-server/spec.md` | 4534 | `62acbc77cd1ff2455d7b37ce231b25ae66aa23ea89f82ab2c263da1603c6d56e` | 上游归档变更规约（mcp-tool-server）：2026-10-27-mcp-tool-server | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 209 | `openspec/changes/archive/2026-10-27-mcp-tool-server/tasks.md` | 4435 | `55f248164acd751af5bf5125dbb3c450c51d9e88f6cef88d80ed4d9c4b0a9b1d` | 上游归档变更任务：2026-10-27-mcp-tool-server | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 210 | `openspec/changes/archive/2026-10-27-tool-bridge/.openspec.yaml` | 40 | `89901217d56bdfb49c20b541962dc5db50e8161beb30e5c2cae1d189e5d53eb5` | 上游归档变更元数据：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 211 | `openspec/changes/archive/2026-10-27-tool-bridge/design.md` | 11082 | `816dae789ffc2e79319ba5a57ea6c91d336de8d52735c1a4be521d63f2e1e23f` | 上游归档变更设计：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 212 | `openspec/changes/archive/2026-10-27-tool-bridge/proposal.md` | 4595 | `4e164fa317d528decaa95e7885a24e76abc06919e46dc4496ffcb44d92febdda` | 上游归档变更提案：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 213 | `openspec/changes/archive/2026-10-27-tool-bridge/specs/api-test-suite/spec.md` | 1319 | `490dfa1058423f2c617ca5d9077ada32eb6a7d2cf964817f1b9d12e27994c748` | 上游归档变更规约（api-test-suite）：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 214 | `openspec/changes/archive/2026-10-27-tool-bridge/specs/chat-sessions/spec.md` | 1001 | `99644b3a112cbfc9559eb58d3fb44976f8ded74d3968c29ee6dd5c9b51c9c453` | 上游归档变更规约（chat-sessions）：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 215 | `openspec/changes/archive/2026-10-27-tool-bridge/specs/prompt-skills/spec.md` | 1079 | `189d994149bf85fb0d8d530314f22b047de13bbe6b6423043ba6e256579b8d22` | 上游归档变更规约（prompt-skills）：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 216 | `openspec/changes/archive/2026-10-27-tool-bridge/specs/tool-call-records/spec.md` | 2920 | `0cd5ea6a81ac64ba5b9977696f900212346426f0438e52d3d4c8a02f595d5ea9` | 上游归档变更规约（tool-call-records）：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 217 | `openspec/changes/archive/2026-10-27-tool-bridge/specs/tool-orchestration/spec.md` | 4934 | `fd466f8cdc8bdc4a0652f587818dc0290bb06663a87947b6e18b39409c7ee94d` | 上游归档变更规约（tool-orchestration）：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 218 | `openspec/changes/archive/2026-10-27-tool-bridge/specs/tool-registry/spec.md` | 4220 | `727117c1a8f16cc12f4f5e550a254b89535d45f7546d2b107b4e953338efab91` | 上游归档变更规约（tool-registry）：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 219 | `openspec/changes/archive/2026-10-27-tool-bridge/tasks.md` | 7070 | `c11c45861e4f6c61c6b40ba0f6c7188dd953f276cca30a760782b4fe29818076` | 上游归档变更任务：2026-10-27-tool-bridge | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划/归档不导入；本仓库 OpenSpec 独立维护 |
| 220 | `openspec/config.yaml` | 1949 | `6857086a043eff8b775b40b3ace7051e616836b5c702788a62a58e7370150e77` | 上游 OpenSpec 配置 | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 OpenSpec 配置为权威；不复制另一仓库上下文 |
| 221 | `openspec/specs/.gitkeep` | 0 | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` | 上游目录占位文件 | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 上游规划目录占位；不导入 |
| 222 | `openspec/specs/api-documentation/spec.md` | 3013 | `dbfd063602b5b790ba0f77854783149e7cac4ad510902b4fe6168769faf41003` | 上游主规约：api-documentation | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 223 | `openspec/specs/api-test-suite/spec.md` | 4532 | `b456f3c4aaa8023af2d88cc309797a0952b4c6432d5840d243f3a3d992bff6b8` | 上游主规约：api-test-suite | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 224 | `openspec/specs/authentication/spec.md` | 2059 | `cd8860eb1b641ffa4bef51c47140aff3696a6b169cd9a9ae75987a561da14e46` | 上游主规约：authentication | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 225 | `openspec/specs/chat-sessions/spec.md` | 4831 | `4ce3446017d09e82071028a729a4e090f5cf086b3d4ea6bae65bce290bbb32a9` | 上游主规约：chat-sessions | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 226 | `openspec/specs/class-knowledge-search/spec.md` | 7185 | `eaaded2d5bb9e4c42f2528c459aa3852d2b38323f80de34740f8395a878faefa` | 上游主规约：class-knowledge-search | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 227 | `openspec/specs/classrooms/spec.md` | 1255 | `c785a19a781456dc7108f55111bc3fee674681deb3399d31cbc864c69a76bab1` | 上游主规约：classrooms | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 228 | `openspec/specs/deployment/spec.md` | 1221 | `d65a7dd7c381db48c4a0aafc6cb43f942f3f9684ee4a9156676e38680e24fd53` | 上游主规约：deployment | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 229 | `openspec/specs/handouts/spec.md` | 1262 | `a56efa47cee253f9d176724d7b7f9c2d8553cd6314f2a172509c8b8d9a53a686` | 上游主规约：handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 230 | `openspec/specs/knowledge-answer/spec.md` | 5048 | `067fddef35e75c89d215a2faab72505cfac70d4e6d48cead391d5c39cc4a3446` | 上游主规约：knowledge-answer | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 231 | `openspec/specs/knowledge-chunking/spec.md` | 3614 | `76bb0fdf1295a121e25bb3173b76468a2362b6ef7d3cf3fab40e63d5d0a3c381` | 上游主规约：knowledge-chunking | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 232 | `openspec/specs/knowledge-data-platform/spec.md` | 4460 | `d9a47821c3e524a7a8e2dcbad4adac07b8cd411ff8a4ab3181c13277a7d259c3` | 上游主规约：knowledge-data-platform | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 233 | `openspec/specs/knowledge-ingestion/spec.md` | 5694 | `73ab18191a45511a1c41a4f0e25ea0d249c1ce24b87df3f163563297e67566d8` | 上游主规约：knowledge-ingestion | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 234 | `openspec/specs/knowledge-provenance/spec.md` | 3849 | `65cc453df4464a7591ca30c51be7626e29df7bf00be6eaf5977abe3294b6ada4` | 上游主规约：knowledge-provenance | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 235 | `openspec/specs/mcp-tool-server/spec.md` | 4546 | `8c01af046d6a8b3d1e5d2973a070a0f8ba74e58db69717fad46f67ac2f4e923b` | 上游主规约：mcp-tool-server | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 236 | `openspec/specs/prompt-skills/spec.md` | 3892 | `982a40c22b9a7d2a614bc8d07cd8f8fc7e81c88d1905cb6610fc5ace0ebae4ee` | 上游主规约：prompt-skills | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 237 | `openspec/specs/text-handouts/spec.md` | 1576 | `e93c001d76753a33b015a571b830d98837ca6cd5d08e5ac454f39a900735b788` | 上游主规约：text-handouts | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 238 | `openspec/specs/tool-call-records/spec.md` | 2934 | `c2a1889f37652d58ce9d38ff1dac2d725196088d0084e133d0f0a6d3fc80590a` | 上游主规约：tool-call-records | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 239 | `openspec/specs/tool-orchestration/spec.md` | 4949 | `07b0bda2eeba762e3ceca1cbe33a5599e3c95932308e5dbcbe1fefd13499d7de` | 上游主规约：tool-orchestration | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |
| 240 | `openspec/specs/tool-registry/spec.md` | 4230 | `9dd53abf83b70eaee1a35de3127f61cf0ecb5f761d7181e38a9b64539b78d404` | 上游主规约：tool-registry | 不落点 | 所有者确认的自有文档/规划；不导入，不改变本仓库权威版本 | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库规约为权威；不复制另一仓库主规约 |

### B3. 根目录文件（依赖锁，2 项）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 241 | `package-lock.json` | 46127 | `91b561292805c1c7bd092a2c5941b197f140e82fc14f2abbb6092954275f849c` | 上游根依赖锁 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 package-lock.json 为权威；不合并上游锁 |
| 242 | `package.json` | 665 | `a41234e170b7e8807d7915c496e5c57ee0d900a7a38c2cf46a17b93ce29c2143` | 上游根脚本与开发依赖 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 package.json 为权威；依赖与脚本按本仓库锁定 |

### I. 脚本 `scripts/`（13）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 243 | `scripts/browser-test.mjs` | 9501 | `ae825e2e0640ece5d78b207709f619d26b3a8c4bbd685cf303d2f728947ed40a` | 上游浏览器回归脚本 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 页面流程与上游单文件应用绑定；本仓库已有 browser-smoke.mjs |
| 244 | `scripts/deployment-test.mjs` | 9033 | `b3ef0d6500ebf45b67d8e3bbd78952d13568f1628acd5e1c14ad8b09f3e3fd4c` | 上游容器部署验收脚本 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 依赖上游五服务/MCP 拓扑；1.3 不采用 |
| 245 | `scripts/integration.mjs` | 11287 | `7584254483414045db94011d049070a71b2064b6d5065fe052f9b2edcb61ab4d` | 上游真实 MySQL/HTTP 集成测试 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 依赖上游 API、端口与数据库；1.3 采用本仓库测试入口 |
| 246 | `scripts/knowledge-test.mjs` | 28477 | `5b4c8eb46be4e46157d7d164ef50a936edb6cbd743713bae306253d8feec56b2` | 上游知识库/问答测试（含课程材料） | 不落点 | 上游课程材料/测试文本；项目自有但含课程内容，公开性未单独授权 | 含课程考核/作业/答辩等课程材料文本；排除 | **排除** | 脚本内嵌课程考核/作业/答辩等材料文本，权利与公开性未单独授权 |
| 247 | `scripts/local-dev.mjs` | 3206 | `dfedae15ce9e26fdfe34fe5ed46cd9e086fdab2914abb6d182526c2de87da55f` | 本机开发启动辅助 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 依赖便携运行时与上游端口；本仓库用 Docker Compose |
| 248 | `scripts/migrate-postgres-to-mysql.mjs` | 12449 | `e81b1709032d7037b729507be08e2c98f036def2f1ceda0e8d5b30557120d319` | PostgreSQL→MySQL 一次性迁移 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库无 PostgreSQL 历史；不适用 |
| 249 | `scripts/mysql-runtime.mjs` | 18259 | `9d6c34c7db45c4864e5f3f8a029fd250b85fe043ace7d5dc36059fc9890d75ed` | 便携 MySQL 下载/启动 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 Compose 使用 mysql:8.4 服务；不引入便携运行时 |
| 250 | `scripts/ollama-runtime.mjs` | 7345 | `9e12e2b7a4299a3cd95cd58ddf75b6432b427925d2a5c5be2b38ff16010f0244` | 本地 Ollama 运行时 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库只经服务端课程网关调用模型；不引入本地模型运行时 |
| 251 | `scripts/qdrant-runtime.mjs` | 6080 | `f3dac5674155bb4152149b3da0efcc996ecdef7466a592cf5a99ab46271c46b4` | 便携 Qdrant 下载/启动 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 Compose 使用 qdrant 服务；不引入便携运行时 |
| 252 | `scripts/run-apitest.mjs` | 944 | `63f04bd7b8b5fb2185db6f72d0f1d6c3a4888a07ad12df81f80f61b4de97e832` | 调用 Python apitest 套件 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | apitest 整体不导入；不引入 Python 测试栈 |
| 253 | `scripts/setup.ps1` | 1071 | `5c3d13074a651d607f8a3ea40558febc6c3e3e16f4c56d13426724735240dd3a` | 生成本地 .env 与随机凭证 | scripts/setup.ps1（合并） | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **1.3 适配/人工合并** | 随机凭证思路可复用；需适配本仓库变量、端口与不覆盖已有 .env |
| 254 | `scripts/sync-openapi.mjs` | 2718 | `9ff23677496ffc95c3dca454572802b2fcc3ac298cd7d6b79a6a3f31db7af5f8` | 同步 openapi 与 swagger 副本 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 本仓库 scripts/sync-openapi.mjs 为唯一同步入口；不引入 swagger 副本 |
| 255 | `scripts/test-db.mjs` | 2999 | `1fef9077272810a6e269468f0757e178989d7f227b658f8880d0f64958b7ad72` | 数据库层测试入口 | 不落点 | 所有者确认的自有代码/文档（docs/upstream-authorization.md） | UTF-8 文本已扫描；未发现真实凭证或个人资料 | **排除** | 依赖上游便携 MySQL/Qdrant 与测试数据；1.3 不采用 |

### J. 种子目录 `seeds/`（1）

| # | 上游路径 | 字节 | SHA-256 | 用途 | 拟落点 | 权利依据 | 敏感/第三方核查 | 结论 | 理由 |
| ---: | --- | ---: | --- | --- | --- | --- | --- | --- | --- |
| 256 | `seeds/README.md` | 698 | `2f309fc3bfea0417d35460d2d01f2f661d3fbedf76bbd81075ba90ea365bcc04` | 种子材料目录说明 | 不落点 | 上游种子目录说明；项目自有，无受跟踪材料 | 仅说明文件；无种子材料字节 | **排除** | 快照中没有受跟踪种子材料；1.3 只使用合成/已授权材料，不导入该说明 |

**汇总：256 个文件；导入 4，1.3 适配/人工合并 48，排除 204。**

## 6. 排除清单与理由

按类别汇总（完整逐文件理由见第 5 节）：

| 类别 | 数量 | 代表路径 | 排除理由 |
| --- | ---: | --- | --- |
| 上游 OpenSpec 规划/归档 | 91 | `openspec/config.yaml`、`openspec/changes/archive/**`、`openspec/specs/**` | 本仓库 OpenSpec 为权威；复制另一仓库规划会冲突并模糊交付状态 |
| 上游工具配置 | 7 | `.agents/skills/**` | 与本仓库技能/流程冲突；不是平台源码 |
| Python 接口测试栈 | 40 | `apitest/**` | 依赖上游 API、数据库与工具桥；1.3 不采用 Python 测试栈 |
| MCP 工具服务与工具桥 | 19 | `mcp-server/**`、`backend/tool_*`、`backend/orchestrate.go`、`backend/jsonschema.go`、`backend/migrations/004_tool_bridge.sql` | 不在 1.3 平台基础范围；导入会新增未规划业务入口与 `prompts.tools` 依赖 |
| 运行证据与课程报告 | 15 | `docs/reports/**`、`docs/verification.md` | 截图/抓包/PDF 含环境、课程材料或测试口令；证据不进入公开仓库 |
| 第三方 Swagger UI | 7 | `backend/swaggerui/**` | Apache-2.0 第三方分发物；基础导入不需要，保留 LICENSE/NOTICE 仅在确需自托管时单独导入 |
| 上游根文档/配置 | 5 | `README.md`、`AGENTS.md`、`.gitignore`、`package.json`、`package-lock.json` | 本仓库对应文件为权威；避免覆盖规则、锁文件或 README |
| 上游构建入口/配置 | 4 | `backend/Dockerfile`、`backend/.dockerignore`、`frontend/Dockerfile`、`frontend/.dockerignore` | 本仓库 Dockerfile/根 .dockerignore 为唯一构建入口，避免双路径漂移 |
| 上游生成副本/开发替身 | 2 | `backend/openapi.json`、`backend/cmd/gateway-stub/main.go` | 契约副本以本仓库 docs/openapi.json 为准；网关替身不是平台基础 |
| 上游开发/迁移脚本 | 12 | `scripts/browser-test.mjs`、`scripts/test-db.mjs`、`scripts/mysql-runtime.mjs`、`scripts/ollama-runtime.mjs` 等 | 依赖便携运行时、上游端口/数据库或课程材料；1.3 用本仓库命令 |
| 无独立许可图标 | 1 | `frontend/public/favicon.svg` | 项目自有 SVG，无独立许可声明；基础导入不需要 |
| 种子说明 | 1 | `seeds/README.md` | 快照没有受跟踪种子材料；1.3 只使用合成/已授权材料 |
| **合计** | **204** | — | 与第 4 节排除总数一致 |

## 7. 敏感信息、第三方资产与种子材料

### 7.1 自动化与人工核查

- 对 256 个文件全部计算哈希；对其中可解码为 UTF-8 的文本文件扫描 `password/passwd/secret/api_key/token/Authorization/Bearer/private key`、邮箱、11 位手机号、身份证号、学号、私有 IP、绝对路径与长十六进制模式。
- 未发现真实私钥、云厂商密钥、JWT 或生产数据库口令；`.env.example` 的 DB/管理员/网关/MCP/工具密钥字段均为空。
- 发现并确认以下需要排除的具体内容：
  - `docs/reports/evidence/browser-requests.json`：含测试账号口令（值已脱敏，不复制）与会话/请求数据。
  - `docs/reports/evidence/capture-panels.json`：含模型原始提示词、响应与课程材料片段。
  - `docs/reports/evidence/01-quiz-app.png`：目视可见班级邀请码（值已脱敏，不复制）、课程考核规则与 AI 输出；邀请码属于该演示班级的访问凭据。
  - `docs/reports/第6课项目验证报告.pdf`：17 页课程报告，元数据作者为 `python-docx`、创建器 `Writer`，正文含 GitHub 地址/提交、模型调用与课程内容。
  - `scripts/knowledge-test.mjs`：内嵌课程考核、作业、答辩等课程材料文本。
  - `docs/verification.md`：含演示账号、环境与验证叙述。
- `backend/main_test.go` 中的 `192.168.1.20` 是测试来源地址，不是真实凭证；1.3 合并时必须替换为 TEST-NET-1（192.0.2.20）。`apitest/` 的账号口令在运行时生成或从环境读取，未发现硬编码真实口令。
- PNG 仅读取尺寸与文本块（未发现 `tEXt/zTXt/iTXt/eXIf` 文本块）；对 `01-quiz-app.png` 与 `06-terminal-logs.png` 做了目视抽查。未对其余截图逐张 OCR；所有截图一律排除，不因未 OCR 而视为安全。
- PDF 读取元数据与首两页文本，未做全文 OCR；PDF 一律排除。

### 7.2 第三方资产

| 资产 | 数量 | 权利状态 | 结论 |
| --- | ---: | --- | --- |
| `backend/swaggerui/**` | 7 | Apache-2.0 + NOTICE（SmartBear Software Inc.） | 排除；基础导入不需要。若未来自托管 Swagger UI，单独导入并保留 LICENSE/NOTICE |
| `frontend/public/favicon.svg` | 1 | 项目自有 SVG，无独立许可声明 | 排除；需随项目级许可单独确认 |
| 运行截图 PNG | 11 | 上游运行证据，无独立许可声明 | 排除；含界面/环境信息，基础导入不需要 |
| 课程验证 PDF | 1 | 上游运行证据，无独立许可声明 | 排除；含课程内容、仓库地址与模型调用细节 |
| 字体/音频/视频 | 0 | 快照中未发现 | 不适用 |
| npm/Go 依赖 | 由锁文件声明，未 vendored | 各依赖自身许可证 | 不直接导入锁文件；1.3 合并依赖时按本仓库锁文件与审查流程处理 |

**计数更正：** 上一版把 Swagger UI 写成 6 个（实际 7 个：LICENSE、NOTICE、2 个 favicon、2 个 JS、1 个 CSS），又把 favicon 重复计入“图片/截图 13”。本版按实际路径拆为 7 + 1 + 11 + 1 = 20 个资源文件，避免重复计数。

### 7.3 种子材料

- 固定快照的 `seeds/` 只有 `seeds/README.md`（698 字节），没有任何 PDF、DOC、DOCX、PPT、PPTX、TXT 或 MD 材料被跟踪。
- `seeds/README.md` 说明课程提供的材料放在该目录、由 API 启动时导入示例班级；它是说明文件，不是材料本身。
- 结论：**不导入** `seeds/README.md`，也不以“公开仓库只有说明”推定任何未跟踪课程材料可公开。1.3 若启用种子导入，只使用合成或已获书面授权的材料，并在空环境验证；不得把课程原讲义、学生资料或运行数据放入公开仓库。

## 8. Go 工具链漏洞与独立修复

> 后续状态（2026-11-18）：Go 1.26.10 因新披露 `GO-2026-6859` 失败后，已升级到 Go 1.26.11 固定摘要，复扫 0 个代码可达漏洞（exit 0）。当前证据见 [Go 复验](reviews/go-toolchain-verification.md)；本节保留导入审查时的历史记录。

### 8.1 修复前基线

当前 `.env.example` 原锁定 `golang:1.26-alpine@sha256:8ac98ca...`，镜像内 `GOLANG_VERSION=1.26.8`。用同一镜像复跑 `govulncheck ./...`：

- 10 个**代码可达**的标准库漏洞，涉及 `crypto/x509`、`crypto/tls`、`net/http`、`net/textproto`；
- 修复版本为 Go 1.26.9 或 1.26.10；其中 `GO-2026-6809`（`crypto/x509`）需要 1.26.10；
- 另有 2 个导入包漏洞与 2 个依赖模块漏洞未被代码调用；
- `govulncheck` 退出码 3，不能记为通过。

### 8.2 独立变更与实施（1.26.10 阶段，保留为历史）

新建独立 OpenSpec 变更 `openspec/changes/harden-go-build-toolchain/`（proposal、`specs/dependency-security/spec.md`、design、tasks），先通过 `npm run spec:validate`，再实施：

| 文件 | 变更 |
| --- | --- |
| `.env.example` | `GO_IMAGE=golang:1.26.10-alpine@sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308` |
| `backend/go.mod` | 保留 `go 1.26.0`，增加 `toolchain go1.26.10` |
| `Dockerfile` | `go-build`/`go-security` 设 `GOTOOLCHAIN=local` 并执行 `go version` 断言；`go-security` 内 `go install govulncheck@v1.9.0`，`go version && govulncheck -version && govulncheck ./...`；`SCAN_EPOCH` 使每次扫描失效缓存 |
| `scripts/go-security.mjs` | 读取 `.env.example` 镜像，核对 `.env` 的 `GO_IMAGE` 漂移，构建 `go-security`，传入 `SCAN_EPOCH`，退出码 0/1/2；分类顺序固定并输出原始错误 |
| `scripts/go-security.test.mjs` | 分类/证据/镜像漂移单测；2026-11-18 新增完整 BuildKit 混合输出与相邻反例，19/19 通过 |
| `package.json` | 新增 `security:go` 与 `security:test` 脚本 |
| `README.md` | 说明 `security:go` 不属于 `npm run check` |

镜像摘要核验（2026-11-18 实际执行）：

- 固定索引：`golang:1.26.10-alpine@sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308`，`imagetools inspect golang@sha256:a201...` 返回该索引及 `linux/amd64` 清单 `sha256:d1f3216ef30257c850cc136ba42a359ccd9d3e75f19b2c276e520c0b4ef327ce`。
- 注意：`golang:1.26.10-alpine` 标签在 2026-11-18 已重新指向索引 `sha256:87c65a688975c0b1d4585d204874c45ca78354670e3a5f11368c5a492303d696`；本仓库仍按 `a201...` 摘要拉取，实际容器内为 `go1.26.10 linux/amd64`，`GOTOOLCHAIN=local`。标签漂移正是使用摘要锁定的原因，不能用标签替代。
- 容器内 `go version`：`go1.26.10 linux/amd64`；`docker run -e GOTOOLCHAIN=local ... go env GOTOOLCHAIN` 输出 `local`。

**关键更正（2026-11-04 静态复核，2026-11-18 实测）：** 不能把 `backend/go.mod` 的 `toolchain go1.26.10` 当成 `GOTOOLCHAIN=local` 下的强制执行。Go 官方文档说明 `toolchain` 行是建议工具链；`local` 模式始终运行镜像自带工具链，只有 `go` 行高于本地版本才拒绝加载。因此 `go 1.26.0` + `toolchain go1.26.10` 在 Go 1.26.8 镜像中不会仅因该行而失败。本变更实际强制点为“固定摘要 + `GOTOOLCHAIN=local` + Dockerfile `go version` 断言”；旧镜像否定用例已于 2026-11-18 实测失败关闭。参考 [Go Toolchains](https://go.dev/doc/toolchain#select)。

### 8.3 1.26.10 复扫失败与骨架验证（历史，保留）

| 检查 | 命令/环境 | 退出码 | 本轮结果 |
| --- | --- | ---: | --- |
| 扫描分类单测 | `npm run security:test`；Node 24.21.0 | 0 | 19/19 通过；完整 BuildKit 输出（正常镜像加载行 + 漏洞库超时）判为 `VULN_DB_UNREACHABLE` |
| Go 漏洞复扫 | `npm run security:go`；Go 1.26.10；govulncheck v1.9.0；DB 2026-11-11 | **1** | **失败**：`VULN_REACHABLE`；`GO-2026-6859`（`net/http`），修复版本 Go 1.26.11；不能记为 0 漏洞 |
| 旧镜像否定用例 | `docker build --build-arg GO_IMAGE=golang@sha256:8ac98ca... --target go-security .` 与 `--target backend-test .`；Go 1.26.8 | **1 / 1** | 在 `go-security 2/6` 与 `go-build 4/5` 的 `go version` 断言处失败，输出 `GO_TOOLCHAIN_MISMATCH`；未安装/运行 govulncheck、未编译 |
| Go test | 容器内 `go test ./...`；Go 1.26.10；`GOTOOLCHAIN=local` | 0 | 3 个有测试的包通过；无测试包标注 no test files |
| Go vet | 容器内 `go vet ./...`；同上 | 0 | 无输出 |
| 规约严格校验 | `npm run spec:validate`；OpenSpec 1.13.1 | 0 | 3 passed / 0 failed（含本变更） |
| 骨架一键检查 | `npm run check`；Docker 29.8.0；Go 1.26.10 | 0 | 规约/契约、Go test/vet、前端构建、隔离容器验收、26 条 JSON 日志通过（另一次复跑为 27 条；条数随请求日志变化，门禁只要求 >0）；**不含 govulncheck、数据库、AI 或完整业务门禁** |

上一轮（DB 2026-11-02）的 `No vulnerabilities found.` / exit 0 是历史记录；本轮漏洞库更新到 2026-11-11 后新披露 `GO-2026-6859`，该历史结果不能作为当前通过证据。详细命令、原始输出和失败边界见 [Go 复验记录](reviews/go-toolchain-verification.md)。

`npm run check` 环境说明：上一轮 shell 继承了 `GO_IMAGE/NODE_IMAGE/NGINX_IMAGE/ALPINE_IMAGE/WEB_PORT/COMPOSE_PROJECT_NAME/APP_ENV` 等变量；为避免 Compose 用 shell 值覆盖冒烟目录生成的 `.env`，执行前只在本进程清除了这些变量，未修改 `.env.example`、`.env` 或 `skeleton-smoke.mjs`。上一轮清除后 `npm run check` 两次通过，JSON 日志分别为 27 条和 26 条；条数随实际请求/停机日志变化，脚本只断言大于 0，不能把某个固定条数当成契约。

### 8.4 1.26.11 升级复验（2026-11-18 当前）

本节是门槛修订后的本次复跑，历史 1.26.10 记录保留在 8.2/8.3，不覆盖。

- 固定引用：`golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab`；`linux/amd64` 清单 `sha256:f496f8c537ed506626ee1a6913afb32c45068a48697163c088f604cc775a0c38`。
- 容器内 `go version go1.26.11 linux/amd64`，`GOTOOLCHAIN=local`；扫描器 `govulncheck@v1.9.0`；DB `2026-11-11 02:51:11 +0000 UTC`。
- 镜像索引补充复核：本次 `docker buildx imagetools inspect ...` 因 Docker Hub token `EOF` exit 1，未取得远程索引；`security:go` 构建日志显示 `FROM ...@sha256:ecb67f...` 与容器 `go1.26.11`，构建实际仍可核对，但不把 inspect 写成通过。
- 本次实际结果：

| 检查 | 命令/环境 | 退出码 | 本轮结果 |
| --- | --- | ---: | --- |
| 分类单测 | `npm run security:test`；Node 24.21.0 | 0 | 19/19 通过 |
| Go 漏洞复扫 | `npm run security:go`；Go 1.26.11；govulncheck v1.9.0；DB 2026-11-11 | **0** | `No vulnerabilities found.`；0 个代码可达漏洞 |
| Go test | 固定容器内 `go test ./...`；`GOTOOLCHAIN=local` | 0 | 3 个有测试包 ok；无测试包标注 no test files |
| Go vet | 固定容器内 `go vet ./...` | 0 | 无输出 |
| 旧镜像 1.26.8 | `docker build --target go-security` 与 `--target backend-test` | **1 / 1** | `GO_TOOLCHAIN_MISMATCH`，未安装/运行 govulncheck、未编译 |
| 旧镜像 1.26.10 | `docker build --target go-security` | **1** | `GO_TOOLCHAIN_MISMATCH`，未进入扫描 |
| 可达漏洞路径 | 受控 1.26.10 fixture（移除版本断言） | **1** | `VULN_REACHABLE`；`GO-2026-6859`，1 个代码可达漏洞 |
| Docker 不可用 | 从 PATH 移除 Docker 后运行 `security:go` | **2** | `DOCKER_UNAVAILABLE`；`spawnSync docker ENOENT` |
| 镜像漂移 | 隔离目录 `.env` 的 `GO_IMAGE` 与模板不一致 | **2** | `GO_IMAGE_DRIFT` |
| 规约严格校验 | `npm run spec:validate`；OpenSpec 1.13.1 | 0 | 4 passed / 0 failed（含 `evidence-based-acceptance`） |
| 骨架一键检查 | `npm run check`；Docker 29.8.0；Go 1.26.11 | 0 | 规约/契约、Go test/vet、前端构建、独立干净副本、26 条 JSON 日志通过；**不含 govulncheck、数据库、AI 或完整业务门禁** |

原始日志在 `tmp/acceptance-20261118/`（被忽略）：`10-security-test.log`、`11-security-go.log`、`20-go-test.log`、`21-go-vet.log`、`30-32-*`、`12-security-docker-unavailable.log`、`13-security-drift.log`、`14-security-reachable.log`、`15-image-inspect.log`、`41-spec-validate-new.log`、`50-check.log`。`npm run check` 只代表骨架门禁，不能替代 `security:go`；`security:go` 只覆盖当前 `backend`，1.3 导入新代码后必须重扫。

## 9. 验证记录

序号 1–10 为上一轮执行记录；11–16 是 2026-11-04 尝试但命令未启动的记录；17–31 是 2026-11-18 完全权限下的记录；32–50 是门槛修订后的本次复跑。四者不能混为同一轮通过证据。

| 序号 | 命令/操作 | 版本/环境 | 退出码 | 结果 |
| ---: | --- | --- | ---: | --- |
| 1 | `git status --porcelain=v1 -uall`、`git branch --show-current` | Windows PowerShell；Git | 0 | `main`；起始仅 `docs/upstream.md`、`docs/upstream-authorization.md` 未跟踪 |
| 2 | 读取 `tmp/.acl-probe.txt`、`tmp/.acl-probe-2.txt` | 文件读取 | 0 | 6 字节 `probe\n`、7 字节 `probe2\n`；确认后删除两个探针 |
| 3 | `python scripts/verify-upstream-snapshot.py` | Python 3.13.1 | 0 | 归档/256 文件/大小/SHA-256/blob OID 全部一致 |
| 4 | 基线 `govulncheck ./...` | Go 1.26.8；govulncheck v1.9.0；DB 2026-11-02 | 3 | 10 个代码可达标准库漏洞 |
| 5 | `docker buildx imagetools inspect golang:1.26.10-alpine` | Docker 29.8.0 | 0 | 索引摘要 `a201...`；amd64 清单 `d1f321...` |
| 6 | `npm run security:go` | Go 1.26.10；govulncheck v1.9.0 | 0 | `No vulnerabilities found.`；0 个代码可达漏洞 |
| 7 | 容器内 `go test ./... && go vet ./...` | Go 1.26.10；`GOTOOLCHAIN=local` | 0 | 三个有测试的包通过；无测试包标注 no test files |
| 8 | `npm run spec:validate` | OpenSpec 1.13.1 | 0 | 3 passed / 0 failed |
| 9 | `npm run check`（清除导出变量后） | Docker 29.8.0；Go 1.26.10 | 0 | 骨架规约/契约/Go/前端/隔离容器通过；26 条 JSON 日志 |
| 10 | 提交/推送/PR/外部消息 | — | — | **未执行**；按授权，PR 交付列为未完成，独立评审为可选复核 |
| 11 | `pwsh` 沙箱探针 | Windows PowerShell；workspace-write | 未启动 | `SetNamedSecurityInfoW failed (Win32 5): grantWrite(<workspace>)`；命令未执行 |
| 12 | `git status --porcelain=v1 -uall`、分支/标签 | Git | 未执行 | 依赖 `pwsh`；只能从 `.git/HEAD` 读取 `main`，未独立确认 11 处改动与标签 |
| 13 | `python scripts/verify-upstream-snapshot.py` | Python 3.13.1（上一轮） | 未执行 | ACL 阻断；本轮未重算归档/清单/256 项哈希 |
| 14 | `npm run spec:validate` | OpenSpec 1.13.1（上一轮） | 未执行 | ACL 阻断；不能确认修正后的四类工件严格校验 |
| 15 | `npm run security:go` | Go 1.26.10（上一轮） | 未执行 | ACL 阻断；修正后的扫描脚本未复扫 |
| 16 | `npm run check` | Docker 29.8.0（上一轮） | 未执行 | ACL 阻断；修正后的 Dockerfile 未做骨架门禁 |

### 2026-11-18 完全权限本轮记录

| 序号 | 命令/操作 | 版本/环境 | 退出码 | 结果 |
| ---: | --- | --- | ---: | --- |
| 17 | `git status --porcelain=v1 -uall`、`git branch --show-current`、`git rev-parse HEAD`、`git rev-parse v0.0.1-skeleton^{commit}` | Git 2.49.0；Windows PowerShell | 0 | `main`；HEAD 与标签均为 `431e1b1faa5098b6cc98463aba613dfcae64cb43`；起始 6 个已跟踪修改 + 15 个未跟踪文件，全部保留；本轮新增 `test_verify_upstream_snapshot.py` 并修改 define tasks 后为 7 修改 + 16 未跟踪；未 reset/覆盖/暂存 |
| 18 | `git check-ignore -v .env .local/upstream/a798813/source.zip .local/upstream/a798813/manifest.json tmp/...` | Git 2.49.0 | 0 | `.env`、`.local/`、`tmp/` 均命中 `.gitignore` |
| 19 | `python scripts/verify-upstream-snapshot.py ... --expect-commit ... --expect-tree ... --expect-files 256`（不带 `--git-repo`） | Python 3.13.1 | 0 | archive `5145d9c8...`; manifest `5543f3c5...`; 256/256 路径/大小/SHA-256/blob OID 一致 |
| 20 | `git -C 'E:\projects\互联网开发课程项目' rev-parse 'a798813...^{commit}'`、`cat-file -p`、`rev-parse 'a798813...^{tree}'` | Git 2.49.0；本机课程仓库 | 0 | commit `a798813...`；tree `627d261...`；parent `dd04c365...` |
| 21 | `git -C ... ls-tree -r -z --full-tree a798813...`（经快照脚本） | 同上 | 0 | 256 个 blob；mode/blob OID 与清单 256/256 一致 |
| 22 | `git -C ... -c core.autocrlf=false -c core.eol=lf archive --format=zip --output=tmp/upstream-source-binding/git-archive-a798813-lf.zip a798813...` | Git 2.49.0 | 0 | 3794154 字节；SHA-256 `5145d9c8...`，与 `source.zip` 完全相同 |
| 23 | 对导出的 `git-archive-a798813-lf.zip` 再跑快照脚本（`--git-repo`） | Python 3.13.1 | 0 | `git.verified 256/256`、`verified 256/256`、`RESULT PASS` |
| 24 | 6 个快照反例（改名、重复、`./` 别名、大小写别名、字节篡改、清单缺项），另加清单重复/改动/大小写别名；`python scripts/test_verify_upstream_snapshot.py` | Python 3.13.1 | 每个 1；unittest 0 | 手工反例均按预期失败；unittest 11/11 OK |
| 25 | `npm run security:test` | Node 24.21.0 | 0 | 19 tests / 19 pass / 0 fail；完整 BuildKit 混合输出回归通过 |
| 26 | `docker buildx imagetools inspect golang@sha256:a201...`、`docker run ... go version`、`go env GOTOOLCHAIN` | Docker 29.8.0 | 0 | 固定索引 `a201...`；amd64 清单 `d1f321...`；`go1.26.10 linux/amd64`；`local`。标签 `golang:1.26.10-alpine` 当前指向 `87c65a...`，未使用标签替代摘要 |
| 27 | `npm run security:go` | Go 1.26.10；govulncheck v1.9.0；DB 2026-11-11 | **1** | **失败**：`VULN_REACHABLE`；`GO-2026-6859`（`net/http`），修复版本 `go1.26.11`；1 个代码可达漏洞 |
| 28 | 旧镜像否定构建：`docker build --build-arg GO_IMAGE=golang@sha256:8ac98ca... --target go-security .` 与 `--target backend-test .` | Go 1.26.8；Docker 29.8.0 | **1 / 1** | 两阶段均 `GO_TOOLCHAIN_MISMATCH`；`go-security 2/6` 与 `go-build 4/5` 断言处失败，未进入 govulncheck/编译 |
| 29 | 容器内 `go test ./...`；`go vet ./...` | Go 1.26.10；`GOTOOLCHAIN=local` | 0 / 0 | 3 个包通过；vet 无输出 |
| 30 | `npm run spec:validate`；`npm run check` | OpenSpec 1.13.1；Docker 29.8.0 | 0 / 0 | 3 passed / 0 failed；骨架检查通过，26 条 JSON 日志（另一次 27 条）；不含 govulncheck |
| 31 | 提交、推送、创建 PR、发送外部消息 | — | — | **未执行**；按本轮授权边界保持未完成 |

未执行项：48 个适配文件、登录/班级/讲义基础回归、MySQL/Qdrant/worker 实际执行、真实数据库/AI 门禁、完整业务测试、浏览器业务回归、备份恢复、提交/推送/PR。`npm run check` 通过不等于上述任一项通过；Go 1.26.11 本次扫描通过只覆盖当前 `backend`，1.3 导入后必须重扫。

### 2026-11-18 门槛修订后本次复跑

| 序号 | 命令/操作 | 版本/环境 | 退出码 | 结果 |
| ---: | --- | --- | ---: | --- |
| 32 | `git status --porcelain=v1 -uall`、`git branch --show-current`、`git rev-parse HEAD`、`git rev-parse 'v0.0.1-skeleton^{commit}'` | Git 2.49.0 | 0 | `main`；HEAD 与标签均为 `431e1b1...`；既有修改/未跟踪文件保留；未 reset/暂存/提交 |
| 33 | `python scripts/test_verify_upstream_snapshot.py` | Python 3.13.1 | 0 | `Ran 11 tests ... OK` |
| 34 | `python scripts/verify-upstream-snapshot.py ... --git-repo ... --expect-files 256` | Python 3.13.1 | 0 | `verified 256/256`、`git.verified 256/256`、`RESULT PASS` |
| 35 | `git -C ... -c core.autocrlf=false -c core.eol=lf archive --format=zip ... a798813...` | Git 2.49.0 | 0 | 3794154 字节；SHA-256 `5145d9c8...`，与 `source.zip` 相同 |
| 36 | 从固定归档导入 4 个 SQL 到 `backend/migrations/` | Python zipfile / PowerShell | 0 | 4/4 目标 SHA-256 与清单一致 |
| 37 | 52 项选择集（4 导入 + 48 适配）解压并核对大小/SHA-256 | Python 3.13.1 | 0 | 52/52 一致；48 项留在被忽略的 `tmp/`，未复制 |
| 38 | `npm run security:test` | Node 24.21.0 | 0 | 19/19 通过 |
| 39 | `npm run security:go` | Go 1.26.11；govulncheck v1.9.0；DB 2026-11-11 | 0 | `No vulnerabilities found.`；0 个代码可达漏洞 |
| 40 | 容器内 `go test ./...` | Go 1.26.11；`GOTOOLCHAIN=local` | 0 | 3 个有测试包 ok |
| 41 | 容器内 `go vet ./...` | 同上 | 0 | 无输出 |
| 42 | 旧 1.26.8 `go-security` 构建 | Go 1.26.8 | 1 | `GO_TOOLCHAIN_MISMATCH`，未运行 govulncheck |
| 43 | 旧 1.26.8 `backend-test` 构建 | Go 1.26.8 | 1 | `GO_TOOLCHAIN_MISMATCH`，未编译 |
| 44 | 旧 1.26.10 `go-security` 构建 | Go 1.26.10 | 1 | `GO_TOOLCHAIN_MISMATCH`，未进入扫描 |
| 45 | 受控 1.26.10 fixture（移除版本断言）扫描 | Go 1.26.10；DB 2026-11-11 | 1 | `VULN_REACHABLE`；`GO-2026-6859` |
| 46 | 从 PATH 移除 Docker 后运行 `security:go` | Node 24.21.0 | 2 | `DOCKER_UNAVAILABLE`；`spawnSync docker ENOENT` |
| 47 | 隔离目录 `.env` 的 `GO_IMAGE` 与模板不一致 | Node 24.21.0 | 2 | `GO_IMAGE_DRIFT` |
| 48 | `npm run spec:validate` | OpenSpec 1.13.1 | 0 | 4 passed / 0 failed |
| 49 | `npm run check`（清除继承变量后） | Docker 29.8.0；Go 1.26.11 | 0 | 规约/契约、Go test/vet、前端构建、独立干净副本、26 条 JSON 日志；不含 govulncheck/数据库/AI |
| 50 | 提交、推送、创建 PR、发送外部消息 | — | — | **未执行**；按授权边界保持未完成 |

## 10. 客观验收与 1.3 启动条件

任务 1.2 已按可复核证据勾选；Go 安全修复 3.1、4.1–4.3、5.2–5.4 已按本次证据勾选。独立评审为可选复核，不再作为勾选或启动 1.3 的前提；评审提出具体缺陷时仍按缺陷复验。任务 1.3 已启动首批 4 个 SQL 导入，但业务适配和登录/班级/讲义回归未完成，**不勾选**。

**1.2 勾选依据（本次复跑）：**

1. 固定 commit/tree 可读取，归档/清单哈希重算一致；`git archive` 字节复现 `5145d9c8...`。
2. `verified 256/256`、`git.verified 256/256`、`RESULT PASS`，exit 0；无缺失、重复、额外文件或大小写别名。
3. 快照回归 11/11，路径/重复/`./` 别名/大小写别名/篡改/缺项反例均非零退出。
4. 逐文件裁定 4/48/204，256 行编号连续；敏感材料、第三方许可、种子边界逐项有依据。
5. 未复制任何“排除”文件；4 个 SQL 已按原始字节导入，48 个适配项仅核哈希暂存。复制审计比对 94 个仓库文件与 204 个排除项，仅 2 个 0 字节 `.gitkeep` 哈希巧合相同，未发现敏感/第三方内容被复制。

**1.3 启动与验收条件：**

1. 1.2 已勾选；Go 1.26.11 扫描 0 可达漏洞、旧镜像否定用例通过（已完成）。
2. 只处理“导入”4 项与“适配/人工合并”48 项；不得复制任一“排除”文件。4 个 SQL 已导入；48 项待适配。
3. `backend/main_test.go` 的私有地址须先替换为 TEST-NET-1；该文件尚未导入。
4. 合并问答/提示词代码时裁剪 MCP 工具桥、出题预设与 `prompts.tools` 依赖；不新增未规划业务入口；种子只用合成或已获书面授权的材料。
5. 本仓库骨架、规则、契约、锁文件、Git 历史与 `v0.0.1-skeleton` 标签不被覆盖；导入清单与账本同步更新。
6. 1.3 完成还需 Go test/vet、前端构建、契约检查及登录/班级/讲义基础回归；本轮只验证骨架，未完成上述业务回归，故 1.3 保持未勾选。

## 11. 客观证据验收点（已按证据核查）

以下由执行者按可复核证据核查，独立评审可选；括号内为证据位置。勾选表示本轮证据满足，不表示产品业务已完成。

- [x] 固定提交、tree、归档 SHA-256 与 design D1 一致；`source.zip` 被正确忽略，未进入 Git。（证据：第 2.1、2.2 节、第 9 节 17–23、32–35）
- [x] 256 个路径的字节、SHA-256、blob OID 与清单逐一一致；无缺失、重复或额外文件。（33–34）
- [x] 修正版脚本对 ZIP 路径不一致、重复路径、大小写别名明确非零退出；已用独立临时副本实测反例，并重跑原快照取得新的 `manifest.sha256` 与 256/256 输出。（33–34）
- [x] 已补充 commit/tree 与归档的独立绑定证据（Git 对象/bundle/导出命令），没有把 manifest 自报字段当成来源证明。（35）
- [x] 逐文件结论数量为导入 4、1.3 适配/人工合并 48、排除 204；每项有用途、落点、权利、敏感核查与理由。（37；第 5 节）
- [x] 未把哈希清单当成获准导入清单；只复制 4 个 SQL，未复制 48 个适配项或任何平台业务代码。（36–37）
- [x] `browser-requests.json`、`capture-panels.json`、含邀请码截图、课程 PDF、`scripts/knowledge-test.mjs` 与 `docs/verification.md` 均被排除，理由具体可核。（第 5 节）
- [x] `backend/swaggerui/**` 第三方许可与 `frontend/public/favicon.svg` 无独立许可均被识别；未把第三方权利扩展成项目授权。（第 3、5 节）
- [x] `seeds/` 只有说明文件，未被推定包含可公开材料；1.3 种子策略为合成/书面授权。（第 5 节）
- [x] Go 1.26.11 固定摘要、`GOTOOLCHAIN=local`、Dockerfile `go version` 断言与扫描退出码语义一致；未把 `toolchain` 行误写成 `local` 强制；`npm run check` 未被写成完整安全/业务门禁。（8.4、39–44、49）
- [x] `npm run security:go` 本次 exit 0，`No vulnerabilities found.`；1.26.10 的 `GO-2026-6859` 历史失败保留，未用于本次通过。（8.4、39、45）
- [x] `npm run spec:validate` 4 passed / 0 failed；1.2 已勾选，1.3 已启动首批但未勾选。（48、第 10 节）
- [x] 工作区差异不含快照 ZIP、`.env`、凭证、私有资料或无关运行数据；无提交、推送、PR 或外部消息。（32、50；最终检查见交付报告）

## 12. 证据索引

**固定来源与哈希**

- 归档：`.local/upstream/a798813/source.zip`（2026-11-18 重算 SHA-256 `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697`）
- 清单：`.local/upstream/a798813/manifest.json`（256 files；文件自身 SHA-256 `5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5`）
- 来源绑定：**已完成**；commit `a798813...` → tree `627d261...` → 256 blob → `git archive` 导出 ZIP SHA-256 与 `source.zip` 相同
- 复核脚本：`scripts/verify-upstream-snapshot.py`（支持 `--git-repo` 只读对象绑定；已复跑）
- 复核输出：本文件第 2.1、2.2 节与第 9 节 19–23、32–35；`git.verified 256/256`、`verified 256/256`、`RESULT PASS`

**权利与审查**

- 所有者确认：[upstream-authorization.md](upstream-authorization.md)
- 逐文件表：本文件第 5 节（256 行）
- 敏感信息样本：`docs/reports/evidence/browser-requests.json`、`capture-panels.json`、`01-quiz-app.png`、`第6课项目验证报告.pdf`、`scripts/knowledge-test.mjs`
- 第三方：`backend/swaggerui/LICENSE`、`NOTICE`

**Go 安全修复**

- 变更：`openspec/changes/harden-go-build-toolchain/`
- 镜像：`golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab`
- 扫描入口：`npm run security:go`
- 2026-11-18 本次复跑结果：**exit 0，`No vulnerabilities found.`，0 个代码可达漏洞**；Go 1.26.11、govulncheck v1.9.0、DB 2026-11-11。1.26.10 的 `GO-2026-6859` 失败保留为历史记录。
- 否定用例：1.26.8/1.26.10 旧镜像均在 `GO_TOOLCHAIN_MISMATCH` 处 exit 1；Docker 不可用与镜像漂移均 exit 2；受控 1.26.10 fixture 实跑可达漏洞 exit 1；分类单测 19/19。详见 [Go 复验记录](reviews/go-toolchain-verification.md)。

**本地验证**

- 2026-11-18 本次：`npm run spec:validate` 4 passed / 0 failed，exit 0；`npm run check` exit 0，26 条 JSON 日志（清除继承的 Compose 变量后）；容器内 `go test ./...` / `go vet ./...` 均 exit 0。
- `npm run check` 不含 govulncheck，不能替代安全门禁；Go 结果只覆盖当前 `backend`。
- 1.3 已导入 4 个 SQL 并建立 [导入账本](upstream-import-ledger.md)；48 个适配项、登录/班级/讲义回归、MySQL/Qdrant、真实 AI、完整质量门禁：未执行。

**本轮复核与 PR 材料**

- 上游独立复核记录：[docs/reviews/upstream-verification.md](reviews/upstream-verification.md)
- 1.3 导入与适配账本：[docs/upstream-import-ledger.md](upstream-import-ledger.md)
- 上游单主题 PR 准备：[docs/reviews/upstream-import-pr.md](reviews/upstream-import-pr.md)
- Go 单主题 PR 准备：[docs/reviews/go-toolchain-pr.md](reviews/go-toolchain-pr.md)
- Go 复验记录：[docs/reviews/go-toolchain-verification.md](reviews/go-toolchain-verification.md)
- 独立评审清单（可选，不再作为勾选前置）：[docs/reviews/codex-review-1.2-go.md](reviews/codex-review-1.2-go.md)
- **PR 未创建；未提交、推送、发布或发送外部消息。**

## 附录 A：公开远端不可达的历史证据（2026-11-04）

以下为 2026-11-04 对公开远端的只读核验结果，作为历史事实保留；它不否定本机固定快照，也不得被用来把公开 `main` 当作替代版本。

| 检查 | 实际结果 |
| --- | --- |
| `git ls-remote --heads <repo>` | 仅 `dd04c3651e6ec1782d82bd61506b91cef723cb72 refs/heads/main`，exit 0 |
| `git ls-remote <repo>` | 仅 `HEAD` 与 `refs/heads/main`；无标签或 pull ref |
| 公开历史浅克隆 | 8 个提交；逐个比对不含 `a798813fe06b0657b86e0ab84285adec2fdf2875` |
| 精确 SHA fetch | exit 128；`fatal: remote error: upload-pack: not our ref a798813...` |
| 提交页/README/归档/compare/jsDelivr | 均 HTTP 404 |
| 标签源 | HTTP 200，无标签 |
| 仓库元数据 | 公开、默认 `main`、fork 0；创建 2026-09-29，最后推送 2026-10-28 |

公开 `main` 的项目级许可证探测为 404；唯一许可证文件是 `backend/swaggerui/LICENSE` 与 `NOTICE`（Apache-2.0），只覆盖第三方 Swagger UI。该历史结论促成“不得用 `main` 替代固定提交”；本机快照取得后，内容取得问题以第 2 节的来源绑定证据为准（2026-11-18 已完成），第三方与种子问题仍按第 3、7 节处理。

## 附录 B：ACL 阻断与解除/复现记录

### B.1 上次重试的实际错误

上次执行时，任意 `pwsh` 命令在运行前失败：

```text
Error: SetNamedSecurityInfoW failed (Win32 5): grantWrite(<workspace>)
```

把工作目录改为 `C:\Users\27655\AppData\Local\Temp` 并只执行 `Write-Output "pwsh-ok"` 也同样失败，证明阻断点在“为工作区授予写权限”，不是某条命令。审批提示当时被禁用，未能申请一次非受限执行；未尝试绕过沙箱。文件写入后端仍可用，因此上一轮留下了 `tmp/.acl-probe.txt`（6 字节 `probe\n`）与 `tmp/.acl-probe-2.txt`（7 字节 `probe2\n`），随后在恢复执行的窗口内删除。

### B.2 上一轮解除与 2026-11-04 再次阻断

上一轮记录曾称工作台已设为完全访问，`git status`、Docker、Python 与 Node 均可执行。该记录只描述上一轮环境，不能证明本轮同样可用。

2026-11-04 本轮独立复核时，工作台实际为 `workspace-write`；任意 `pwsh` 命令在运行前再次失败：

```text
SetNamedSecurityInfoW failed (Win32 5): grantWrite(<workspace>)
```

错误中的工作区路径已脱敏为 `<workspace>`，保留 Win32 错误码与 `grantWrite` 语义。本轮未尝试绕过沙箱，也未申请权限升级；文件写入后端仍可用，因此完成了文档、脚本与测试的落盘修改，但 `git status`、哈希重算、Docker/Go/OpenSpec 校验均未执行。ACL 故障是工具链/环境问题，不是上游审查或 Go 扫描的通过证据；本文件把环境限制与验证结果分开记录，不把上一轮“完全访问”写成当前状态。

### B.3 2026-11-18 完全权限解除

2026-11-18 本轮工作台策略为 `danger-full-access`，审批提示禁用；`pwsh`、Git、Python 3.13.1、Node 24.21.0、npm 11.19.0、Docker 29.8.0 与 Docker Compose v5.5.1 均可执行，未再出现 `SetNamedSecurityInfoW` 错误。因此本轮完成了 `git status`、固定快照重算、Git 对象读取、反例、Go 扫描与骨架门禁。该完全权限只用于读取本机课程仓库和运行验证，没有修改课程仓库、没有提交/推送/创建 PR。Go 扫描失败是漏洞库新披露的真实结果，不是 ACL 阻断，也不是分类误报。
