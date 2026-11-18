# 任务 1.3 导入与适配账本

日期：2026-11-18（Asia/Shanghai）。本文件记录任务 1.3 受控导入与适配的实际结果：4 个 SQL 原字节导入、48 项已按本仓库边界适配/合并落地、204 项排除；48 个上游源文件副本保留在 `tmp/` 供核验，不代表“待适配”。不把未完成或未验证的项写成通过。

## 1. 来源与范围

- 固定提交：`a798813fe06b0657b86e0ab84285adec2fdf2875`
- Git tree：`627d2613f5de6bc038ca98837a0704226ff699c0`
- 归档：`.local/upstream/a798813/source.zip`，SHA-256 `5145d9c81814447dc60ca96cfa94d3dff0cd14e09be2cc73a92d1d85e86d4697`
- 清单：`.local/upstream/a798813/manifest.json`，文件自身 SHA-256 `5543f3c5e1f9cf39d4b342a4dbd38eea68ef1e3cd52f2a80b22bd3828bf9d0b5`
- 裁定：导入 4、1.3 适配/人工合并 48、排除 204，合计 256；逐文件表见 [docs/upstream.md](upstream.md) 第 5 节。
- 本批导入 4 个“导入”SQL 的原始字节，并把 48 个“适配/人工合并”文件核哈希后逐项适配/合并到本仓库；上游源文件副本另存于被忽略的 `tmp/` 供核验。未复制任何“排除”文件，未整体覆盖本仓库。
- 48 项的实际落点、取舍与验证见第 3 节；第 4 节为本批结论。第 3 节的“来源 SHA-256/字节”指上游源文件，不是本仓库落地文件的哈希。

## 2. 已导入（4）

| # | 上游路径 | 本仓库落点 | 字节 | SHA-256（源=目标） | 状态 | 说明 |
| ---: | --- | --- | ---: | --- | --- | --- |
| 76 | `backend/migrations/001_knowledge.sql` | `backend/migrations/001_knowledge.sql` | 6258 | `0d0d2ec2fd8e2bcf88b838c2e719bb0d9a6376cd52fa2be34bd844e26e6e691a` | 已导入，哈希一致 | 原始字节复制；未改 SQL |
| 77 | `backend/migrations/002_chunk_note.sql` | `backend/migrations/002_chunk_note.sql` | 346 | `1545713361ac8cbf4bcf4ef71b1fe51f06c62754c84a1f3b2bcc3f31a2cbc815` | 已导入，哈希一致 | 原始字节复制；未改 SQL |
| 78 | `backend/migrations/003_prompt_skills_and_sessions.sql` | `backend/migrations/003_prompt_skills_and_sessions.sql` | 3439 | `1830ec3ab711e2cc72fb20018b600c8a8940832cc7e8a53e6a0b6039628f9a2b` | 已导入，哈希一致 | 原始字节复制；未改 SQL |
| 89 | `backend/schema.sql` | `backend/migrations/000_base.sql` | 2853 | `dc4e5a4a802d91aaf56900320e5e8e1523bed2fa946231d966c8bed8daa42e77` | 已导入，哈希一致 | 原始字节复制为 000_base.sql |

导入命令从固定归档逐条读取并写入目标文件；导入后重新计算目标文件 SHA-256，4/4 与清单一致。目标文件是只追加的新文件，未覆盖既有迁移（此前 `backend/migrations/` 不存在）。

## 3. 48 项适配结果（2026-11-18）

下表保留每项的来源 SHA-256 与字节数，并补记实际落点、保留/裁剪与验证结果。`已适配`表示代码或文档已按本仓库边界落地；`受控不复制`表示经裁定不导入上游文件，但已完成本仓库等价处理。没有复制任何“排除”项。

