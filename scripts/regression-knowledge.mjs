// 任务 1.3 知识库与问答回归：真实 MySQL + Qdrant + 受控网关替身。
// 需要 BASE_URL，以及已启动的 worker。所有数据使用唯一后缀并只在本轮上下文内使用。
const base = process.env.BASE_URL ?? 'http://127.0.0.1:18081'
const suffix = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
const results = []

function ok(name, condition, detail = '') {
  results.push({ name, pass: Boolean(condition), detail })
  console.log(`${condition ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
  if (!condition) process.exitCode = 1
}

async function call(method, path, { token, body } = {}) {
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const response = await fetch(`${base}/api${path}`, {
    method, headers, body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await response.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch { /* 非 JSON */ }
  return { status: response.status, text, json }
}

async function login(username, password) {
  const response = await call('POST', '/auth/token', { body: { username, password } })
  return response.json?.token
}

const adminToken = await login(process.env.ADMIN_USERNAME ?? 'admin', process.env.ADMIN_PASSWORD ?? 'verify-admin-pass')
ok('管理员令牌', typeof adminToken === 'string')
const teacherName = `kt_${suffix}`.slice(0, 32)
const teacherPassword = 'verify-teacher-pass'
const created = await call('POST', '/admin/teachers', { token: adminToken, body: { username: teacherName, name: '知识库教师', password: teacherPassword } })
ok('创建教师', created.status === 201, `status=${created.status}`)
const teacherToken = await login(teacherName, teacherPassword)
ok('教师令牌', typeof teacherToken === 'string')

const classroom = await call('POST', '/classes', { token: teacherToken, body: { name: `知识库班 ${suffix}`, description: '' } })
ok('创建班级', classroom.status === 201, `status=${classroom.status}`)
const classID = classroom.json?.id

const content = [
  `课程考核说明 ${suffix}`,
  '平时成绩占 40%，包括课堂参与和作业。',
  '期末考试成绩占 60%，采用闭卷笔试。',
  '缺勤超过三分之一者不能参加期末考试。',
].join('\n')
const form = new FormData()
form.append('file', new Blob([content], { type: 'text/plain' }), 'knowledge.txt')
form.append('title', `知识库讲义 ${suffix}`)
const uploadResponse = await fetch(`${base}/api/classes/${classID}/handouts`, {
  method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
})
const uploaded = await uploadResponse.json()
ok('上传知识库讲义 201', uploadResponse.status === 201 && uploaded.id, `status=${uploadResponse.status}`)
const handoutID = uploaded.id

const index = await call('POST', `/classes/${classID}/knowledge/documents/${handoutID}/index`, { token: teacherToken, body: {} })
ok('建立索引请求 202', index.status === 202, `status=${index.status} body=${index.text.slice(0, 120)}`)

let documents = []
let status = ''
const deadline = Date.now() + 45000
while (Date.now() < deadline) {
  const response = await call('GET', `/classes/${classID}/knowledge/documents`, { token: teacherToken })
  documents = response.json?.documents ?? []
  status = documents.find(item => item.handout_id === handoutID)?.status ?? ''
  if (status === 'ready' || status === 'failed' || status === 'unsupported') break
  await new Promise(resolve => setTimeout(resolve, 500))
}
ok('索引在 45 秒内完成', ['ready', 'failed', 'unsupported'].includes(status), `status=${status}`)
ok('索引状态为 ready', status === 'ready', `status=${status}`)
ok('索引记录实际切片策略', Boolean(documents.find(item => item.handout_id === handoutID)?.strategy), `strategy=${documents.find(item => item.handout_id === handoutID)?.strategy}`)

const keyword = await call('POST', `/classes/${classID}/knowledge/search`, { token: teacherToken, body: { query: '考核方式', mode: 'keyword', top_k: 5 } })
ok('关键字检索命中', keyword.status === 200 && keyword.json?.status === 'ok' && keyword.json?.hits?.length > 0, `status=${keyword.status} hits=${keyword.json?.hits?.length}`)
const hit = keyword.json?.hits?.[0]
ok('命中正文来自 MySQL 且区间有效', typeof hit?.content === 'string' && hit.content.includes('40%') && hit.char_start >= 0 && hit.char_end > hit.char_start, `chars=${hit?.char_start}-${hit?.char_end}`)
ok('命中包含定位信息', Boolean(hit?.locator?.type), `locator=${JSON.stringify(hit?.locator)}`)

const vector = await call('POST', `/classes/${classID}/knowledge/search`, { token: teacherToken, body: { query: '期末考试占比', mode: 'vector', top_k: 5 } })
ok('向量检索命中', vector.status === 200 && vector.json?.hits?.length > 0, `status=${vector.status} hits=${vector.json?.hits?.length}`)
const hybrid = await call('POST', `/classes/${classID}/knowledge/search`, { token: teacherToken, body: { query: '平时成绩', mode: 'hybrid', top_k: 5 } })
ok('混合检索命中', hybrid.status === 200 && hybrid.json?.hits?.length > 0, `status=${hybrid.status} hits=${hybrid.json?.hits?.length}`)

const invalidMode = await call('POST', `/classes/${classID}/knowledge/search`, { token: teacherToken, body: { query: 'x', mode: 'invalid', top_k: 5 } })
ok('非法检索模式 400', invalidMode.status === 400, `status=${invalidMode.status}`)
const invalidTopK = await call('POST', `/classes/${classID}/knowledge/search`, { token: teacherToken, body: { query: 'x', mode: 'keyword', top_k: 21 } })
ok('top_k 越界 400', invalidTopK.status === 400, `status=${invalidTopK.status}`)

const source = await call('GET', `/classes/${classID}/knowledge/chunks/${hit?.chunk_id}/source`, { token: teacherToken })
ok('原文入口 200 且回表', source.status === 200 && source.json?.content?.includes('40%'), `status=${source.status}`)
const missingSource = await call('GET', `/classes/${classID}/knowledge/chunks/not-a-chunk/source`, { token: teacherToken })
ok('不存在来源 404', missingSource.status === 404, `status=${missingSource.status}`)

const ask = await call('POST', `/classes/${classID}/knowledge/ask`, { token: teacherToken, body: { query: '这门课如何考核？', app: 'qa' } })
ok('依据讲义问答 200', ask.status === 200 && ask.json?.answer?.includes('40%') && ask.json?.citations?.length > 0, `status=${ask.status} citations=${ask.json?.citations?.length}`)

const session = await call('POST', `/classes/${classID}/sessions`, { token: teacherToken, body: { title: 'SSE 回归' } })
ok('创建会话 201', session.status === 201 && session.json?.id, `status=${session.status}`)
const sessionID = session.json?.id

const streamStarted = Date.now()
const streamResponse = await fetch(`${base}/api/classes/${classID}/sessions/${sessionID}/messages`, {
  method: 'POST',
  headers: { Authorization: `Bearer ${teacherToken}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({ content: '这门课如何考核？' }),
})
ok('SSE 响应 200 且 Content-Type 正确', streamResponse.status === 200 && (streamResponse.headers.get('content-type') ?? '').includes('text/event-stream'), `status=${streamResponse.status}`)
ok('SSE 关闭 nginx 缓冲', streamResponse.headers.get('x-accel-buffering') === 'no', `x-accel-buffering=${streamResponse.headers.get('x-accel-buffering')}`)
const events = []
let buffer = ''
const decoder = new TextDecoder()
let firstDelta = 0
for await (const chunk of streamResponse.body) {
  buffer += decoder.decode(chunk, { stream: true })
  let boundary = buffer.indexOf('\n\n')
  while (boundary >= 0) {
    const block = buffer.slice(0, boundary)
    buffer = buffer.slice(boundary + 2)
    const event = { type: 'message', data: '' }
    for (const line of block.split('\n')) {
      if (line.startsWith('event:')) event.type = line.slice(6).trim()
      if (line.startsWith('data:')) event.data += line.slice(5).trim()
    }
    if (event.data) {
      events.push(event)
      if (event.type === 'delta' && !firstDelta) firstDelta = Date.now() - streamStarted
    }
    boundary = buffer.indexOf('\n\n')
  }
}
const deltas = events.filter(event => event.type === 'delta')
const done = events.find(event => event.type === 'done')
ok('SSE 收到多个 delta', deltas.length >= 2, `delta_count=${deltas.length}`)
ok('SSE 首个 delta 先于结束到达', firstDelta > 0, `first_delta_ms=${firstDelta}`)
ok('SSE done 状态 complete', done && JSON.parse(done.data).status === 'complete', `done=${done?.data}`)
ok('SSE 包含出处事件', events.some(event => event.type === 'citations'), `events=${events.map(event => event.type).join(',')}`)

