# Spec Delta

## Purpose

补全重点覆盖与「预览 → 确认」换题涉及的契约字段与端点。

## ADDED Requirements

### Requirement: 重点与覆盖字段

系统 SHALL 在契约中声明：`GenerationRequest.focus_points`（1–10 项，每项 1–50 字）、`PaperDetail.focus_points`、`PaperDetail.coverage`（含 `point`、`item_ids`、`covered`），以及每个题目的 `focus_points` 反查标签。

#### Scenario: 契约与实现一致

**前置条件**：字段已实现
**操作**：运行契约一致性测试
**可观测结果**：`docs/openapi.json` 与路由表双向一致，嵌入副本未过期

### Requirement: 换题预览与确认端点

系统 SHALL 提供两个端点：

- `POST /api/classes/{class_id}/quiz/papers/{paper_id}/items/{item_id}/replacement-previews`：请求体含 `focus_point`，返回 201 与 `preview_id`、`old`、`new`、`sources`、`expires_at`；
- `POST /api/classes/{class_id}/quiz/papers/{paper_id}/items/{item_id}/replacement`：请求体含 `preview_id`、`expected_version`、`expected_revision`、`reason`，返回 200 与更新后的题目。

两个端点都必须声明 401/403/404/409/422/503 响应。

#### Scenario: 预览返回可对比内容

**前置条件**：题目未发布、有可用重点
**操作**：调用预览端点
**可观测结果**：201；`old` 含当前题干与答案，`new` 含候选题干与答案，`sources` 含引用原文片段与定位

#### Scenario: 应用过期草稿

**前置条件**：预览已过期
**操作**：调用应用端点
**可观测结果**：409 `PREVIEW_EXPIRED`；题目不变
