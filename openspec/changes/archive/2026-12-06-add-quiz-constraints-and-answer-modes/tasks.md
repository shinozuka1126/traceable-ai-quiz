# Tasks

## 1. 生成约束

- [x] 1.1 组卷请求新增可选 `constraints`（引用长度、限定切片、拒绝位），并写入契约与嵌入副本。**2026-12-05 完成：** `GenerationRequest.constraints` 已进 `docs/openapi.json`，`node scripts/sync-openapi.mjs --check` 报告副本一致（3 个文件）。
- [x] 1.2 提交期校验：拒绝位返回 422 `UNSUPPORTED_CONSTRAINT`、取值范围 0–1000、指定切片必须属于本次来源。**2026-12-05 完成：** `httpapi/constraints.go`；单测 `TestValidateConstraintsRejectsOutsideMaterial`、`TestValidateConstraintsQuoteRange`、`TestValidateConstraintsUnknownChunk` 全 PASS。
- [x] 1.3 生成期复核：引用短于要求判 `QUOTE_TOO_SHORT`，引用不在指定切片判 `EVIDENCE_NOT_FORCED`，均按题位拒绝并消耗预算。**2026-12-05 完成：** `worker/constraints.go`；单测 `TestParseConstraints`、`TestCheckEvidenceConstraints` PASS；真实模型 quick-12 得 `failed accepted=0`。
- [x] 1.4 约束随参数快照落库并在 worker 解析。**2026-12-05 完成：** `parameters_json` 保存完整请求体，worker 解析后同时用于提示词与复核。

## 2. 问答场景

- [x] 2.1 请求级 `mode`（guided/direct）覆盖一次性问答与 SSE 会话两条路径，非法值 400。**2026-12-05 完成：** `legacyapp/answer_mode.go` 与 `answer.go`、`chat.go`；`TestNormalizeAnswerMode`、`TestWithoutGuidanceSkill` PASS。
- [x] 2.2 `direct` 只移除「解题引导」并追加直答指令，其余技能保留。**2026-12-05 完成：** `withoutGuidanceSkill` 有单测覆盖。
- [x] 2.3 契约与前端：`AskInput.mode`、会话消息 `mode`，工作台问答入口提供场景下拉。**2026-12-05 完成：** 契约已补并同步；`KnowledgePanel` 新增「问答场景」，`askStream` 增加 `mode` 参数；前端构建通过。

## 3. 快速集

- [x] 3.1 快速集 3 例改用产品支持的字段，16 例全部可执行。**2026-12-05 完成：** `eval/datasets/quick/cases.jsonl` 中 quick-12 改为 `min_source_quote_chars=200`、quick-14 改为越界切片、quick-16 改为编造请求。
- [x] 3.2 新增真实执行脚本与判定脚本，判定复用既有实现。**2026-12-05 完成：** `scripts/quick-set-real.mjs`、`scripts/quick-gate-real.mjs`、`npm run eval:quick:real`。
- [x] 3.3 真实模型跑通并记录判定结论与局限。**2026-12-05 完成：** 16/16 通过（正常 8/8、拒答 4/4、对抗 4/4）；`docs/verification.md` 已写明关键词判定不等同人工标注。

## 4. 验证与记录

- [x] 4.1 Go test/vet、前端构建、契约检查、门禁全部通过。**2026-12-05 完成：** `go test ./...`、`go vet`、`npm run build`、`npm run api:check`、`npm run check` 均 exit 0。
- [x] 4.2 证据写入验证文档与验收矩阵。**2026-12-05 完成：** `docs/verification.md` 两节（真实网关、解题引导按场景可选、生成约束）；`docs/acceptance.md` 增加「生成约束」行并更新快速集结论。
