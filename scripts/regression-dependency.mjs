// 任务 1.3 依赖不可达回归：停掉网关/Qdrant 时，关键字检索仍以 MySQL 为权威，
// 语义检索明确 503，不把故障伪装成空结果。只操作隔离容器 quiz-gateway / quiz-qdrant。
import { execFileSync } from 'node:child_process'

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
  const response = await fetch(`${base}/api${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await response.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch { /* ignore */ }
  return { status: response.status, text, json }
}
const docker = (...args) => execFileSync('docker', args, { stdio: 'pipe', encoding: 'utf8' })
const login = async (username, password) => (await call('POST', '/auth/token', { body: { username, password } })).json?.token

const adminToken = await login(process.env.ADMIN_USERNAME ?? 'admin', process.env.ADMIN_PASSWORD ?? 'verify-admin-pass')
const teacher = `dt_${suffix}`.slice(0, 32)
await call('POST', '/admin/teachers', { token: adminToken, body: { username: teacher, name: '依赖教师', password: 'verify-teacher-pass' } })
const token = await login(teacher, 'verify-teacher-pass')
const classroom = await call('POST', '/classes', { token, body: { name: `依赖班 ${suffix}`, description: '' } })
const classID = classroom.json.id
const form = new FormData()
form.append('file', new Blob([`依赖测试讲义 ${suffix}\n期末成绩占 60%。`], { type: 'text/plain' }), 'dep.txt')
const upload = await fetch(`${base}/api/classes/${classID}/handouts`, { method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form })
const handout = await upload.json()
const index = await call('POST', `/classes/${classID}/knowledge/documents/${handout.id}/index`, { token, body: {} })
ok('建立索引 202', index.status === 202, `status=${index.status}`)
let ready = false
for (let i = 0; i < 60 && !ready; i++) {
  const docs = await call('GET', `/classes/${classID}/knowledge/documents`, { token })
  ready = (docs.json?.documents ?? []).some(item => item.handout_id === handout.id && item.status === 'ready')
  if (!ready) await new Promise(resolve => setTimeout(resolve, 500))
}
ok('索引就绪', ready)

const keywordBefore = await call('POST', `/classes/${classID}/knowledge/search`, { token, body: { query: '期末成绩', mode: 'keyword', top_k: 5 } })
ok('网关在线时关键字检索 200', keywordBefore.status === 200 && keywordBefore.json?.hits?.length > 0, `status=${keywordBefore.status}`)

try {
  docker('stop', 'quiz-gateway')
  await new Promise(resolve => setTimeout(resolve, 1000))
  const keyword = await call('POST', `/classes/${classID}/knowledge/search`, { token, body: { query: '期末成绩', mode: 'keyword', top_k: 5 } })
  ok('网关不可达时关键字检索仍 200（MySQL 权威）', keyword.status === 200 && keyword.json?.hits?.length > 0, `status=${keyword.status}`)
  const vector = await call('POST', `/classes/${classID}/knowledge/search`, { token, body: { query: '期末成绩', mode: 'vector', top_k: 5 } })
  ok('网关不可达时语义检索 503', vector.status === 503, `status=${vector.status} body=${vector.text.slice(0, 120)}`)
} finally {
  docker('start', 'quiz-gateway')
}

await new Promise(resolve => setTimeout(resolve, 2000))
try {
  docker('stop', 'quiz-qdrant')
  await new Promise(resolve => setTimeout(resolve, 1000))
  const keyword = await call('POST', `/classes/${classID}/knowledge/search`, { token, body: { query: '期末成绩', mode: 'keyword', top_k: 5 } })
  ok('Qdrant 不可达时关键字检索仍 200（MySQL 权威）', keyword.status === 200 && keyword.json?.hits?.length > 0, `status=${keyword.status}`)
  const vector = await call('POST', `/classes/${classID}/knowledge/search`, { token, body: { query: '期末成绩', mode: 'vector', top_k: 5 } })
  ok('Qdrant 不可达时语义检索 503', vector.status === 503, `status=${vector.status} body=${vector.text.slice(0, 120)}`)
} finally {
  docker('start', 'quiz-qdrant')
}

console.log(JSON.stringify({ summary: { passed: results.filter(item => item.pass).length, failed: results.filter(item => !item.pass).length, results } }, null, 2))
