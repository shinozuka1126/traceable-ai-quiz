// 规约 3.2 的隔离验收：全新教师/班级/学生，真实发布 → 学生做题 → 交卷，并核对数据库答卷行数。
import { execFileSync } from 'node:child_process'
import { writeFileSync } from 'node:fs'

const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const admin = { username: process.env.ADMIN_USERNAME ?? 'admin', password: process.env.ADMIN_PASSWORD ?? 'adminpass123' }
const suffix = `${Date.now().toString(36)}`
const results = []
const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
}

async function call(method, path, { token, body, headers: extra } = {}) {
  const response = await fetch(`${base}/api${path}`, {
    method,
    headers: {
      ...(extra ?? {}),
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
const login = async (username, password) => (await call('POST', '/auth/token', { body: { username, password } })).json?.token

// 数据库核对：通过容器内 mysql 客户端只读查询。
const mysql = sql => execFileSync('docker', ['compose', '--profile', 'platform', 'exec', '-T', 'mysql',
  'mysql', '--default-character-set=utf8mb4', '-uroot', '-prootpass', 'teaching', '-N', '-e', sql], { encoding: 'utf8' }).trim()

const adminToken = await login(admin.username, admin.password)
record('管理员登录', Boolean(adminToken))

// 全新教师 + 班级
const teacherName = `t_${suffix}`
await call('POST', '/admin/teachers', { token: adminToken, body: { username: teacherName, name: '隔离验收教师', password: 'accept-teacher-pass' } })
const teacherToken = await login(teacherName, 'accept-teacher-pass')
const classroom = await call('POST', '/classes', { token: teacherToken, body: { name: `隔离验收班 ${suffix}`, description: '' } })
const classID = classroom.json?.id
record('创建隔离班级', classroom.status === 201, `class=${classID}`)

// 讲义 + 索引
const material = ['OSI 参考模型共有七层。', 'HTTP 默认端口是 80。', 'TCP 建立连接需要三次握手。', 'B+ 树适合范围查询索引。'].join('\n')
const form = new FormData()
form.append('file', new Blob([material], { type: 'text/plain' }), 'accept.txt')
form.append('title', '隔离验收讲义')
const uploaded = await fetch(`${base}/api/classes/${classID}/handouts`, {
  method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
})
const handout = await uploaded.json()
await call('POST', `/classes/${classID}/knowledge/documents/${handout.id}/index`, { token: teacherToken, body: {} })
let ready = false
for (let attempt = 0; attempt < 60; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 2000))
  const docs = await call('GET', `/classes/${classID}/knowledge/documents`, { token: teacherToken })
  const doc = docs.json?.documents?.find(item => item.handout_id === handout.id)
  if (doc?.status === 'ready') { ready = true; break }
}
record('讲义索引就绪', ready)

// 生成并发布
const submitted = await call('POST', `/classes/${classID}/quiz/runs`, {
  token: teacherToken,
  headers: { 'Idempotency-Key': `accept-${suffix}` },
  body: {
    title: '隔离验收练习',
    sources: [{ handout_id: handout.id, scope: { kind: 'all' } }],
    question_count: 2,
    type_counts: { single_choice: 1, true_false: 1, fill_blank: 0 },
    difficulty_counts: { easy: 2, medium: 0, hard: 0 },
    include_explanation: true,
  },
})
record('提交组卷', submitted.status === 202, `run=${submitted.json?.run_id}`)
const runID = submitted.json?.run_id
const paperID = submitted.json?.paper_id
for (let attempt = 0; attempt < 90; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 2000))
  const runs = await call('GET', `/classes/${classID}/quiz/runs`, { token: teacherToken })
  const run = runs.json?.items?.find(item => item.id === runID)
  if (run && ['succeeded', 'partial', 'failed'].includes(run.status)) break
}
let paper = (await call('GET', `/classes/${classID}/quiz/papers/${paperID}`, { token: teacherToken })).json
for (const item of paper?.items ?? []) {
  if (item.review_state !== 'approved') {
    await call('POST', `/classes/${classID}/quiz/items/${item.item_id}/review`, {
      token: teacherToken, body: { expected_revision: item.revision, decision: 'approve' },
    })
  }
}
const published = await call('POST', `/classes/${classID}/quiz/papers/${paperID}/publish`, {
  token: teacherToken, body: { expected_version: paper.version, confirm_actual_count: (paper.items ?? []).length },
})
record('发布试卷', published.status === 200, `status=${published.status}`)

// 本班学生
const stuUser = `s_${suffix}`
await call('POST', '/auth/register', { body: { username: stuUser, name: '本班学生', password: 'accept-student-pass' } })
const studentToken = await login(stuUser, 'accept-student-pass')
const inviteCode = (await call('GET', `/classes/${classID}`, { token: teacherToken })).json?.classroom?.invite_code
const joined = await call('POST', '/classes/join', { token: studentToken, body: { code: inviteCode } })
record('本班学生入班', [200, 201].includes(joined.status), `status=${joined.status}`)