const messages = await call('GET', `/classes/${classID}/sessions/${sessionID}`, { token: teacherToken })
const assistant = messages.json?.messages?.filter(message => message.role === 'assistant') ?? []
ok('会话消息落库且回答非空', assistant.length === 1 && assistant[0].content.includes('40%'), `assistant=${assistant.length}`)

const studentName = `ks_${suffix}`.slice(0, 32)
const studentPassword = 'verify-student-pass'
await call('POST', '/auth/register', { body: { username: studentName, name: '知识库学生', password: studentPassword } })
const studentToken = await login(studentName, studentPassword)
await call('POST', '/classes/join', { token: studentToken, body: { code: classroom.json.invite_code } })
const studentSearch = await call('POST', `/classes/${classID}/knowledge/search`, { token: studentToken, body: { query: '考核', mode: 'keyword', top_k: 5 } })
ok('同班学生可检索 200', studentSearch.status === 200, `status=${studentSearch.status}`)
const crossClass = await call('POST', `/classes/${classID}/knowledge/ask`, { token: adminToken, body: { query: '考核', app: 'qa' } })
ok('非成员问答被拒绝 403', crossClass.status === 403, `status=${crossClass.status}`)

console.log(JSON.stringify({ summary: { base, passed: results.filter(item => item.pass).length, failed: results.filter(item => !item.pass).length, results } }, null, 2))