| # | 上游路径 | 实际落点 | 字节 | SHA-256 | 处理与取舍 | 验证 |
| ---: | --- | --- | ---: | --- | --- | --- |
| 8 | `.env.example` | `.env.example`（合并） | 1578 | `19487258093c5f23eb83acd6abdca510a4ff9066835e4bca9264caf7f6266517` | 保留骨架端口/镜像/健康变量，新增 DATABASE_URL、管理员、知识库与网关占位；不写任何真实密钥。MCP/工具变量未导入。 | compose config 解析通过；缺失 DATABASE_URL 时骨架入口仍启动。 |
| 54 | `backend/answer.go` | `backend/internal/platform/legacyapp/answer.go` | 9709 | `bc348f793e785ef26463d0796e9142277248e547d0081b33bef68357f24ba1e9` | 保留检索→回表→引用校验；移除 quiz 应用分支；错误体沿用旧平台 `{error}`。 | `go test ./...` 通过；问答回归 200 且 citations=1。 |
| 55 | `backend/answer_test.go` | `backend/internal/platform/legacyapp/answer_test.go` | 16882 | `ebf415f5e9a5af249f35e226bb9fe03cf8cae0e9244348457d24e6ffed273926` | 随实现移植；依赖真实 MySQL/Qdrant 的用例按环境启用。 | 真实 MySQL/Qdrant 下通过；网关错误用本地替身覆盖。 |
| 56 | `backend/apidoc.go` | 已删除；由 `backend/internal/transport/httpapi` 提供 `/api/openapi.json` | 3459 | `9d7bb01cb6079db9c104bbc4bd1534d3419a9d0915516c835eb7d184a45f091c` | 不导入 Swagger UI 与第三方静态资源；契约改由骨架嵌入自有 `openapi.json`。 | `npm run api:check` exit 0；契约测试双向覆盖 40 个操作。 |
| 57 | `backend/apps.go` | `backend/internal/platform/legacyapp/apps.go` | 3245 | `407c2864566df9e22e74c75389d7396161c161e4239552f7a9c68ac241c09f8b` | 只保留 qa 应用；删除 quiz 出题预设与任务模板。 | 应用清单回归只含 qa；未知应用 400。 |
| 58 | `backend/apps_test.go` | `backend/internal/platform/legacyapp/apps_test.go` | 5171 | `51dfe45294ea4b3cee73f987ec223de7e2ede607b82fcb8e95d801ad7c790d5e` | 删除 quiz 模板与工具编排断言，保留应用清单与模板渲染。 | `go test` 通过。 |
| 59 | `backend/auth.go` | `backend/internal/platform/legacyapp/auth.go` | 4984 | `d1549a7485033249ec73b6f08aa61fda93c072192384af6d7792e954eac0120d` | 保留注册/登录/令牌/退出；接骨架配置、Cookie 与同源判定；未直接覆盖骨架。 | 登录/令牌/退出回归 6 项通过；令牌撤销后 401。 |
| 60 | `backend/chat.go` | `backend/internal/platform/legacyapp/chat.go` | 15414 | `3f11ed5e2ec4abe8fb09c1343649227ba7ed07fbab403b1419c9b5846b0e2f43` | 保留会话与真实 SSE；删除 candidateTools/runChatWithTools/tool 事件；用户消息先落库。 | SSE 6 个 delta、citations、done=complete；消息落库。 |
| 61 | `backend/chat_test.go` | `backend/internal/platform/legacyapp/chat_test.go` | 19205 | `dea796eeb25531485a71314d914afa96eb5a96ba286a8acb058e14b5e3494fc4` | 随实现删除工具编排用例；保留会话隔离、打断与引用用例。 | 真实 MySQL/Qdrant 下通过。 |
| 62 | `backend/chunk.go` | `backend/internal/platform/legacyapp/chunk.go` | 9271 | `e849a0b170f8417b6c5b1deb95f379487c76ae0f25a920233cd69b86f204ccbc` | 按 rune/Unicode 码点切片与定位；保留 window/separator/heading 与回退说明。 | chunk/worker 单测通过；真实索引 strategy=window。 |
| 63 | `backend/classes.go` | `backend/internal/platform/legacyapp/classes.go` | 8909 | `b8e3451f6c0c9e0e80d2b8db70cefef8f8e203ef077709440e9fff6f2ba8c640` | 保留班级 CRUD、成员、归档与逐班授权；返回 403/404 语义。 | 班级/成员/跨班回归通过。 |
| 65 | `backend/db_test.go` | `backend/internal/platform/legacyapp/db_test.go` | 31791 | `70d04c4871cc3a5f9fbd4fa0a76108f33449c6416a1d0d9b6fed0887b8091a9b` | 测试夹具改用本仓库 migrations 包；隔离 DSN/Qdrant 集合；删除对旧 main.go 的引用。 | 真实 MySQL/Qdrant 下 `go test ./...` 通过。 |
| 66 | `backend/gateway.go` | `backend/internal/platform/legacyapp/gateway.go` | 14500 | `a6b1fcb6c3ea311959f903dd0ba32eada84bfc36b3729234bf431adfc98235bd` | 保留 OpenAI 兼容嵌入/流式客户端与超时；工具调用类型未接线。出站域名白名单仍属任务 4.3。 | 网关替身流式/嵌入通过；网关停止时语义检索 503。 |
| 67 | `backend/gateway_stream_test.go` | `backend/internal/platform/legacyapp/gateway_stream_test.go` | 5644 | `c84731a9bfda3a0bdbaa946ed8876e20d822564cf935c4b4fc2a1713d32ddadb` | 随 gateway 移植；替身不含真实密钥。 | 通过。 |
| 68 | `backend/go.mod` | `backend/go.mod` | 170 | `08056f7c894db633978bbc2395b6fd8dfed5931fa096163f88de00121233c206` | 保留本仓库 module、go 1.26.0 与 toolchain 1.26.11，只合并 mysql/crypto 依赖。 | 固定 Go 1.26.11 镜像内 build/test/vet 通过。 |
| 69 | `backend/go.sum` | `backend/go.sum` | 505 | `80eff4e0a002f639c726554dda30a2e0fcf8fe7e4df38c7e6c343b0637de7b2e` | 与合并后的依赖同步，不覆盖本仓库其他校验和。 | `go build ./...` 通过；security:go 通过。 |
| 70 | `backend/handouts.go` | `backend/internal/platform/legacyapp/handouts.go` | 8439 | `f56e8262a064d189a6436475f945176680463aca42f9230e4ba8be241d911f19` | 保留上传/下载/删除与班级成员/教师逐资源授权；文件写私有上传目录。 | 上传/下载/跨班 403/删除/删除后 404 回归通过。 |
| 71 | `backend/handouts_test.go` | `backend/internal/platform/legacyapp/handouts_test.go` | 2567 | `8d1191bf8e52acf3443f5acc89f7e33a7a665f0564947f0afc3b110ce3c40c43` | 随实现移植，使用临时目录与合成文本。 | 通过。 |
| 73 | `backend/knowledge.go` | `backend/internal/platform/legacyapp/knowledge.go` | 25048 | `d812812f9b51a5cc94bf2d075c0db0163bf29c2d9e590367112fb357d9936de3` | MySQL 正文/代次/权限为权威；Qdrant 召回后回表；关键字不调用网关。 | 关键字/向量/混合检索、原文回表、越班 403 通过。 |
| 74 | `backend/main.go` | `backend/internal/platform/legacyapp/app.go` + `backend/cmd/api/main.go` + `backend/migrations` | 17161 | `4d9674b43d83b6b85f2bc49119d3abe80b33efaffc78a52300ecac4b21ca8686` | 不覆盖骨架入口：保留配置/JSON 日志/健康/优雅停机；新增数据库启动、迁移与业务路由委派。 | api 容器启动、迁移 4 文件、健康与业务请求通过。 |
| 75 | `backend/main_test.go` | `backend/internal/platform/legacyapp/main_test.go` | 2385 | `24a3b964e00623eb447ac03039b98f6cdcdd311c8aaae75f16e7178733036cbb` | 真实网络地址替换为 TEST-NET-1 `192.0.2.20`；同源边界用例保留。 | 通过。 |
| 81 | `backend/openapi_test.go` | `backend/internal/platform/legacyapp/openapi_test.go` + `backend/internal/transport/httpapi` 测试 | 7136 | `151459f195f85a5b8775332f6fb57361d643f53cb301f75546a8ce94870f9173` | 改写为本仓库契约与 40 个操作的双向检查、鉴权、路径参数与副本一致性。 | 通过；副本不一致会失败。 |
| 83 | `backend/prompt_api.go` | `backend/internal/platform/legacyapp/prompt_api.go` | 12762 | `6ae859c473556ab73177cd2acbe34aec42ce917e858f1d42e1bb52d0c780922d` | 保留提示词/技能管理，删除 tools 列与 normalizeSkillTools。 | 角色/覆盖/停用用例通过。 |
| 84 | `backend/prompt_api_test.go` | `backend/internal/platform/legacyapp/prompt_api_test.go` | 12961 | `1b17b3f9d1264a4ae0efcbe0bd89aa6480d42da1653fa756694a7f79f07df452` | 随实现删除工具引用断言。 | 通过。 |
| 85 | `backend/prompts.go` | `backend/internal/platform/legacyapp/prompts.go` | 8416 | `33f5df729327e564b362d6be273ab8a7e7b8ebe2a938e9304bfd0abd9a7c8fa7` | 保留平台/班级提示词与技能合并；删除 tools 读取与工具合并。 | 平台提示词幂等写入、技能生效用例通过。 |
| 86 | `backend/prompts_test.go` | `backend/internal/platform/legacyapp/prompts_test.go` | 8888 | `896736a6b451b6504b644128b74740443f9310b3a85a4f58eb5cbc757e7d66f9` | 迁移幂等改为调用本仓库 migrations 包；删除工具断言。 | 通过。 |
| 87 | `backend/qdrant.go` | `backend/internal/platform/legacyapp/qdrant.go` | 6711 | `652c361388bec2cd6fd2ee892323599964baaac8a0f423006211c4981770251f` | 保留集合/upsert/search/删除；新增 409 并发建集合后的维度复核。 | 真实 Qdrant 通过；api/worker 并发启动不再 409 失败。 |
| 88 | `backend/routes.go` | `backend/internal/platform/legacyapp/routes.go` | 4352 | `6fc09fe32335298f6eddf3f13391833dd1b6b4f085a90a61229cc5953d9ad672` | 保留 37 个基础业务操作；删除 Swagger、health/openapi 重复路由与 12 个工具桥操作。 | 契约双向覆盖 40 个操作（含 3 个运维入口）。 |
| 90 | `backend/seeds.go` | `backend/internal/platform/legacyapp/seeds.go` | 5383 | `a8ae26439ea2182afcf3ebc282bf68c8e213a982b31603e467903dc53edd77bc` | 保留受控种子导入机制；默认关闭，未导入任何课程材料。 | SEED_ENABLED=false；回归未使用种子。 |
| 91 | `backend/skill_import.go` | `backend/internal/platform/legacyapp/skill_import.go` | 5103 | `bab238b8e3e5498ee679770031f89c3a2a84ae1e16dc1aea2667047b09ae6e8c` | 保留 md/json 解析与大小限制；删除 tools 解析与工具校验。 | 技能上传/非法类型/未闭合 front-matter 用例通过。 |
| 99 | `backend/token_test.go` | `backend/internal/platform/legacyapp/token_test.go` | 9165 | `96e7f1b00ba7dcd058ad597bfa2a665dd964ed06fdefec47ed3edcffa63ac8f2` | 随认证移植；覆盖签发/过期/撤销/同源边界。 | 通过。 |
| 107 | `backend/worker.go` | `backend/internal/platform/legacyapp/worker.go` + `backend/cmd/worker/main.go` | 20288 | `a2b5671453dd165583d98ba1d2a33f642d1d377cdf85d52e78fdd5d6c263d611` | 保留领取/租约/重试/发布/代次清理；新增独立 worker 入口与上传目录配置。 | 真实 MySQL/Qdrant 下索引 ready；worker 与 api 并发启动通过。2026-11-18 浏览器轮修复 worker 公共配置注入与标准日志 JSON 重定向后再次启动、索引成功。 |
| 108 | `backend/worker_test.go` | `backend/internal/platform/legacyapp/worker_test.go` | 17979 | `c9a7676063db8aa1dc5658f7ad76b396f7e568694bbe7c6b4e6b3ca8d3e98b52` | 保留文本/Office 提取与切片单测；容器格式验收按 FORMAT_CHECK_DIR 跳过。 | 通过；格式容器验收未执行。 |
| 109 | `compose.yaml` | `compose.yaml`（platform profile） | 5441 | `e74a602159cbc54a48c20a0b4c53157b1f5f3e40ca7a154d368ee0dc47424325` | 保留 api/web 默认骨架；新增 mysql/qdrant/worker 三服务与 uploads 卷，放在 `platform` profile，不复制 mcp-demo/上游端口。依赖等待与探针归任务 1.4；2026-11-18 补齐 worker 复用配置校验器所需的 `API_LISTEN_HOST` 与 HTTP 超时注入。 | 默认与 platform 两种 `docker compose config` 均 exit 0；默认 profile 不启动数据库；本轮 platform profile 下 worker 启动并完成索引。 |
| 110 | `docs/api.md` | `docs/api-contract.md`（参考） + `docs/openapi.json`（权威） | 15626 | `c079d86686bae5586609607a80ecfb998aa837ab173dd61f237233e799185b74` | 不复制上游旧错误码；以本仓库契约为唯一机器契约，保留基础认证/班级/讲义/知识库路径。 | `api:check` 与契约测试通过。 |
| 111 | `docs/architecture.md` | `docs/architecture.md`（新建） | 5240 | `c69e9618731cea895f2c4a141ee524354e0af85455ace8fe63b19bdd9ea307f9` | 只写已落地分层与兼容层边界；不引入工具桥架构。 | 文档与代码路径核对通过。 |
| 112 | `docs/knowledge-base.md` | `docs/knowledge-base.md`（新建） | 18625 | `7c9dd82ac080f32d19383f7d11278e460e2a7e27ab441001815da68014990ebf` | 保留 MySQL/Qdrant/切片/代次事实，更新为本仓库端口、命令与迁移器。 | 与真实链路回归一致。 |
| 113 | `docs/openapi.json` | `docs/openapi.json` + `backend/internal/transport/httpapi/openapi.json` | 88941 | `bb36a29b5e0b3cc646c9a94bcb7556818962db0f3303d669897fa634f3040449` | 合并 37 个业务操作与 3 个运维入口；删除工具桥、Swagger、quiz 枚举；补充错误与路径参数。 | 双向覆盖、鉴权、路径参数、副本一致均通过。 |
| 131 | `frontend/index.html` | `frontend/index.html` | 380 | `bf285e1c435f1d7666f8b3f0f6e63052b6a007b06eddbe9ef7de4a684772fd5e` | 保留中文标题、挂载点与模块入口；标题改为“基础平台”。 | 生产构建通过。 |
| 132 | `frontend/nginx.conf` | `backend/cmd/web-log/nginx.conf.tmpl`（实际落点） | 1156 | `7693daf8b893f51bbd8102ecd138d8d6160d214ec96f9b88e3f65950e615ed4d` | 保留本站 /api 代理与 JSON 错误适配；补 51m 上传上限、安全头、SSE 不缓冲与 300s 读超时。 | SSE 响应头 `X-Accel-Buffering=no`；容器检查走 web 时待 1.4 完整复验。 |
| 133 | `frontend/package-lock.json` | `frontend/package-lock.json`（未改） | 63019 | `4ebc39dca44b001ea515649c9f19de476c4c5040e017f47444e5809fbed98ec4` | 本批未新增前端依赖；保留现有 React/Vite 锁文件，不把上游 63KB 锁整体覆盖。 | `npm ci`/`npm run build` 通过。 |
| 134 | `frontend/package.json` | `frontend/package.json`（保留并补 dev 脚本） | 574 | `678c7dd78eca67a5b7b74fe9696090a1a404f38d6526c2f788b0ab7f08dd3ca7` | 不引入 lucide 等未使用依赖；保留版本与 build，补 `dev` 供本地浏览器回归。 | `npm run build` 通过。 |
| 136 | `frontend/src/api.ts` | `frontend/src/api/client.ts`（新建） | 9602 | `93b83b3747d2daadf874769e5e40c32ed1d35cf569c4e2a0321679302893091a` | 按本仓库错误体、请求号和 SSE 事件重写；只保留基础平台接口。 | 类型检查/构建通过；2026-11-18 浏览器与 API 回归使用该客户端，业务错误可显示 `request_id`。 |
| 137 | `frontend/src/main.tsx` | `frontend/src/App.tsx` + `features/{auth,classes,handouts,knowledge}`（拆分） | 108898 | `d44835761f2dea9dc946e93983a295ec375548780cd0856f58f05c70f9e7aa10` | 不整体复制 108KB 单文件；按 features 拆分，保留登录/班级/讲义/知识库，删除工具桥与出题入口。 | TypeScript strict 构建通过；2026-11-18 浏览器回归覆盖登录、班级详情、讲义上传/下载、成员、知识库索引/检索/原文。 |
| 138 | `frontend/src/styles.css` | `frontend/src/style.css` | 41480 | `aca029246111d5064c40e18f363e8b1ed4399e7f28f7a5d384f511da7dca97e3` | 按本仓库 token 重写白底红色强调、四状态、表格/表单与 375/768/1440 响应式；不整体覆盖。 | 构建通过；2026-11-18 浏览器回归在 1440/768/375 px 记录无水平溢出。 |
| 139 | `frontend/tsconfig.json` | `frontend/tsconfig.json`（保留） | 358 | `9157c23d656172edf105eb929b2816d6e44c126ddaff1d25ff295e6d1373c09c` | 保留 strict、Bundler 与 noEmit；不合并上游路径假设。 | `tsc --noEmit` 通过。 |
| 140 | `frontend/vite.config.ts` | `frontend/vite.config.ts`（新建） | 396 | `358419957b01a13738f57ca587e8bd6a5df9777d2dfc1d3a4d6ab240f5c2d554` | 只增加本机 dev 的 /api 代理到 18081 与固定端口；不引入上游端口假设。 | Vite 构建通过；dev 代理用于浏览器回归。 |
| 253 | `scripts/setup.ps1` | `scripts/setup.ps1`（新建） | 1071 | `5c3d13074a651d607f8a3ea40558febc6c3e3e16f4c56d13426724735240dd3a` | 只在 .env 缺失时创建，生成随机 DB/管理员口令，不覆盖既有 .env；不写真实网关密钥。 | 脚本静态检查；未在已有 .env 的当前工作区执行覆盖。 |