// 他班学生（另一个班级的成员）
const otherClass = await call('POST', '/classes', { token: teacherToken, body: { name: `他班 ${suffix}`, description: '' } })
const otherUser = `o_${suffix}`
await call('POST', '/auth/register', { body: { username: otherUser, name: '他班学生', password: 'accept-student-pass' } })
const otherToken = await login(otherUser, 'accept-student-pass')
const otherInvite = (await call('GET', `/classes/${otherClass.json?.id}`, { token: teacherToken })).json?.classroom?.invite_code
await call('POST', '/classes/join', { token: otherToken, body: { code: otherInvite } })

// 学生端：列表、题面、交卷
const list = await call('GET', `/classes/${classID}/practice/papers`, { token: studentToken })
record('学生看到 1 份已发布卷', list.status === 200 && (list.json?.items ?? []).length === 1, `items=${(list.json?.items ?? []).length}`)
const rawList = list.text
record('列表不含答案/解析', !rawList.includes('"answer"') && !rawList.includes('"explanation"'))

const detail = await call('GET', `/classes/${classID}/practice/papers/${paperID}`, { token: studentToken })
const rawDetail = detail.text
record('题面 200 且无答案/解析/来源', detail.status === 200 && !rawDetail.includes('"answer"') && !rawDetail.includes('"explanation"') && !rawDetail.includes('"sources"'))
record('题面题序与发布题数一致', (detail.json?.items ?? []).length === (paper.items ?? []).length,
  `items=${(detail.json?.items ?? []).length}/${(paper.items ?? []).length}`)

const answers = (detail.json?.items ?? []).map(item => ({
  position: item.position,
  value: item.type === 'single_choice' ? item.options?.[0]?.id ?? 'A' : item.type === 'true_false' ? true : '答案',
}))
const submission = { paper_version: detail.json?.version, answers }
const first = await call('PUT', `/classes/${classID}/practice/papers/${paperID}/my-submission`, { token: studentToken, body: submission })
record('首次交卷 201', first.status === 201, `status=${first.status}`)
const retry = await call('PUT', `/classes/${classID}/practice/papers/${paperID}/my-submission`, { token: studentToken, body: submission })
record('同内容重试 200 且时间一致', retry.status === 200 && retry.json?.submitted_at === first.json?.submitted_at, `status=${retry.status}`)

const changed = { ...submission, answers: submission.answers.map((entry, index) => index === 0 ? { ...entry, value: entry.value === 'A' ? 'B' : entry.value } : entry) }
const modified = await call('PUT', `/classes/${classID}/practice/papers/${paperID}/my-submission`, { token: studentToken, body: changed })
record('改答 409', modified.status === 409, `status=${modified.status}`)

const otherList = await call('GET', `/classes/${classID}/practice/papers`, { token: otherToken })
record('他班学生 403', otherList.status === 403, `status=${otherList.status}`)
const otherPaper = await call('GET', `/classes/${otherClass.json?.id}/practice/papers/${paperID}`, { token: otherToken })
record('他班按 ID 取卷 404', otherPaper.status === 404, `status=${otherPaper.status}`)

const studentWrite = await call('POST', `/classes/${classID}/quiz/runs`, {
  token: studentToken,
  headers: { 'Idempotency-Key': `student-${suffix}` },
  body: {
    title: '学生越权', sources: [{ handout_id: handout.id, scope: { kind: 'all' } }],
    question_count: 1, type_counts: { single_choice: 1, true_false: 0, fill_blank: 0 },
    difficulty_counts: { easy: 1, medium: 0, hard: 0 },
  },
})
record('教师端点仍拒绝学生', studentWrite.status === 403 || studentWrite.status === 404, `status=${studentWrite.status}`)

// 数据库核对：该卷只有一行答卷，答案已落库
const rows = mysql(`SELECT COUNT(*), COALESCE(SUM(JSON_LENGTH(answers_json)),0) FROM practice_submissions WHERE paper_id='${paperID}';`)
const [rowCount, answerCount] = rows.split('\t').map(Number)
record('答卷行数 = 1', rowCount === 1, `rows=${rowCount}`)
record('答案条数 = 发布题数', answerCount === (detail.json?.items ?? []).length, `answers=${answerCount}`)
const versionRows = mysql(`SELECT COUNT(DISTINCT paper_version) FROM practice_submissions WHERE paper_id='${paperID}';`)
record('答卷版本唯一', versionRows === '1', `versions=${versionRows}`)

const summary = {
  environment: { base, classID, paperID, node: process.version },
  passed: results.filter(item => item.pass).length,
  total: results.length,
  results,
}
writeFileSync('tmp/practice-acceptance.json', JSON.stringify(summary, null, 2))
console.log(JSON.stringify({ passed: summary.passed, total: summary.total, classID, paperID }))
process.exitCode = summary.passed === summary.total ? 0 : 1
