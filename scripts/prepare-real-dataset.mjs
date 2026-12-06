// 把 eval/datasets/quiz 的合成数据集映射到真实讲义与真实切片，并跑一次完整评测。
//
// 做法：上传三份讲义 → 建索引 → 用「答案关键词」检索定位承载该事实的切片 →
// 生成映射后的 JSONL → 导入 → 创建评测运行 → 输出指标。
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'

const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const adminUser = process.env.ADMIN_USERNAME ?? 'admin'
const adminPass = process.env.ADMIN_PASSWORD ?? 'adminpass123'
const suffix = `${Date.now().toString(36)}`

async function call(method, path, { token, body } = {}) {
  const response = await fetch(`${base}/api${path}`, {
    method,
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  const text = await response.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch { /* 非 JSON */ }
  return { status: response.status, json, text }
}
const login = async (u, p) => (await call('POST', '/auth/token', { body: { username: u, password: p } })).json?.token

const adminToken = await login(adminUser, adminPass)
const teacherName = `ds${suffix}`.slice(0, 32)
await call('POST', '/admin/teachers', { token: adminToken, body: { username: teacherName, name: '数据集教师', password: 'verify-teacher-pass' } })
const token = await login(teacherName, 'verify-teacher-pass')
const classroom = await call('POST', '/classes', { token, body: { name: `评测数据班 ${suffix}`, description: '' } })
const classID = classroom.json.id

const materials = {
  'synthetic-osi-1': `网络分层与传输

OSI 参考模型共有七层，从下到上依次是物理层、数据链路层、网络层、传输层、会话层、表示层与应用层。分层的目的在于把复杂的通信问题拆成若干可独立演进的子问题。

OSI 第三层是网络层，负责路由与转发。网络层根据目标地址选择路径，把数据包从源主机送到目的主机，典型协议是 IP。数据链路层只负责相邻节点之间的传输。

传输层提供端到端可靠性。TCP 与 UDP 的主要区别在于 TCP 面向连接、提供可靠传输，UDP 无连接、不保证可靠与顺序。DNS 与 QUIC 都属于直接跑在 UDP 之上的应用层协议。

端口与连接

HTTP 默认端口是 80，HTTPS 默认端口是 443。端口号用于在同一台主机上区分不同服务，服务端监听端口，客户端发起连接时指定端口。

TCP 建立连接需要三次握手：客户端发送 SYN，服务端回复 SYN-ACK，客户端再回复 ACK。三次握手确认了双方的收发能力，也同步了初始序列号。

MTU 指的是最大传输单元，即链路层一次能够承载的最大数据量。超过 MTU 的数据包会被分片，分片会降低效率并增加丢包代价，因此通常通过路径 MTU 发现来避免。

名称解析与应用层

DNS 的作用是把域名解析成 IP 地址。DNS 查询通常先查本地缓存，再依次询问递归解析器与权威服务器。DNS 的响应也带 TTL，用来控制缓存时间。

HTTPS 相比 HTTP 多了 TLS 加密与身份校验。TLS 终止通常发生在传输层之上、应用层之下的位置，由负载均衡器或应用服务器完成。启用 HTTPS 后，中间人无法直接读取或篡改明文内容。

Cookie 通常用来在无状态的 HTTP 之上维持会话状态。服务端通过 Set-Cookie 下发标识，浏览器在后续请求中自动携带。Cookie 可以设置 HttpOnly 与 Secure 降低被脚本读取或明文传输的风险。

缓存与代理

缓存可以显著降低源站压力。强缓存依赖 Cache-Control 与 Expires，协商缓存依赖 ETag 与 Last-Modified。缓存键通常包含 URL 与若干可变头字段，设计不当会把不同用户的内容混在一起。

代理分为正向代理与反向代理。反向代理对外暴露统一入口，负责 TLS 终止、负载均衡与静态资源缓存。代理层要正确转发 Host 与 X-Forwarded-For，否则应用无法判断真实来源。

可观测性

日志、指标与链路追踪是排查线上问题的三件基础工具。日志要带请求号，指标要区分延迟分位数，追踪要能跨服务串联。采样率过高会掩盖长尾，过低又会丢失关键请求。

配置管理

配置应外置并通过环境变量注入。密钥不得写入代码、镜像或前端产物。配置变更需要可回滚，启动时对缺失的必填项应当直接失败而不是使用默认值。`,
  'synthetic-http-1': `HTTP 语义

GET 与 POST 的语义区别在于 GET 是安全且幂等的，POST 通常有副作用、不幂等。所谓安全是指不修改服务端状态，因此 GET 不应承担写操作。为什么说 GET 是安全的而 POST 不是？因为 GET 只读取资源，而 POST 会创建或修改资源，可能产生副作用。

301 与 302 状态码的区别是 301 表示永久重定向、302 表示临时重定向。永久重定向可以被缓存与搜索引擎更新，临时重定向不应被长期缓存。

幂等的方法包括 GET、PUT、DELETE。幂等意味着重复执行同样的请求，服务端状态的结果相同。POST 不是幂等的，因此重试需要幂等键保护。

缓存与内容协商

ETag 用于缓存校验。客户端带上 If-None-Match，服务端比较 ETag，一致时返回 304 而不传输正文。ETag 分为强校验与弱校验，弱校验允许语义等价但字节不同的表示。

Accept-Encoding 的作用是内容编码协商，客户端声明自己能接受的压缩算法，服务端据此选择 gzip 或 br。响应通过 Content-Encoding 告知实际使用的编码，压缩可以显著降低传输体积。

HTTP 头字段名大小写敏感吗？答案是不敏感，字段名按不区分大小写处理，规范建议使用小写。字段值通常区分大小写，具体取决于字段定义。

跨域与认证

CORS 预检请求在什么时候发出？只有非简单请求才会先发出 OPTIONS 预检，简单请求直接发送。预检会带上 Origin 与 Access-Control-Request-Method，服务端返回允许的方法与头部。

Authorization 头用来携带凭证。常见方案是 Bearer 令牌，服务端校验签名与有效期。令牌不得放在 URL 中，否则会进入访问日志与浏览器历史。

REST 风格如何表达资源？用路径中的名词表达资源，用方法表达动作。资源标识应当稳定，集合与单个资源的路径要有层次，避免把动词塞进路径。

接口工程

分页为什么要带稳定排序键？为了保证不漏不重。只按时间排序可能因为同一时间戳导致翻页跳过或重复，稳定的复合排序键可以让分页结果确定。

404 与 410 的区别是不存在与曾经存在。404 表示资源未找到，410 表示资源曾经存在但已被永久删除。410 有助于客户端清理缓存与链接。

超时与重试需要区分幂等性。非幂等请求重试要携带幂等键，服务端按键去重。重试应当有上限与退避，避免放大故障。

日志要记录请求号与耗时，错误响应要带稳定错误码。不要把内部堆栈直接返回给客户端，也不要在日志里打印令牌与密码。`,
  'synthetic-db-1': `关系模型基础

主键的作用是唯一标识一行记录。主键不可为空且必须唯一，通常使用自增整数或随机字符串。业务字段作为主键容易随业务变化，因此更推荐代理键。

为什么给查询列建索引？因为可以减少扫描行数。索引以额外写入与存储为代价换取查询效率，选择性低的列通常不值得建索引，联合索引要遵循最左前缀。

B+ 树适合做什么索引？适合范围查询。B+ 树的叶子节点按顺序连接，范围扫描只需顺序遍历；同时树高较低，点查也能保持较少的磁盘访问。

事务与并发

事务隔离级别有哪几种？标准定义包括读未提交、读已提交、可重复读与串行化。级别越高一致性越强、并发度越低，不同数据库的默认级别不同。

MVCC 解决什么问题？通过多版本减少读写冲突，让读操作不被写操作阻塞。MVCC 需要清理旧版本，否则会膨胀，清理策略直接影响长事务的表现。

行锁和表锁的区别是什么？区别在锁粒度。行锁并发度高但管理成本高，表锁实现简单但并发差。间隙锁用于防止幻读，代价是更大的锁范围。

约束与性能

外键能保证什么？保证引用完整性，防止子表引用不存在的主键。外键会带来额外检查开销，分布式场景通常改为应用层保证一致。

慢查询通常先看什么？先看执行计划。执行计划能看出是否走索引、扫描行数、是否出现临时表与文件排序，再决定加索引还是改写查询。

连接池参数过小会怎样？会导致请求排队甚至超时。连接池过大会压垮数据库，需要结合数据库最大连接数与实例规格设置。

架构与运维

分库分表带来哪些代价？带来跨库事务与聚合查询的困难。分片键选择不当会导致热点，扩容还需要数据迁移，因此要谨慎评估收益。

为什么统一用 utf8mb4？为了支持 emoji 等四字节字符。utf8 在 MySQL 中实际是 utf8mb3，最多三字节，存储四字节字符会失败或被截断。

备份为什么要和上传文件成对？为了保证一致性。数据库记录与对象存储内容属于同一份业务数据，只恢复一半会出现引用缺失。

审计与变更

结构变更要可回滚并先在预发验证。大表加索引应使用在线 DDL 或工具分阶段执行，避免长时间锁表。变更窗口与回滚脚本要一起准备。

监控要覆盖连接数、慢查询、复制延迟与磁盘空间。告警阈值要结合业务基线，避免阈值过高失效或过低造成噪声。`,
}

// 1. 上传并建索引
const handoutIDs = {}
for (const [key, content] of Object.entries(materials)) {
  const form = new FormData()
  form.append('file', new Blob([content], { type: 'text/plain' }), `${key}.txt`)
  form.append('title', key)
  const uploaded = await fetch(`${base}/api/classes/${classID}/handouts`, {
    method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form,
  })
  const body = await uploaded.json()
  if (uploaded.status !== 201) {
    console.error('上传失败', key, uploaded.status, JSON.stringify(body).slice(0, 200))
    process.exit(1)
  }
  handoutIDs[key] = body.id
  await call('POST', `/classes/${classID}/knowledge/documents/${body.id}/index`, { token, body: {} })
}
for (let attempt = 0; attempt < 60; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 2000))
  const docs = await call('GET', `/classes/${classID}/knowledge/documents`, { token })
  const ready = (docs.json?.documents ?? []).filter(item => item.status === 'ready').length
  if (ready >= Object.keys(materials).length) break
}

