// 高风险：并发交卷。同一学生 10 路并发提交，验证唯一约束只落一行。
import { execFileSync } from 'node:child_process'

const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const classID = process.env.CLASS_ID ?? 'b67d096f533b8e5de7054faa6ba45ee8'
const invite = process.env.INVITE_CODE ?? '793762C4B7'
const results = []
const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
}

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
  return { status: response.status, json }
}

const mysql = sql => execFileSync('docker', [
  'compose', '--profile', 'platform', 'exec', '-T', 'mysql', 'sh', '-c',
  `mysql --default-character-set=utf8mb4 -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE" -N -e "${sql}"`,
], { encoding: 'utf8' }).trim()

const teacher = (await call('POST', '/auth/token', { body: { username: 'dsmxap4rs5', password: 'verify-teacher-pass' } })).json?.token
const papers = (await call('GET', `/classes/${classID}/quiz/papers`, { token: teacher })).json?.items ?? []
const published = papers.find(paper => paper.status === 'published' && paper.item_count > 0)
if (!published) { console.error('没有已发布试卷，先运行 practice acceptance 准备'); process.exit(2) }
record('选用已发布试卷', true, `${published.title} items=${published.item_count}`)

const studentName = `cc_${Date.now().toString(36)}`
await call('POST', '/auth/register', { body: { username: studentName, name: '并发学生', password: 'concurrency-pass' } })
const token = (await call('POST', '/auth/token', { body: { username: studentName, password: 'concurrency-pass' } })).json?.token
await call('POST', '/classes/join', { token, body: { code: invite } })
const detail = (await call('GET', `/classes/${classID}/practice/papers/${published.id}`, { token })).json
const answers = (detail?.items ?? []).map(item => ({
  position: item.position,
  value: item.type === 'single_choice' ? item.options?.[0]?.id ?? 'A' : item.type === 'true_false' ? true : '并发答案',
}))
const payload = { paper_version: detail?.version, answers }

// 10 路同内容并发首提
const responses = await Promise.all(Array.from({ length: 10 }, () =>
  call('PUT', `/classes/${classID}/practice/papers/${published.id}/my-submission`, { token, body: payload })))
const created = responses.filter(item => item.status === 201).length
const retried = responses.filter(item => item.status === 200).length
const other = responses.filter(item => item.status !== 201 && item.status !== 200).length
record('10 路并发恰好一次 201', created === 1, `201=${created} 200=${retried} other=${other}`)
record('其余请求返回同一回执', retried === 9 && other === 0, `200=${retried} other=${other}`)

const rows = mysql(`SELECT COUNT(*) FROM practice_submissions WHERE paper_id='${published.id}' AND student_id=(SELECT id FROM users WHERE username='${studentName}')`)
record('数据库只有一行答卷', rows === '1', `rows=${rows}`)

// 另一学生：10 路不同答案并发，只允许一份落库，其余 409 或同内容 200。
const student2 = `cd_${Date.now().toString(36)}`
await call('POST', '/auth/register', { body: { username: student2, name: '并发学生二', password: 'concurrency-pass' } })
const token2 = (await call('POST', '/auth/token', { body: { username: student2, password: 'concurrency-pass' } })).json?.token
await call('POST', '/classes/join', { token: token2, body: { code: invite } })

// 用选项组合造出不同答案；任何一份成功后再提交不同内容都应 409。
const optionSets = []
for (const first of ['A', 'B']) {
  for (const second of ['A', 'B']) {
    for (const third of [true, false]) {
      optionSets.push([first, second, third])
    }
  }
}
const responses2 = await Promise.all(optionSets.map((set, index) => {
  const value = answers.map((entry, position) => ({
    ...entry,
    value: position === 0 ? set[0] : position === 1 ? set[1] : set[2],
  }))
  return call('PUT', `/classes/${classID}/practice/papers/${published.id}/my-submission`, {
    token: token2, body: { paper_version: detail.version, answers: value },
  })
}))
const outcomes = responses2.reduce((counts, item) => {
  counts[item.status] = (counts[item.status] ?? 0) + 1
  return counts
}, {})
const noServerError = Object.keys(outcomes).every(status => Number(status) < 500)
const exactlyOneCreated = (outcomes[201] ?? 0) === 1
record('不同答案并发无 5xx', noServerError, JSON.stringify(outcomes))
record('不同答案并发只创建一份', exactlyOneCreated, JSON.stringify(outcomes))
const rows2 = mysql(`SELECT COUNT(*) FROM practice_submissions WHERE paper_id='${published.id}' AND student_id=(SELECT id FROM users WHERE username='${student2}')`)
record('第二个学生也只有一行', rows2 === '1', `rows=${rows2}`)

console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
