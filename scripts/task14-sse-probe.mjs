// 任务 1.4 部署验收：经 nginx 的真实 SSE 链路。需要已启动的五服务与网关替身。
// 用法：BASE_URL=http://127.0.0.1:18084 ADMIN_USERNAME=... ADMIN_PASSWORD=... \
//       EXPECT_MIN_STREAM_MS=10000 node scripts/task14-sse-probe.mjs
const base = process.env.BASE_URL ?? 'http://127.0.0.1:18084'
const minStreamMs = Number(process.env.EXPECT_MIN_STREAM_MS ?? 0)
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
const teacherName = `sse_${suffix}`.slice(0, 32)
const teacherPassword = 'verify-teacher-pass'
const created = await call('POST', '/admin/teachers', { token: adminToken, body: { username: teacherName, name: 'SSE 教师', password: teacherPassword } })
ok('创建教师', created.status === 201, `status=${created.status}`)
const teacherToken = await login(teacherName, teacherPassword)
ok('教师令牌', typeof teacherToken === 'string')

const classroom = await call('POST', '/classes', { token: teacherToken, body: { name: `SSE 班 ${suffix}`, description: '' } })
ok('创建班级', classroom.status === 201, `status=${classroom.status}`)
const classID = classroom.json?.id

const content = [
  `课程考核说明 ${suffix}`,
  '平时成绩占 40%，包括课堂参与和作业。',
  '期末考试成绩占 60%，采用闭卷笔试。',
].join('\n')
const form = new FormData()
form.append('file', new Blob([content], { type: 'text/plain' }), 'sse.txt')
form.append('title', `SSE 讲义 ${suffix}`)
const uploadResponse = await fetch(`${base}/api/classes/${classID}/handouts`, {
  method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
})
const uploaded = await uploadResponse.json()
ok('上传讲义', uploadResponse.status === 201 && uploaded.id, `status=${uploadResponse.status}`)
const handoutID = uploaded.id

const index = await call('POST', `/classes/${classID}/knowledge/documents/${handoutID}/index`, { token: teacherToken, body: {} })
ok('提交索引', index.status === 202, `status=${index.status}`)

let status = ''
const deadline = Date.now() + 45000
while (Date.now() < deadline) {
  const response = await call('GET', `/classes/${classID}/knowledge/documents`, { token: teacherToken })
  status = response.json?.documents?.find(item => item.handout_id === handoutID)?.status ?? ''
  if (['ready', 'failed', 'unsupported'].includes(status)) break
  await new Promise(resolve => setTimeout(resolve, 500))
}
ok('索引就绪', status === 'ready', `status=${status}`)

const session = await call('POST', `/classes/${classID}/sessions`, { token: teacherToken, body: { title: 'SSE 部署验收' } })
ok('创建会话', session.status === 201 && session.json?.id, `status=${session.status}`)
const sessionID = session.json?.id

const started = Date.now()
const response = await fetch(`${base}/api/classes/${classID}/sessions/${sessionID}/messages`, {
  method: 'POST',
  headers: { Authorization: `Bearer ${teacherToken}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({ content: '这门课如何考核？' }),
})
const headers = {
  contentType: response.headers.get('content-type'),
  xAccelBuffering: response.headers.get('x-accel-buffering'),
  requestID: response.headers.get('x-request-id'),
}
ok('SSE 200 + text/event-stream', response.status === 200 && (headers.contentType ?? '').includes('text/event-stream'), `status=${response.status} content-type=${headers.contentType}`)
ok('代理层标记无缓冲', headers.xAccelBuffering === 'no', `x-accel-buffering=${headers.xAccelBuffering}`)

const events = []
let buffer = ''
const decoder = new TextDecoder()
let firstDelta = 0
let lastDelta = 0
for await (const chunk of response.body) {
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
      if (event.type === 'delta') {
        const at = Date.now() - started
        if (!firstDelta) firstDelta = at
        lastDelta = at
      }
    }
    boundary = buffer.indexOf('\n\n')
  }
}
const totalMs = Date.now() - started
const deltas = events.filter(event => event.type === 'delta')
const done = events.find(event => event.type === 'done')
ok('SSE 多个 delta', deltas.length >= 2, `delta_count=${deltas.length}`)
ok('首个 delta 在完成前到达', firstDelta > 0 && firstDelta < totalMs, `first_delta_ms=${firstDelta}`)
ok('done=complete 且含 citations', Boolean(done) && JSON.parse(done.data).status === 'complete' && events.some(event => event.type === 'citations'), `events=${events.map(event => event.type).join(',')}`)
ok('SSE 总时长超过 10 秒未被 API 写超时截断', totalMs >= minStreamMs, `total_ms=${totalMs} first_delta_ms=${firstDelta} last_delta_ms=${lastDelta} min_expected_ms=${minStreamMs}`)

const messages = await call('GET', `/classes/${classID}/sessions/${sessionID}`, { token: teacherToken })
const assistant = messages.json?.messages?.filter(message => message.role === 'assistant') ?? []
ok('回答已落库且状态 complete', assistant.length === 1 && assistant[0].status === 'complete' && assistant[0].content.length > 0, `assistant=${assistant.length} status=${assistant[0]?.status}`)

console.log(JSON.stringify({
  summary: {
    base, class_id: classID, session_id: sessionID, headers, total_ms: totalMs,
    first_delta_ms: firstDelta, last_delta_ms: lastDelta, event_types: events.map(event => event.type),
    passed: results.filter(item => item.pass).length, failed: results.filter(item => !item.pass).length, results,
  },
}, null, 2))