// 2. 用答案关键词检索，定位承载该事实的切片
const findChunk = async (probe) => {
  const response = await call('POST', `/classes/${classID}/knowledge/search`, {
    token, body: { query: probe, mode: 'keyword', top_k: 5 },
  })
  const hits = response.json?.hits ?? []
  const matched = hits.find(hit => (hit.content ?? '').includes(probe))
  return matched ?? null
}

const qa = readFileSync('eval/datasets/quiz/qa.jsonl', 'utf8').trim().split('\n').map(JSON.parse)
const generation = readFileSync('eval/datasets/quiz/generation.jsonl', 'utf8').trim().split('\n').map(JSON.parse)

const unmapped = []
const qaMapped = []
for (const item of qa) {
  const answerable = item.expected?.answerable !== false
  const probes = [
    ...(item.expected?.expected_facts ?? []),
    ...String(item.expected?.reference_answer ?? '').split('；').filter(Boolean),
  ]
  let chunkID = ''
  if (answerable) {
    for (const probe of probes) {
      const hit = await findChunk(probe)
      if (hit) { chunkID = hit.chunk_id; break }
    }
    if (!chunkID) unmapped.push(item.id)
  }
  qaMapped.push({
    ...item,
    input: { ...item.input, handout_ids: item.input.handout_ids.map(id => handoutIDs[id] ?? id) },
    expected: { ...item.expected, relevant_chunk_ids: chunkID ? [chunkID] : [] },
  })
}

