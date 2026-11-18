# 基础平台架构（任务 1.3 受控适配）

日期：2026-11-18。本文只描述已经落地的代码，不把任务 1.4 之后的目标拓扑写成现状。

## 1. 进程与目录

```text
backend/cmd/api/                       骨架入口：配置、JSON 日志、健康入口、迁移、基础平台路由
backend/cmd/worker/                    知识库索引 worker，复用同一数据库与 Qdrant 配置
backend/internal/transport/httpapi/    骨架公开入口与业务路由委派、请求号/日志
backend/internal/platform/legacyapp/   从固定上游受控适配的基础平台实现
backend/internal/platform/config/      外置配置与严格校验
backend/migrations/                    SQL 与可重入迁移执行器（Go 包）
frontend/src/App.tsx                   登录态外壳
frontend/src/api/client.ts             本站 /api 客户端与 SSE 读取
frontend/src/features/{auth,classes,handouts,knowledge}/
```

`legacyapp` 是**兼容适配层**，不是新领域。它保留上游以 `App` 为中心的 handler/服务实现，便于在任务 1.3 先验证登录、班级、讲义、知识库与问答；工具桥、Swagger UI、出题预设已删除。任务 3 之后的新领域必须按 `handler → application/domain → repository/gateway` 分层实现，不能继续向该包堆叠新业务。

## 2. 请求路径

```text
浏览器 → nginx(web) → /api → api
api → MySQL（正文、权限、会话、任务/代次）
api → Qdrant（向量与标识 payload）
api/worker → 课程网关（嵌入、对话）
```

- 公开运维入口只有 `GET /health`、`GET /api/health`、`GET /api/openapi.json`；健康只表示进程可访问。
- 业务路由由 `httpapi` 先记录请求号与状态，再委派给 `legacyapp`；未命中的 `/api/*` 仍返回骨架的 401 语义。
- 浏览器只访问本站 `/api`；网关地址与密钥只从服务端环境读取。
- SSE 经 `statusWriter` 透传 `Flush`，nginx 对 `/api/` 关闭 `proxy_buffering` 与 `proxy_request_buffering`。

## 3. 启动与迁移

- 配置 `DATABASE_URL` 为空时，api 只启动骨架入口；配置后启动迁移、基础平台路由与管理员引导。
- 迁移在命名锁内按文件名顺序执行，记录文件 SHA-256 与逐语句结果；重复列/外键只有定义核验一致才跳过。
- api 与 worker 都可能执行迁移；`GET_LOCK` 串行化，Qdrant 集合创建的 409 会重新读取并核验维度。
- 本机验收端口：api `18081`，MySQL `13306`（ngram=2）与 `13307`（ngram=3 负例），Qdrant `16333`；均为隔离容器，不代表 Compose 默认拓扑。

## 4. 当前边界

- 五服务 Compose、健康/就绪探针、功能开关矩阵仍属任务 1.4，未在本批勾选。
- 出站域名白名单、租约/幂等/发布事务等仍按任务 4、6 实施；本批只验证已有 worker 索引链路。
- 旧平台错误体为 `{"error":"..."}`，骨架运维入口为 `{"code","message","request_id"}`；两者都在 `docs/openapi.json` 中分开声明，尚未统一。
