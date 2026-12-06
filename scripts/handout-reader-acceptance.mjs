// 讲义站内阅读验收：列表入口、上传折叠、TXT 阅读、两种返回、授权可见性、375 视口。
import { chromium } from 'playwright'

const base = 'http://127.0.0.1:18080'
const classID = 'b67d096f533b8e5de7054faa6ba45ee8'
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

const teacherLogin = await api('POST', '/auth/token', { body: { username: 'dsmxap4rs5', password: 'verify-teacher-pass' } })
const teacherToken = teacherLogin.json?.token

// 清理历史测试 PDF
const existing = await api('GET', `/classes/${classID}`, { token: teacherToken })
for (const handout of existing.json?.handouts ?? []) {
  if (handout.title === '阅读测试 PDF') {
    await api('DELETE', `/handouts/${handout.id}`, { token: teacherToken })
  }
}

// 上传一份最小的 PDF（内容不是真实版式，只用于验证 preview 响应与入口）。
const pdfBytes = Buffer.from(
  '%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n' +
  '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF', 'binary')
const form = new FormData()
form.append('file', new Blob([pdfBytes], { type: 'application/pdf' }), 'reader-test.pdf')
form.append('title', '阅读测试 PDF')
const uploaded = await fetch(`${base}/api/classes/${classID}/handouts`, {
  method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
})
const pdf = await uploaded.json()
record('上传测试 PDF', uploaded.status === 201, `status=${uploaded.status} id=${pdf?.id}`)

// 后端 preview 行为：inline + application/pdf；不带 preview 为附件。
const previewResponse = await fetch(`${base}/api/handouts/${pdf.id}/file?preview=1`, { headers: { Authorization: `Bearer ${teacherToken}` } })
record('preview=1 返回 PDF inline', previewResponse.status === 200
  && previewResponse.headers.get('content-type') === 'application/pdf'
  && (previewResponse.headers.get('content-disposition') ?? '').startsWith('inline'),
  `type=${previewResponse.headers.get('content-type')} disp=${previewResponse.headers.get('content-disposition')}`)
const attachmentResponse = await fetch(`${base}/api/handouts/${pdf.id}/file`, { headers: { Authorization: `Bearer ${teacherToken}` } })
record('无 preview 返回附件', (attachmentResponse.headers.get('content-disposition') ?? '').startsWith('attachment'))

const browser = await chromium.launch()
const teacher = await browser.newContext({ viewport: { width: 1440, height: 1000 } })
const page = await teacher.newPage()
await page.goto(base, { waitUntil: 'networkidle' })
await page.getByLabel('账号').fill('dsmxap4rs5')
await page.getByLabel('密码').fill('verify-teacher-pass')
await page.locator('button[type=submit]').click()
await page.waitForLoadState('networkidle')
await page.getByRole('button', { name: '讲义', exact: true }).click()
await page.waitForTimeout(800)

record('上传表单默认收起', await page.locator('form.inline-form').count() === 0)
await page.getByRole('button', { name: '上传讲义' }).click()
record('展开后出现上传表单', await page.locator('form.inline-form').count() === 1)
await page.getByRole('button', { name: '收起上传' }).click()
await page.waitForTimeout(300)
record('再次收起', await page.locator('form.inline-form').count() === 0)

// 可读标题（TXT）入口
const openButtons = page.locator('button.handout-open')
record('可读讲义标题是按钮', await openButtons.count() >= 3, `count=${await openButtons.count()}`)
const textButton = page.locator('tr', { hasText: 'synthetic-' }).first().locator('button.handout-open')
const firstTitle = await textButton.innerText()
await textButton.click()
await page.waitForTimeout(1200)
record('进入阅读视图', await page.locator('.reader').count() === 1, firstTitle)
record('文本正文非空', (await page.locator('.reader-text').innerText()).trim().length > 0)
record('提供下载原文件', await page.getByRole('link', { name: '下载原文件' }).count() === 1)
await page.screenshot({ path: `${shots}/40-reader-text.png`, fullPage: true })

await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(600)
record('返回列表', await page.locator('.reader').count() === 0)
const focused = await page.evaluate(() => document.activeElement?.id ?? '')
record('焦点回到原行', focused.startsWith('handout-title-'), `active=${focused}`)

// 浏览器后退同样返回列表
await textButton.click()
await page.waitForTimeout(800)
await page.goBack()
await page.waitForTimeout(600)
record('浏览器后退返回列表', await page.locator('.reader').count() === 0)

// PDF 入口与内嵌
const pdfRow = page.locator('tr', { hasText: '阅读测试 PDF' })
await pdfRow.getByRole('button').first().click()
await page.waitForTimeout(1200)
record('PDF 阅读使用内嵌', await page.locator('iframe.reader-pdf').count() === 1)
record('PDF 页提供下载', await page.getByRole('link', { name: '下载原文件' }).count() === 1)
await page.screenshot({ path: `${shots}/41-reader-pdf.png`, fullPage: true })
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(500)

// 375 视口无横向溢出
await page.setViewportSize({ width: 375, height: 812 })
await page.waitForTimeout(400)
await textButton.click()
await page.waitForTimeout(900)
const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
record('375 视口无横向溢出', overflow <= 1, `overflow=${overflow}`)
await page.screenshot({ path: `${shots}/42-reader-375.png`, fullPage: true })
await teacher.close()

// 学生视角：没有上传与删除
const studentName = `rd_${Date.now().toString(36)}`
await api('POST', '/auth/register', { body: { username: studentName, name: '阅读学生', password: 'reader-pass-2026' } })
const studentLogin = await api('POST', '/auth/token', { body: { username: studentName, password: 'reader-pass-2026' } })
const invite = (await api('GET', `/classes/${classID}`, { token: teacherToken })).json?.classroom?.invite_code
await api('POST', '/classes/join', { token: studentLogin.json?.token, body: { code: invite } })

const student = await browser.newContext({ viewport: { width: 1440, height: 900 } })
const studentPage = await student.newPage()
await studentPage.goto(base, { waitUntil: 'networkidle' })
await studentPage.getByLabel('账号').fill(studentName)
await studentPage.getByLabel('密码').fill('reader-pass-2026')
await studentPage.locator('button[type=submit]').click()
await studentPage.waitForLoadState('networkidle')
await studentPage.getByRole('button', { name: '讲义', exact: true }).click()
await studentPage.waitForTimeout(800)
record('学生看不到上传', await studentPage.getByRole('button', { name: '上传讲义' }).count() === 0)
record('学生看不到删除', await studentPage.getByRole('button', { name: '删除' }).count() === 0)
await studentPage.locator('button.handout-open').first().click()
await studentPage.waitForTimeout(1000)
record('学生可阅读讲义', await studentPage.locator('.reader').count() === 1)
await studentPage.screenshot({ path: `${shots}/43-student-reader.png`, fullPage: true })
await student.close()
await browser.close()

console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length, shots }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
