// 任务 1.3 浏览器验收：登录/会话、班级详情、讲义上传下载、知识库索引/检索/原文。
// 只访问 BASE_URL 指向的隔离环境；先由管理员创建唯一教师，再通过页面完成业务操作。
// 需要 ADMIN_USERNAME/ADMIN_PASSWORD；缺少配置或服务不可达时以退出码 2 阻断，不跳过业务段。
import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { chromium, expect } from '@playwright/test'

const base = process.env.BASE_URL
if (!base) throw new Error('请设置 BASE_URL，指向已经启动的 web 地址')
const adminUser = process.env.ADMIN_USERNAME
const adminPass = process.env.ADMIN_PASSWORD
if (!adminUser || !adminPass) {
  console.error('BLOCKED 缺少 ADMIN_USERNAME/ADMIN_PASSWORD，无法创建隔离教师，未执行浏览器验收。')
  process.exit(2)
}

const startedAt = new Date().toISOString()
const suffix = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
const password = `browser-${suffix}-pass`
const teacherName = `bt_${suffix}`.slice(0, 32)
const otherTeacherName = `bx_${suffix}`.slice(0, 32)
const studentName = `bs_${suffix}`.slice(0, 32)
const className = `浏览器验收班 ${suffix}`
const handoutTitle = `浏览器验收讲义 ${suffix}`
const handoutFilename = `browser-${suffix}.txt`
const handoutText = [
  `浏览器验收讲义 ${suffix}`,
  '课程考核方式：平时成绩占 40%，期末考试成绩占 60%。',
  '缺勤超过三分之一者不能参加期末考试。',
].join('\n') + '\n'
const handoutBytes = Buffer.from(handoutText, 'utf8')
const artifactDir = process.env.BROWSER_ARTIFACT_DIR ?? 'tmp/task13-browser-20261118'
mkdirSync(artifactDir, { recursive: true })

const results = []
const pageErrors = []
let page = null
let browser = null
let fatal = null
let adminToken = ''
let created = null
let uploaded = null
const sleep = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds))

function check(name, condition, detail = '') {
  const pass = Boolean(condition)
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
  if (!pass) process.exitCode = 1
}

async function api(method, path, { token, body, form } = {}) {
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const response = await fetch(`${base}/api${path}`, {
    method, headers, body: form ?? (body === undefined ? undefined : JSON.stringify(body)),
  })
  const text = await response.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch { /* 非 JSON 错误 */ }
  return { status: response.status, text, json, headers: response.headers }
}

async function loginToken(username, userPassword) {
  const response = await api('POST', '/auth/token', { body: { username, password: userPassword } })
  assert.equal(response.status, 200, `令牌签发失败 status=${response.status}`)
  assert.equal(typeof response.json?.token, 'string', '令牌响应缺少 token')
  return response.json.token
}

async function createTeacher(username, displayName, token) {
  const response = await api('POST', '/admin/teachers', {
    token,
    body: { username, name: displayName, password },
  })
  assert.equal(response.status, 201, `创建教师失败 status=${response.status} body=${response.text.slice(0, 160)}`)
}

const tab = name => page.locator('.tabs button').filter({ hasText: name }).first()
const classItem = name => page.locator('.class-list button').filter({ hasText: name }).first()
const handoutRow = title => page.locator('.handout-files tbody tr, .index-ledger > li').filter({ hasText: title }).first()
const alert = () => page.getByRole('alert').last()

async function selectClass(name) {
  await page.locator('.class-switch').click()
  await expect(classItem(name)).toBeVisible({ timeout: 15000 })
  await classItem(name).click()
  await expect(page.getByRole('heading', { level: 1, name, exact: false })).toBeVisible({ timeout: 15000 })
  await page.getByRole('button', { name: '讲义', exact: true }).click()
}

async function waitResponse(method, pathname) {
  return page.waitForResponse(response => response.request().method() === method && new URL(response.url()).pathname === pathname)
}

async function expectAlertText(fragment) {
  await expect(alert()).toContainText(fragment, { timeout: 10000 })
}

