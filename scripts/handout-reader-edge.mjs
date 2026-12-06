// 阅读器边界验收：删除后 404、退班后 403、空正文、HTML/图片语法按文字显示且无外链请求、768 视口。
import { chromium } from 'playwright'

const base = 'http://127.0.0.1:18080'
const classID = process.env.CLASS_ID ?? 'b67d096f533b8e5de7054faa6ba45ee8'
const shots = 'tmp/ui-shots'
const results = []
const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
}

async function api(method, path, { token, body } = {}) {
  const response = await fetch(`${base}/api${path}`, {
    method,
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  return { status: response.status, json: await response.json().catch(() => null) }
}

const teacherToken = (await api('POST', '/auth/token', { body: { username: 'dsmxap4rs5', password: 'verify-teacher-pass' } })).json?.token
const detail = await api('GET', `/classes/${classID}`, { token: teacherToken })
const invite = detail.json?.classroom?.invite_code

// 上传两份特殊文本：含脚本/图片语法；空白正文。
const uploadText = async (name, content, title) => {
  const form = new FormData()
  form.append('file', new Blob([content], { type: 'text/plain' }), name)
  form.append('title', title)
  const response = await fetch(`${base}/api/classes/${classID}/handouts`, {
    method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
  })
  return { status: response.status, json: await response.json() }
}
const dangerous = await uploadText('reader-danger.txt',
  '中文段落第一行\n\n<script>window.__pwned = true</script>\n![图片](http://example.invalid/tracker.png)\n' + '长行'.repeat(400), '危险语法样本')
const blank = await uploadText('reader-blank.txt', '   \n\n  ', '空白正文样本')
record('上传特殊文本样本', dangerous.status === 201 && blank.status === 201, `danger=${dangerous.status} blank=${blank.status}`)

const browser = await chromium.launch()
const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } })
const page = await context.newPage()
const externalRequests = []
await page.route('**/*', route => {
  const url = route.request().url()
  if (url.startsWith('http://example.invalid')) externalRequests.push(url)
  return route.continue()
})
const pageErrors = []
page.on('pageerror', error => pageErrors.push(String(error)))

await page.goto(base, { waitUntil: 'networkidle' })
await page.getByLabel('账号').fill('dsmxap4rs5')
await page.getByLabel('密码').fill('verify-teacher-pass')
await page.locator('button[type=submit]').click()
await page.waitForLoadState('networkidle')
await page.getByRole('button', { name: '讲义', exact: true }).click()
await page.waitForTimeout(800)

// 危险语法样本：按文字显示，不执行、不外链。
await page.locator('tr', { hasText: '危险语法样本' }).locator('button.handout-open').click()
await page.waitForTimeout(1000)
const bodyText = await page.locator('.reader-text').innerText()
record('脚本标签按文字显示', bodyText.includes('<script>'))
record('图片语法按文字显示', bodyText.includes('![图片]'))
const pwned = await page.evaluate(() => Boolean(window.__pwned))
record('脚本未执行', !pwned && pageErrors.length === 0, `errors=${pageErrors.length}`)
record('未向图片地址发请求', externalRequests.length === 0, `requests=${externalRequests.length}`)
const overflow768 = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
await page.setViewportSize({ width: 768, height: 900 })
await page.waitForTimeout(400)
const overflow768Value = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
record('768 视口无横向溢出', overflow768Value <= 1, `overflow=${overflow768Value}`)
await page.screenshot({ path: `${shots}/44-reader-768.png`, fullPage: true })
await page.setViewportSize({ width: 1440, height: 1000 })
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(500)

// 空正文
await page.locator('tr', { hasText: '空白正文样本' }).locator('button.handout-open').click()
await page.waitForTimeout(800)
record('空正文显示空态', await page.getByText('这份讲义没有可显示的正文。').count() === 1)
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(400)

// 404：列表加载后删除讲义，再从旧列表打开。
const target = page.locator('tr', { hasText: '空白正文样本' })
const targetID = blank.json?.id
await api('DELETE', `/handouts/${targetID}`, { token: teacherToken })
await target.locator('button.handout-open').click()
await page.waitForTimeout(800)
const notFoundText = await page.locator('.reader').innerText().catch(() => '')
record('删除后阅读显示不可用', notFoundText.includes('讲义不存在') || notFoundText.includes('404'), notFoundText.slice(0, 60))
record('404 可返回列表', await page.getByRole('button', { name: '← 返回讲义' }).count() === 1)
await page.screenshot({ path: `${shots}/45-reader-404.png`, fullPage: true })
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(400)
await context.close()

// 403：学生列表加载后教师移出该生，再打开讲义。
const studentName = `rd2_${Date.now().toString(36)}`
await api('POST', '/auth/register', { body: { username: studentName, name: '退班学生', password: 'reader-pass-2026' } })
const studentToken = (await api('POST', '/auth/token', { body: { username: studentName, password: 'reader-pass-2026' } })).json?.token
await api('POST', '/classes/join', { token: studentToken, body: { code: invite } })
const studentInfo = await api('GET', '/auth/me', { token: studentToken })

const studentContext = await browser.newContext({ viewport: { width: 1440, height: 900 } })
const studentPage = await studentContext.newPage()
await studentPage.goto(base, { waitUntil: 'networkidle' })
await studentPage.getByLabel('账号').fill(studentName)
await studentPage.getByLabel('密码').fill('reader-pass-2026')
await studentPage.locator('button[type=submit]').click()
await studentPage.waitForLoadState('networkidle')
await studentPage.getByRole('button', { name: '讲义', exact: true }).click()
await studentPage.waitForTimeout(800)
const studentRow = studentPage.locator('tr', { hasText: '危险语法样本' })
await api('DELETE', `/classes/${classID}/members/${studentInfo.json?.id}`, { token: teacherToken })
await studentRow.locator('button.handout-open').click()
await studentPage.waitForTimeout(800)
const forbiddenText = await studentPage.locator('.reader').innerText().catch(() => '')
record('退班后阅读显示无权限', forbiddenText.includes('无权') || forbiddenText.includes('403') || forbiddenText.includes('班级'), forbiddenText.slice(0, 60))
await studentPage.screenshot({ path: `${shots}/46-reader-403.png`, fullPage: true })
await studentContext.close()
await browser.close()

// 清理样本
for (const id of [dangerous.json?.id]) {
  if (id) await api('DELETE', `/handouts/${id}`, { token: teacherToken })
}

console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