## 4. 本批验证与结论（2026-11-18）

- 来源与选择集：归档/清单 SHA-256 与 256 项校验通过；4 个导入 + 48 个适配共 52 项哈希 52/52；204 个排除项未复制。复制审计（`tmp/task13-20261118/40-copy-audit.log`）重新哈希仓库 150 个文件，排除项仅 2 个 0 字节 `.gitkeep` 巧合相同，导入项 4/4 预期匹配。
- 4 个 SQL 保持原始字节：`000_base` `dc4e5a4a...`、`001` `0d0d2ec2...`、`002` `15457133...`、`003` `1830ec3a...`，与本表一致。
- 迁移：`go test ./migrations` 在真实 MySQL 8.4（ngram=2）通过空库、重复、并发、002 部分恢复、001 外键恢复、列定义漂移失败、已应用文件篡改失败与 ngram=3 拒绝。
- 后端：固定 Go 1.26.11 容器内 `go test ./...` 与 `go vet ./...` exit 0；真实 MySQL/Qdrant 下登录/班级/讲义 26/26、知识库/SSE 30/30、依赖不可达 7/7。
- 前端：`tsc --noEmit` + Vite 构建通过；Playwright 在 1440/768/375 px 验证登录页、探测失败/重试、无水平溢出与无控制台异常。
- 浏览器补齐（2026-11-18 本轮）：`npm run test:browser` exit 0，35/35 检查通过；覆盖登录、班级列表/详情/成员、讲义非法上传与 503 重试、上传后浏览器下载逐字节比对、知识库索引/ready/关键字与向量检索/原文回表/原讲义下载，以及未登录 401、跨班 403、不存在 404、跨班无正文泄露和网关不可达 503/恢复重试。
- 业务错误请求号（2026-11-18 本轮）：`legacyapp` 业务错误响应补回外层 `X-Request-ID`；非法上传等页面错误现在显示可关联的请求号。
- 契约与规约：`npm run api:check` exit 0；`npm run spec:validate` 4 passed / 0 failed；`npm run check` 在清除继承 Compose 环境变量后 exit 0（27 条 JSON 日志，仅骨架门禁）。
- 安全：`npm run security:go` 在 Go 1.26.11 + govulncheck v1.9.0 + DB 2026-11-11 下 exit 0，`No vulnerabilities found.`，0 个代码可达漏洞；本轮未新增依赖，安全扫描为上一轮记录，未替代本轮 Go/MySQL 回归。
- 证据索引更正：不存在的 `03-git-archive.log` 已从 `docs/verification.md` 和 `docs/reviews/upstream-verification.md` 移除；归档产物为 `tmp/acceptance-20261118/git-archive-a798813-lf.zip`（SHA-256 `5145d9c8...`），本轮新命令日志为 `tmp/task13-20261118/03-git-archive-rerun.log`。
- 结论：任务 1.3 按本轮证据勾选。真实课程网关/模型质量、五服务 Compose 完整 up 与 nginx 端到端 SSE、FORMAT_CHECK_DIR 容器格式验收、出站白名单与发布事务仍为后续任务阻断，未写成通过。