const generationMapped = generation.map(item => ({
  ...item,
  input: { ...item.input, handout_ids: item.input.handout_ids.map(id => handoutIDs[id] ?? id) },
}))

mkdirSync('tmp/real-dataset', { recursive: true })
const writeSplit = (name, split) => {
  const rows = [...qaMapped.filter(item => item.split === split), ...generationMapped.filter(item => item.split === split)]
  const path = `tmp/real-dataset/${name}.jsonl`
  writeFileSync(path, rows.map(item => JSON.stringify(item)).join('\n') + '\n', 'utf8')
  return { path, count: rows.length }
}
const dev = writeSplit('development', 'development')
const holdout = writeSplit('holdout', 'holdout')

// 3. 导入并执行
const importDataset = async (key, file) => {
  const content = readFileSync(file.path, 'utf8')
  const response = await call('POST', `/classes/${classID}/quiz/eval/datasets`, {
    token, body: { dataset_key: `${key}-${suffix}`, version: 1, split: file.path.includes('holdout') ? 'holdout' : 'development', rubric_version: 'v1', content },
  })
  if (response.status !== 201) {
    console.error('导入失败', response.status, response.text.slice(0, 300))
    process.exit(1)
  }
  return response.json.dataset_id
}

const devDataset = await importDataset('quiz-dev', dev)
const holdoutDataset = await importDataset('quiz-hold', holdout)

const runEval = async (datasetID, label) => {
  const created = await call('POST', `/classes/${classID}/quiz/eval/runs`, {
    token, body: { dataset_id: datasetID, dataset_version: 1, prompt_version: 'v2', semantic_check: false, repeat_count: 1 },
  })
  if (created.status !== 202) {
    console.error('创建评测失败', created.status, created.text.slice(0, 300))
    process.exit(1)
  }
  const runID = created.json.id
  let run = null
  for (let attempt = 0; attempt < 240; attempt++) {
    await new Promise(resolve => setTimeout(resolve, 3000))
    run = (await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}`, { token })).json
    if (run && ['completed', 'awaiting_annotation', 'failed', 'cancelled'].includes(run.status)) break
  }
  return { label, runID, status: run?.status, metrics: run?.metrics ?? {} }
}

const development = await runEval(devDataset, 'development')
const holdoutRun = await runEval(holdoutDataset, 'holdout')

const summary = { classID, development, holdout: holdoutRun, unmapped, mapped: qaMapped.length - unmapped.length, total: qaMapped.length }
mkdirSync('tmp/real-dataset', { recursive: true })
writeFileSync('tmp/real-dataset/result.json', JSON.stringify(summary, null, 2))
console.log(JSON.stringify({
  classID,
  dev: { status: development.status, metrics: development.metrics },
  holdout: { status: holdoutRun.status, metrics: holdoutRun.metrics },
  mapped: summary.mapped, total: summary.total, unmapped,
}))
process.exitCode = unmapped.length === 0 && development.status !== 'failed' ? 0 : 1
