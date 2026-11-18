// 任务 1.3 基础回归：登录/会话、班级成员、讲义上传下载与逐资源授权。
// 只访问隔离环境；通过 BASE_URL 指定，默认 http://127.0.0.1:18081。
const base = process.env.BASE_URL ?? 'http://127.0.0.1:18081'
const suffix = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
const results = []

function ok(name, condition, detail = '') {
  results.push({ name, pass: Boolean(condition), detail })
  console.log(`${condition ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
  if (!condition) process.exitCode = 1
}

async function call(method, path, { token, cookie, body, form } = {}) {
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (cookie) headers.Cookie = cookie
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const response = await fetch(`${base}/api${path}`, {
    method,
    headers,
    body: form ?? (body === undefined ? undefined : JSON.stringify(body)),
  })
  const text = await response.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch { /* 非 JSON */ }
  const setCookie = response.headers.getSetCookie?.()[0] ?? response.headers.get('set-cookie') ?? ''
  return { status: response.status, headers: response.headers, text, json, cookie: setCookie.split(';')[0] }
}

async function login(username, password) {
  const response = await call('POST', '/auth/login', { body: { username, password } })
  const token = await call('POST', '/auth/token', { body: { username, password } })
  return { response, tokenResponse: token, token: token.json?.token, cookie: response.cookie }
}

const adminUser = `admin_${suffix}`.slice(0, 32)
const adminPassword = 'verify-admin-pass'
// 管理员由启动配置创建；这里直接使用部署时写入的账号。
const admin = await login(process.env.ADMIN_USERNAME ?? 'admin', process.env.ADMIN_PASSWORD ?? adminPassword)
ok('管理员登录 200', admin.response.status === 200, `status=${admin.response.status}`)
ok('管理员令牌签发 200', admin.tokenResponse.status === 200 && typeof admin.token === 'string', `status=${admin.tokenResponse.status}`)

const teacherName = `t_${suffix}`.slice(0, 32)
const teacherPassword = 'verify-teacher-pass'
const createdTeacher = await call('POST', '/admin/teachers', {
  token: admin.token,
  body: { username: teacherName, name: '回归教师', password: teacherPassword },
})
ok('管理员创建教师 201', createdTeacher.status === 201, `status=${createdTeacher.status} body=${createdTeacher.text.slice(0, 120)}`)

const teacher = await login(teacherName, teacherPassword)
ok('教师登录 200', teacher.response.status === 200, `status=${teacher.response.status}`)

const classA = await call('POST', '/classes', { token: teacher.token, body: { name: `回归班 A ${suffix}`, description: '自动化回归' } })
ok('创建班级 A 201', classA.status === 201 && classA.json?.invite_code, `status=${classA.status}`)
const classB = await call('POST', '/classes', { token: teacher.token, body: { name: `回归班 B ${suffix}`, description: '' } })
ok('创建班级 B 201', classB.status === 201, `status=${classB.status}`)

const lesson = `回归讲义 ${suffix}\n课程考核方式：平时 40%，期末 60%。\n`
const form = new FormData()
form.append('file', new Blob([lesson], { type: 'text/plain' }), 'lesson.txt')
form.append('title', `回归讲义 ${suffix}`)
const uploaded = await call('POST', `/classes/${classA.json.id}/handouts`, { token: teacher.token, form })
ok('上传 TXT 讲义 201', uploaded.status === 201 && uploaded.json?.id, `status=${uploaded.status} body=${uploaded.text.slice(0, 120)}`)
const handoutA = uploaded.json?.id

const detail = await call('GET', `/classes/${classA.json.id}`, { token: teacher.token })
ok('班级详情返回讲义 200', detail.status === 200 && detail.json?.handouts?.some(item => item.id === handoutA), `status=${detail.status}`)
ok('班级详情含成员计数', detail.json?.classroom?.member_count >= 0)

const download = await fetch(`${base}/api/handouts/${handoutA}/file`, { headers: { Authorization: `Bearer ${teacher.token}` } })
const downloaded = await download.text()
ok('教师下载讲义 200 且内容一致', download.status === 200 && downloaded === lesson, `status=${download.status}`)

const studentName = `s_${suffix}`.slice(0, 32)
const studentPassword = 'verify-student-pass'
const registered = await call('POST', '/auth/register', { body: { username: studentName, name: '回归学生', password: studentPassword } })
ok('学生注册 200', registered.status === 200, `status=${registered.status}`)
const studentToken = await login(studentName, studentPassword)
const joined = await call('POST', '/classes/join', { token: studentToken.token, body: { code: classA.json.invite_code } })
ok('学生凭邀请码加入班级 A 200', joined.status === 200 && joined.json?.id === classA.json.id, `status=${joined.status}`)

const studentDetail = await call('GET', `/classes/${classA.json.id}`, { token: studentToken.token })
ok('同班学生可读班级详情 200', studentDetail.status === 200, `status=${studentDetail.status}`)
const studentDownload = await fetch(`${base}/api/handouts/${handoutA}/file`, { headers: { Authorization: `Bearer ${studentToken.token}` } })
ok('同班学生可下载讲义 200', studentDownload.status === 200, `status=${studentDownload.status}`)

const crossClass = await call('GET', `/classes/${classB.json.id}`, { token: studentToken.token })
ok('跨班读取 403', crossClass.status === 403, `status=${crossClass.status}`)

const formB = new FormData()
formB.append('file', new Blob([`B 班讲义 ${suffix}`], { type: 'text/plain' }), 'b.txt')
const uploadedB = await call('POST', `/classes/${classB.json.id}/handouts`, { token: teacher.token, form: formB })
ok('B 班上传讲义 201', uploadedB.status === 201, `status=${uploadedB.status}`)
const crossDownload = await fetch(`${base}/api/handouts/${uploadedB.json?.id}/file`, { headers: { Authorization: `Bearer ${studentToken.token}` } })
ok('跨班下载讲义 403 且不返回文件', crossDownload.status === 403, `status=${crossDownload.status}`)
const crossDelete = await call('DELETE', `/handouts/${uploadedB.json?.id}`, { token: studentToken.token })
ok('学生删除讲义 403', crossDelete.status === 403, `status=${crossDelete.status}`)

const anonymous = await call('GET', `/classes/${classA.json.id}`)
ok('未登录访问班级 401', anonymous.status === 401, `status=${anonymous.status}`)
const missingClass = await call('GET', '/classes/does-not-exist', { token: teacher.token })
ok('不存在班级 404', missingClass.status === 404, `status=${missingClass.status}`)
const invalidUpload = await call('POST', `/classes/${classA.json.id}/handouts`, {
  token: teacher.token,
  form: (() => { const bad = new FormData(); bad.append('file', new Blob([Buffer.from([0x00, 0x01, 0x02])]), 'bad.txt'); return bad })(),
})
ok('非法 TXT 上传 400', invalidUpload.status === 400, `status=${invalidUpload.status}`)

const docs = await call('GET', `/classes/${classA.json.id}/knowledge/documents`, { token: teacher.token })
ok('知识库文档列表 200', docs.status === 200 && Array.isArray(docs.json?.documents), `status=${docs.status}`)
const search = await call('POST', `/classes/${classA.json.id}/knowledge/search`, { token: teacher.token, body: { query: '考核方式', mode: 'keyword', top_k: 5 } })
ok('关键字检索 200（无索引时明确空态）', search.status === 200 && ['ok', 'no_ready_documents', 'no_matches'].includes(search.json?.status), `status=${search.status} body=${search.text.slice(0, 160)}`)

const deleted = await call('DELETE', `/handouts/${handoutA}`, { token: teacher.token })
ok('任课教师删除讲义 200', deleted.status === 200, `status=${deleted.status}`)
const afterDelete = await fetch(`${base}/api/handouts/${handoutA}/file`, { headers: { Authorization: `Bearer ${teacher.token}` } })
ok('删除后下载 404', afterDelete.status === 404, `status=${afterDelete.status}`)

const logout = await call('POST', '/auth/logout', { token: teacher.token })
ok('退出登录 200', logout.status === 200, `status=${logout.status}`)
const afterLogout = await call('GET', '/auth/me', { token: teacher.token })
ok('退出后同一令牌 401', afterLogout.status === 401, `status=${afterLogout.status}`)

const summary = {
  base,
  passed: results.filter(item => item.pass).length,
  failed: results.filter(item => !item.pass).length,
  results,
}
console.log(JSON.stringify({ summary }, null, 2))