## 5. 剩余阻断与后续动作

1. 真实课程网关：配置 `GATEWAY_BASE_URL`、`EMBEDDING_MODEL`、`CHAT_MODEL` 与服务端密钥后，复跑 `scripts/regression-knowledge.mjs`；当前只用合成替身验证协议/流式/降级，不代表真实模型质量。
2. 五服务 Compose 与 nginx：`docker compose --profile platform config` 已通过，但完整 `up --build --wait`、api/worker 依赖等待、就绪探针与经 web 的 SSE 属任务 1.4；当前不能宣称部署验收通过。
3. 格式解析：设置 `FORMAT_CHECK_DIR` 后复跑 worker 的 PDF/DOC/DOCX/PPT/PPTX 用例；本批只有文本/Office ZIP 单测与容器外跳过记录。
4. 任务 4/6：网关出站域名白名单、租约/幂等、发布快照与并发锁协议仍按原任务实施；`legacyapp` 不得继续承载新领域代码。

## 6. 保护声明

- 未修改 `.local/upstream/a798813/source.zip`、`manifest.json`、本机课程仓库或 `v0.0.1-skeleton` 标签。
- 未复制 `backend/swaggerui/**`、课程 PDF、运行截图/请求、`scripts/knowledge-test.mjs`、上游 `docs/verification.md`、MCP 工具桥或任何“排除”项。
- 未提交、推送、发布、创建 PR 或发送外部消息；48 个上游源文件副本仍位于被忽略的 `tmp/` 供核验，不进入 Git，也不表示待适配。
