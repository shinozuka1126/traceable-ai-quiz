# Spec Delta

## Purpose

补充组卷运行在提交阶段的约束校验行为，确保不可接受的请求不会进入队列。

## ADDED Requirements

### Requirement: 提交期约束校验

系统 SHALL 在创建运行记录之前完成约束校验：拒绝位、取值范围与切片归属；任一不通过即返回 422，不写库、不排队、不调用模型。

#### Scenario: 约束合法

**前置条件**：`min_source_quote_chars=40`，`forced_chunk_ids` 均属于本次来源
**操作**：提交组卷
**可观测结果**：返回 202 与运行 ID，约束随参数快照落库

#### Scenario: 取值范围越界

**前置条件**：`min_source_quote_chars` 为 -1 或 1001
**操作**：提交组卷
**可观测结果**：返回 422，提示取值范围 0–1000

#### Scenario: 无约束

**前置条件**：请求不包含 `constraints`
**操作**：提交组卷
**可观测结果**：行为与变更前完全一致
