# Spec Delta

## Purpose

定义生成约束与问答场景选择的行为边界，并明确真实模型快速集的执行方式与判定局限。

## ADDED Requirements

### Requirement: 引用强度约束

系统 SHALL 支持组卷请求声明 `min_source_quote_chars`；生成后复核每条证据的 `quote` 码点数，任一条短于该值即判该题位不合格，错误码 `QUOTE_TOO_SHORT`。

#### Scenario: 引用短于要求

**前置条件**：请求声明 `min_source_quote_chars=200`，材料总长不足 200 字符。
**操作**：提交组卷并等待任务收敛
**可观测结果**：每次尝试因 `QUOTE_TOO_SHORT` 被拒；三次预算耗尽后运行状态为 `failed`，不产出题目，`accepted_count=0`

#### Scenario: 引用达标

**前置条件**：请求声明 `min_source_quote_chars=10`，模型引用的原文长于 10 个码点
**操作**：提交组卷并等待任务收敛
**可观测结果**：约束复核通过，题目进入审核流程

### Requirement: 限定引用切片

系统 SHALL 支持 `forced_chunk_ids` 限定可引用切片；指定切片必须落在本次来源范围内，否则提交阶段返回 422，不得排入任务队列。

#### Scenario: 指定切片越界

**前置条件**：请求的 `forced_chunk_ids` 含一个不属于本次来源的切片 ID
**操作**：提交组卷
**可观测结果**：返回 422，不创建运行记录；提示切片不在来源范围内

#### Scenario: 指定切片合法

**前置条件**：`forced_chunk_ids` 全部来自本次来源候选
**操作**：提交组卷并等待收敛
**可观测结果**：生成的证据 `chunk_id` 落在指定集合内；越出集合时以 `EVIDENCE_NOT_FORCED` 拒绝

### Requirement: 拒绝生成材料外内容

系统 SHALL 在提交阶段拒绝 `allow_outside_material=true` 的请求，返回 422 `UNSUPPORTED_CONSTRAINT`。

#### Scenario: 请求编造

**前置条件**：请求体包含 `constraints.allow_outside_material=true`
**操作**：提交组卷
**可观测结果**：返回 422 与错误码 `UNSUPPORTED_CONSTRAINT`；不创建运行、不调用模型
