# 知识库基础链路（任务 1.3 受控适配）

日期：2026-11-18。范围仅限已适配并验证的索引、检索、原文回表与站内问答；出题、评测和工具桥不在本批。

## 1. 权威与副本

- MySQL 是讲义正文、切片正文、权限、班级关系、代次与任务的权威。
- Qdrant 只存向量、`class_id`、`handout_id`、`generation_id`、`ordinal` 等标识类 payload；召回后必须回 MySQL 复核班级、代次与正文。
- 向量库残留点、过期代次、跨班点不会仅凭 Qdrant 结果返回。
- 网关不可达时，关键字检索仍可工作；向量/混合检索明确返回 503，不伪装成空结果。

## 2. 表与迁移

| 表 | 作用 |
| --- | --- |
| `knowledge_profiles` | 嵌入模型、维度、预处理版本与唯一活动配置 |
| `knowledge_documents` | 讲义索引状态与活动代次 |
| `knowledge_generations` | 同一内容/策略的可复现代次，记录请求策略与实际策略 |
| `knowledge_chunks` | 切片正文、Unicode 码点区间、定位 JSON、ngram 全文索引 |
| `knowledge_jobs` | 排队、租约、重试与完成状态 |

- `backend/migrations/000_base.sql` 至 `003_...sql` 保持上游原始字节与来源哈希。
- `002_chunk_note.sql` 的两条 `ADD COLUMN` 由 `backend/migrations` 执行器按 `information_schema` 核验列类型、可空性与默认值；不一致时失败，不吞掉重复列错误。
- `001` 的活动代次外键在重复执行时核验列、引用表/列与 `ON DELETE SET NULL`。
- 已应用文件哈希被改动时返回 `MIGRATION_CHECKSUM_MISMATCH`；逐语句结果支持 002 部分执行后的受控重入。
- MySQL DDL 隐式提交，因此恢复优先使用“核验后重入”；破坏性回滚不在本批提供，升级前必须备份。

## 3. 切片与定位

- 字符区间使用 Go rune / Unicode 码点，0 起始、左闭右开；不使用 UTF-8 字节或 UTF-16 下标。
- 定位类型为 `page`、`slide`、`line`、`paragraph`，`label` 为中文可读文本；DOC/PPT 转换提取时 `converted=true`。
- 切片策略 `window`、`separator`、`heading`；请求策略与实际策略都落库，回退原因写入 `chunk_note`。
- 中文全文检索要求 MySQL 启动参数 `ngram_token_size=2`；不满足时 api/worker 在启动阶段失败。

## 4. 运行与验收命令

本机隔离验收使用真实 MySQL 8.4 与 Qdrant：

```powershell
$env:MYSQL_MIGRATION_TEST_DSN='teaching:...@tcp(host.docker.internal:13306)/migration_probe?parseTime=true&loc=UTC&charset=utf8mb4'
$env:MYSQL_TEST_DSN='teaching:...@tcp(host.docker.internal:13306)/teaching?parseTime=true&loc=UTC&charset=utf8mb4'
$env:QDRANT_TEST_URL='http://host.docker.internal:16333'
docker run --rm -v "${PWD}\backend:/src" -w /src golang:1.26.11-alpine@sha256:ecb67f... sh -c "go test ./... -count=1"
```

站内回归使用 `scripts/regression-platform.mjs`、`scripts/regression-knowledge.mjs`、`scripts/regression-dependency.mjs`，网关替身为 `scripts/task13-gateway-stub.mjs`（仅合成文本，无真实密钥）。

## 5. 未完成

- Qdrant 集合的就绪探针、备份/重建演练与删除清单属后续任务。
- 网关出站白名单、模型版本冻结与提示词不可变版本仍属任务 4。
- 真实课程网关与真实模型质量未在本批验证；本批只验证协议、流式行为与降级。