try {
  const health = await fetch(`${base}/health`).catch(() => null)
  if (!health || !health.ok) {
    console.error(`BLOCKED ${base}/health 不可达或非 200，未执行浏览器验收。`)
    process.exit(2)
  }
  const adminTokenResponse = await api('POST', '/auth/token', { body: { username: adminUser, password: adminPass } })
  if (adminTokenResponse.status !== 200 || typeof adminTokenResponse.json?.token !== 'string') {
    console.error(`BLOCKED 管理员令牌获取失败 status=${adminTokenResponse.status}，未执行浏览器验收。`)
    process.exit(2)
  }
  adminToken = adminTokenResponse.json.token
  await createTeacher(teacherName, '浏览器验收教师', adminToken)
  await createTeacher(otherTeacherName, '浏览器验收他班教师', adminToken)
  const teacherToken = await loginToken(teacherName, password)

  browser = await chromium.launch({
    headless: true,
    ...(process.env.BROWSER_CHANNEL ? { channel: process.env.BROWSER_CHANNEL } : {}),
  })
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, acceptDownloads: true })
  page = await context.newPage()
  page.on('pageerror', error => pageErrors.push(error.message))

  // 1. 会话加载、失败与重试；三视口登录页布局。
  await page.route('**/api/auth/me', async route => { await sleep(900); await route.continue().catch(() => {}) })
  await page.goto(base)
  await expect(page.getByText('正在检查登录状态…', { exact: false })).toBeVisible()
  await expect(page.getByText('登录基础平台', { exact: false })).toBeVisible({ timeout: 15000 })
  await page.unroute('**/api/auth/me')
  for (const width of [1440, 768, 375]) {
    await page.setViewportSize({ width, height: 900 })
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), `${width}px 登录页水平溢出`)
    await page.screenshot({ path: join(artifactDir, `login-${width}.png`), fullPage: true })
  }
  await page.setViewportSize({ width: 1440, height: 900 })

  await page.route('**/api/auth/me', route => route.fulfill({
    status: 503, contentType: 'application/json',
    body: JSON.stringify({ error: '会话服务暂不可用', request_id: 'REQ-SESSION-503' }),
  }))
  await page.reload()
  await expectAlertText('会话服务暂不可用')
  check('会话探测 503 显示请求号', (await alert().textContent())?.includes('REQ-SESSION-503'))
  await page.unroute('**/api/auth/me')
  await page.getByRole('button', { name: '重试', exact: true }).click()
  await expect(page.getByText('登录基础平台', { exact: false })).toBeVisible()

  // 2. 登录、班级列表加载/空态/失败重试。
  await page.route('**/api/classes', async route => { await sleep(900); await route.continue().catch(() => {}) })
  await page.getByLabel('账号').fill(teacherName)
  await page.getByLabel('密码').fill(password)
  await page.locator('form').getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.locator('.content').getByText('正在加载班级…', { exact: false })).toBeVisible()
  await expect(page.locator('.class-switch')).toBeVisible()
  await expect(page.locator('.content').getByText('尚无班级。', { exact: false })).toBeVisible({ timeout: 15000 })
  await page.unroute('**/api/classes')

  await page.route('**/api/classes', route => route.fulfill({
    status: 503, contentType: 'application/json',
    body: JSON.stringify({ error: '班级列表暂不可用', request_id: 'REQ-CLASSES-503' }),
  }))
  await page.reload()
  await expectAlertText('班级列表暂不可用')
  check('班级列表 503 显示请求号', (await alert().textContent())?.includes('REQ-CLASSES-503'))
  await page.unroute('**/api/classes')
  await page.getByRole('button', { name: '重试', exact: true }).first().click()
  await expect(page.locator('.content').getByText('尚无班级。', { exact: false })).toBeVisible()

  // 3. 通过页面创建班级，验证详情加载、邀请码与讲义空态。
  const detailDelayPattern = new RegExp('/api/classes/[^/]+$')
  await page.route(detailDelayPattern, async route => { await sleep(900); await route.continue().catch(() => {}) })
  await page.locator('.class-switch').click()
  await page.getByPlaceholder('班级名称').fill(className)
  await page.getByPlaceholder('描述（可选）').fill('浏览器回归合成班级')
  const createPromise = page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/classes')
  await page.getByRole('button', { name: '创建', exact: true }).click()
  const createResponse = await createPromise
  assert.equal(createResponse.status(), 201, `创建班级失败 status=${createResponse.status()}`)
  created = await createResponse.json()
  assert.equal(typeof created.id, 'string')
  await expect(page.getByText('正在加载班级详情…', { exact: false })).toBeVisible()
  await selectClass(className)
  await page.unroute(detailDelayPattern)
  const detailPattern = new RegExp(`/api/classes/${created.id}$`)
  await tab('成员').click()
  await expect(page.getByText('邀请码：', { exact: false })).toBeVisible()
  await tab('讲义').click()
  await expect(page.getByText('本班尚无讲义', { exact: false })).toBeVisible()
  await page.screenshot({ path: join(artifactDir, 'class-detail-1440.png'), fullPage: true })

  await tab('成员').click()
  await expect(page.getByText('暂无学生成员。', { exact: false })).toBeVisible()
  await tab('讲义').click()

  // 4. 知识库空态与无索引检索空态。
  await tab('知识库').click()
  await expect(page.getByText('本班尚无讲义，上传后可建立索引。', { exact: false })).toBeVisible()
  await page.getByLabel('问题或关键词').fill('考核方式')
  const noReadyPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/search`)
  await page.getByRole('button', { name: '检索', exact: true }).click()
  const noReadyResponse = await noReadyPromise
  assert.equal(noReadyResponse.status(), 200)
  await expect(page.getByText('尚无可检索的讲义', { exact: false })).toBeVisible()
  check('无索引检索返回 no_ready_documents 空态', (await noReadyResponse.json())?.status === 'no_ready_documents')
  await tab('讲义').click()

  // 上传表单默认收起：先展开再选文件。
  const ensureUploadForm = async () => {
    if (await page.locator('#handout-file').count() === 0) {
      await page.getByRole('button', { name: '上传讲义', exact: true }).click()
      await page.locator('#handout-file').waitFor()
    }
  }

  // 5. 非法上传由真实服务拒绝；有效上传先注入 503 再重试成功。
  await ensureUploadForm()
  await page.locator('#handout-file').setInputFiles({ name: 'invalid.txt', mimeType: 'text/plain', buffer: Buffer.from([0, 1, 2, 3]) })
  const invalidPromise = waitResponse('POST', `/api/classes/${created.id}/handouts`)
  await page.getByRole('button', { name: '上传讲义', exact: true }).click()
  const invalidResponse = await invalidPromise
  assert.equal(invalidResponse.status(), 400, '非法 TXT 上传应返回 400')
  await expectAlertText('TXT/MD 须为非空 UTF-8 文本')
  check('非法上传显示请求号', (await alert().textContent())?.includes('请求号'))
  check('非法上传不产生讲义行', await page.getByText('invalid.txt', { exact: false }).count() === 0)

  await ensureUploadForm()
  await page.locator('#handout-file').setInputFiles({ name: handoutFilename, mimeType: 'text/plain', buffer: handoutBytes })
  await page.getByLabel('标题（可选）').fill(handoutTitle)
  const uploadPattern = new RegExp(`/api/classes/${created.id}/handouts$`)
  await page.route(uploadPattern, async route => {
    if (route.request().method() !== 'POST') return route.continue().catch(() => {})
    await sleep(700)
    await route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ error: '上传服务暂不可用', request_id: 'REQ-UPLOAD-503' }) })
  })
  const uploadFailPromise = waitResponse('POST', `/api/classes/${created.id}/handouts`)
  await page.getByRole('button', { name: '上传讲义', exact: true }).click()
  await expect(page.getByRole('button', { name: '上传中…', exact: true })).toBeVisible()
  const uploadFailResponse = await uploadFailPromise
  assert.equal(uploadFailResponse.status(), 503)
  await expectAlertText('上传服务暂不可用')
  check('上传 503 显示请求号', (await alert().textContent())?.includes('REQ-UPLOAD-503'))
  await page.unroute(uploadPattern)

  const uploadPromise = waitResponse('POST', `/api/classes/${created.id}/handouts`)
  await page.getByRole('button', { name: '上传讲义', exact: true }).click()
  const uploadResponse = await uploadPromise
  assert.equal(uploadResponse.status(), 201, `重试上传失败 status=${uploadResponse.status()}`)
  uploaded = await uploadResponse.json()
  assert.equal(typeof uploaded.id, 'string')
  await expect(handoutRow(handoutTitle)).toBeVisible({ timeout: 15000 })
  check('上传成功后详情显示讲义', await handoutRow(handoutTitle).count() === 1)

  // 6. 浏览器下载事件与逐字节比对。
  const [handoutDownload] = await Promise.all([
    page.waitForEvent('download'),
    handoutRow(handoutTitle).getByRole('link', { name: '下载原文件', exact: true }).click(),
  ])
  const handoutPath = join(artifactDir, `download-${handoutFilename}`)
  await handoutDownload.saveAs(handoutPath)
  check('下载讲义字节一致', readFileSync(handoutPath).equals(handoutBytes), `bytes=${readFileSync(handoutPath).length}`)

  // 7. 学生加入后刷新页面，成员标签显示真实成员。
  const registered = await api('POST', '/auth/register', { body: { username: studentName, name: '浏览器学生', password } })
  assert.equal(registered.status, 200, `学生注册失败 status=${registered.status}`)
  const studentToken = await loginToken(studentName, password)
  const joined = await api('POST', '/classes/join', { token: studentToken, body: { code: created.invite_code } })
  assert.equal(joined.status, 200, `学生加入失败 status=${joined.status}`)
  await page.reload()
  await selectClass(className)
  await tab('成员').click()
  const memberRow = page.locator('.roster-grid > li').filter({ hasText: '浏览器学生' }).first()
  await expect(memberRow).toBeVisible()
  check('成员表显示同班学生角色', (await memberRow.textContent())?.includes('学生'))

  // 8. 知识库加载/失败重试、索引失败重试、状态轮询与检索。
  await tab('知识库').click()
  await expect(page.getByRole('heading', { name: '索引状态', exact: true })).toBeVisible()
  await expect(handoutRow(handoutTitle)).toBeVisible({ timeout: 15000 })

  await page.route('**/api/classes/*/knowledge/documents', route => route.fulfill({
    status: 503, contentType: 'application/json',
    body: JSON.stringify({ error: '索引状态暂不可用', request_id: 'REQ-DOCS-503' }),
  }))
  await tab('讲义').click()
  await tab('知识库').click()
  await expectAlertText('索引状态暂不可用')
  check('索引状态 503 显示请求号', (await alert().textContent())?.includes('REQ-DOCS-503'))
  await page.unroute('**/api/classes/*/knowledge/documents')
  await page.getByRole('button', { name: '重试', exact: true }).last().click()
  await expect(handoutRow(handoutTitle)).toBeVisible()

  const indexPattern = new RegExp(`/api/classes/${created.id}/knowledge/documents/${uploaded.id}/index$`)
  await page.route(indexPattern, route => route.fulfill({
    status: 503, contentType: 'application/json',
    body: JSON.stringify({ error: '索引任务暂不可用', request_id: 'REQ-INDEX-503' }),
  }))
  let indexPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/documents/${uploaded.id}/index`)
  await handoutRow(handoutTitle).getByRole('button', { name: '建立索引', exact: true }).click()
  assert.equal((await indexPromise).status(), 503)
  await expectAlertText('索引任务暂不可用')
  check('索引 503 显示请求号', (await alert().textContent())?.includes('REQ-INDEX-503'))
  await page.unroute(indexPattern)
  await page.getByRole('button', { name: '重试', exact: true }).last().click()
  await expect(handoutRow(handoutTitle)).toBeVisible()
  indexPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/documents/${uploaded.id}/index`)
  await handoutRow(handoutTitle).getByRole('button', { name: '建立索引', exact: true }).click()
  assert.equal((await indexPromise).status(), 202, '建立索引应返回 202')

  let status = ''
  const deadline = Date.now() + 45000
  while (Date.now() < deadline) {
    const documents = await api('GET', `/classes/${created.id}/knowledge/documents`, { token: teacherToken })
    status = documents.json?.documents?.find(document => document.handout_id === uploaded.id)?.status ?? ''
    if (['ready', 'failed', 'unsupported'].includes(status)) break
    await sleep(500)
  }
  check('索引在 45 秒内 ready', status === 'ready', `status=${status}`)
  await tab('讲义').click()
  await tab('知识库').click()
  await expect(handoutRow(handoutTitle).getByText('可检索', { exact: true })).toBeVisible({ timeout: 15000 })

  await page.getByLabel('问题或关键词').fill('考核方式')
  const searchPattern = new RegExp(`/api/classes/${created.id}/knowledge/search$`)
  await page.route(searchPattern, async route => { await sleep(700); await route.continue().catch(() => {}) })
  const keywordPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/search`)
  await page.getByRole('button', { name: '检索', exact: true }).click()
  await expect(page.getByText('正在检索…', { exact: false })).toBeVisible()
  const keywordResponse = await keywordPromise
  assert.equal(keywordResponse.status(), 200)
  await page.unroute(searchPattern)
  const keyword = await keywordResponse.json()
  await expect(page.locator('.hits li').first()).toBeVisible()
  check('关键字检索命中并显示正文', (await page.locator('.hits li').first().textContent())?.includes('40%'))
  check('检索结果带来源定位', typeof keyword?.hits?.[0]?.locator?.label === 'string' && keyword.hits[0].locator.label.length > 0, `locator=${keyword?.hits?.[0]?.locator?.label}`)

  await page.getByLabel('问题或关键词').fill('不存在的关键词zzz')
  const noMatchPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/search`)
  await page.getByRole('button', { name: '检索', exact: true }).click()
  const noMatchResponse = await noMatchPromise
  check('无匹配检索返回 no_matches', (await noMatchResponse.json())?.status === 'no_matches')
  await expect(page.getByText('资料中未找到相关内容', { exact: false })).toBeVisible()

  // 9. 真实依赖不可达：停用网关替身后向量检索 503，恢复后重试成功。
  const down = await fetch('http://127.0.0.1:8082/__control/down', { method: 'POST' }).catch(() => null)
  assert.ok(down?.ok, '网关替身控制接口不可用，无法验证依赖不可达')
  await page.getByLabel('问题或关键词').fill('期末考试')
  await page.getByLabel('模式').selectOption('vector')
  const dependencyPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/search`)
  await page.getByRole('button', { name: '检索', exact: true }).click()
  const dependencyResponse = await dependencyPromise
  check('网关不可达时向量检索 503', dependencyResponse.status() === 503, `status=${dependencyResponse.status()}`)
  await expectAlertText('请求号')
  check('依赖故障不伪装为空列表', await page.getByText('资料中未找到相关内容', { exact: false }).count() === 0)
  const up = await fetch('http://127.0.0.1:8082/__control/up', { method: 'POST' }).catch(() => null)
  assert.ok(up?.ok, '网关替身恢复失败')
  const recoveredPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/search`)
  await page.getByRole('button', { name: '检索', exact: true }).click()
  const recoveredResponse = await recoveredPromise
  check('网关恢复后向量检索重试成功', recoveredResponse.status() === 200 && (await recoveredResponse.json())?.hits?.length > 0, `status=${recoveredResponse.status()}`)

  // 10. 查看原文、定位与下载原讲义。
  await page.getByLabel('模式').selectOption('keyword')
  await page.getByLabel('问题或关键词').fill('考核方式')
  const sourceSearchPromise = waitResponse('POST', `/api/classes/${created.id}/knowledge/search`)
  await page.getByRole('button', { name: '检索', exact: true }).click()
  assert.equal((await sourceSearchPromise).status(), 200)
  await expect(page.locator('.hits li').first()).toBeVisible()
  const sourcePromise = page.waitForResponse(response => new URL(response.url()).pathname.includes('/knowledge/chunks/') && new URL(response.url()).pathname.endsWith('/source'))
  await page.locator('.hits li').first().getByRole('button', { name: '查看原文', exact: true }).click()
  assert.equal((await sourcePromise).status(), 200)
  await expect(page.locator('.source')).toContainText('40%')
  check('原文面板显示定位', (await page.locator('.source .meta').textContent())?.length > 0)
  const [sourceDownload] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('link', { name: '下载原讲义', exact: true }).click(),
  ])
  const sourcePath = join(artifactDir, `download-source-${handoutFilename}`)
  await sourceDownload.saveAs(sourcePath)
  check('原文下载字节一致', readFileSync(sourcePath).equals(handoutBytes), `bytes=${readFileSync(sourcePath).length}`)

  // 11. 服务端权限、未登录、资源不存在与跨班响应。
  const anonymous = await api('GET', '/classes')
  check('未登录班级列表 401', anonymous.status === 401, `status=${anonymous.status}`)
  const missingClass = await api('GET', '/classes/does-not-exist', { token: teacherToken })
  check('不存在班级 404', missingClass.status === 404, `status=${missingClass.status}`)
  const missingHandout = await api('GET', '/handouts/does-not-exist/file', { token: teacherToken })
  check('不存在讲义下载 404', missingHandout.status === 404, `status=${missingHandout.status}`)

  const otherToken = await loginToken(otherTeacherName, password)
  const crossClass = await api('GET', `/classes/${created.id}`, { token: otherToken })
  check('跨班读取班级 403', crossClass.status === 403, `status=${crossClass.status}`)
  check('跨班响应不含讲义正文', !crossClass.text.includes('40%') && !crossClass.text.includes(handoutTitle))
  const crossDownload = await api('GET', `/handouts/${uploaded.id}/file`, { token: otherToken })
  check('跨班下载讲义 403 且无文件正文', crossDownload.status === 403 && !crossDownload.text.includes('40%'), `status=${crossDownload.status}`)
  const crossSearch = await api('POST', `/classes/${created.id}/knowledge/search`, { token: otherToken, body: { query: '考核方式', mode: 'keyword', top_k: 5 } })
  check('跨班检索 403 且不泄露命中', crossSearch.status === 403 && !crossSearch.text.includes('40%'), `status=${crossSearch.status}`)
  const otherClasses = await api('GET', '/classes', { token: otherToken })
  check('他班教师列表不含目标班级', Array.isArray(otherClasses.json) && !otherClasses.json.some(item => item.id === created.id))

  const otherContext = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const otherPage = await otherContext.newPage()
  otherPage.on('pageerror', error => pageErrors.push(`other:${error.message}`))
  await otherPage.goto(base)
  await otherPage.getByLabel('账号').fill(otherTeacherName)
  await otherPage.getByLabel('密码').fill(password)
  await otherPage.locator('form').getByRole('button', { name: '登录', exact: true }).click()
  await expect(otherPage.locator('.class-switch')).toBeVisible()
  await expect(otherPage.locator('.content').getByText('尚无班级。', { exact: false })).toBeVisible()
  check('他班教师页面不显示目标班级', await otherPage.getByText(className, { exact: false }).count() === 0)
  check('他班教师页面不显示目标讲义', await otherPage.getByText(handoutTitle, { exact: false }).count() === 0)
  await otherContext.close()

  const anonymousContext = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const anonymousPage = await anonymousContext.newPage()
  await anonymousPage.goto(base)
  await expect(anonymousPage.getByText('登录基础平台', { exact: false })).toBeVisible()
  check('未登录页面不显示班级或讲义', await anonymousPage.getByText(className, { exact: false }).count() === 0 && await anonymousPage.getByText(handoutTitle, { exact: false }).count() === 0)
  await anonymousContext.close()

  // 12. 详情 403 的页面错误与重试（真实跨班 403 已在上方服务端校验）。
  await page.reload()
  await expect(page.locator('.class-switch')).toBeVisible()
  await page.route(detailPattern, route => route.fulfill({
    status: 403, contentType: 'application/json',
    body: JSON.stringify({ error: '无权访问该班级', request_id: 'REQ-DETAIL-403' }),
  }))
  await page.locator('.class-switch').click()
  await classItem(className).click()
  await expectAlertText('无权访问该班级')
  check('详情 403 显示请求号', (await alert().textContent())?.includes('REQ-DETAIL-403'))
  check('详情 403 不显示受保护讲义标题', await page.getByText(handoutTitle, { exact: false }).count() === 0)
  await page.unroute(detailPattern)
  await page.getByRole('button', { name: '重试', exact: true }).last().click()
  await expect(page.getByRole('heading', { level: 1, name: className, exact: false })).toBeVisible()

  // 13. 三视口检查班级详情/知识库无水平溢出。
  for (const width of [1440, 768, 375]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto(base)
    await selectClass(className)
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), `${width}px 班级详情水平溢出`)
    await page.screenshot({ path: join(artifactDir, `classes-${width}.png`), fullPage: true })
    await tab('知识库').click()
    await expect(handoutRow(handoutTitle)).toBeVisible()
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), `${width}px 知识库水平溢出`)
    await page.screenshot({ path: join(artifactDir, `knowledge-${width}.png`), fullPage: true })
  }
  check('三视口班级/知识库无水平溢出', true, '1440/768/375 px')
  check('无页面 JavaScript 异常', pageErrors.length === 0, pageErrors.join('; '))
} catch (error) {
  fatal = error
  process.exitCode = 1
  console.error(`FATAL ${error?.stack ?? error}`)
  if (page) {
    try { await page.screenshot({ path: join(artifactDir, 'failure.png'), fullPage: true }) } catch { /* 页面已关闭 */ }
  }
} finally {
  const summary = {
    startedAt,
    finishedAt: new Date().toISOString(),
    base,
    resources: { teacher: teacherName, otherTeacher: otherTeacherName, student: studentName, classID: created?.id ?? null, handoutID: uploaded?.id ?? null },
    results,
    pageErrors,
    fatal: fatal ? String(fatal.message ?? fatal) : null,
  }
  try {
    writeFileSync(join(artifactDir, 'browser-results.json'), JSON.stringify(summary, null, 2))
  } catch (error) {
    console.error(`WARN 无法写入结果 JSON：${error.message}`)
  }
  if (browser) await browser.close().catch(() => {})
  console.log(JSON.stringify({ summary }, null, 2))
  process.exit(process.exitCode ?? 0)
}
