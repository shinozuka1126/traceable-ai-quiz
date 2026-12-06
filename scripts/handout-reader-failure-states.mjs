// 阅读失败反馈：PDF 503/403/404、TXT 断网后重试，均按 HTTP 状态判断而不是文案。
import { chromium } from 'playwright'

const base = 'http://127.0.0.1:18080'
const classID = process.env.CLASS_ID ?? 'b67d096f533b8e5de7054faa6ba45ee8'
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

// 准备一份 PDF 与一份 TXT。
const upload = async (name, type, bytes, title) => {
  const form = new FormData()
  form.append('file', new Blob([bytes], { type }), name)
  form.append('title', title)
  const response = await fetch(`${base}/api/classes/${classID}/handouts`, {
    method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
  })
  return await response.json()
}
const pdf = await upload('failure-test.pdf', 'application/pdf',
  Buffer.from('%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n' +
    '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF', 'binary'),
  '失败反馈 PDF')
const textHandout = await upload('failure-test.txt', 'text/plain', Buffer.from('网络重试样本正文\n'), '失败反馈 TXT')
record('准备样本', Boolean(pdf?.id && textHandout?.id), `pdf=${pdf?.id} txt=${textHandout?.id}`)

const browser = await chromium.launch()
const context = await browser.newContext({ viewport: { width: 1280, height: 900 } })
const page = await context.newPage()
await page.goto(base, { waitUntil: 'networkidle' })
await page.getByLabel('账号').fill('dsmxap4rs5')
await page.getByLabel('密码').fill('verify-teacher-pass')
await page.locator('button[type=submit]').click()
await page.waitForLoadState('networkidle')
await page.getByRole('button', { name: '讲义', exact: true }).click()
await page.waitForTimeout(800)

const pdfFileURL = `**/api/handouts/${pdf.id}/file*`
const textFileURL = `**/api/handouts/${textHandout.id}/file`

// 1. PDF 503：应有错误、重试与返回；重试后显示内嵌。
await page.route(pdfFileURL, route => route.fulfill({
  status: 503, contentType: 'application/json',
  body: JSON.stringify({ error: '存储暂不可用', request_id: 'REQ-PDF-503' }),
}))
await page.locator('tr', { hasText: '失败反馈 PDF' }).locator('button.handout-open').click()
await page.waitForTimeout(1200)
const pdfError = await page.locator('.reader .state.error').innerText().catch(() => '')
record('PDF 503 显示错误', pdfError.includes('存储暂不可用'), pdfError.slice(0, 60))
record('PDF 503 显示请求号', pdfError.includes('REQ-PDF-503'))
record('PDF 503 提供重试', await page.getByRole('button', { name: '重试' }).count() === 1)
record('PDF 503 保留返回', await page.getByRole('button', { name: '← 返回讲义' }).count() === 1)
record('PDF 503 不渲染内嵌框', await page.locator('iframe.reader-pdf').count() === 0)
await page.unroute(pdfFileURL)
await page.getByRole('button', { name: '重试' }).click()
await page.waitForTimeout(1500)
record('PDF 重试成功显示内嵌', await page.locator('iframe.reader-pdf').count() === 1)
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(500)

// 2. PDF 403：应显示无权限且不给重试。
await page.route(pdfFileURL, route => route.fulfill({
  status: 403, contentType: 'application/json',
  body: JSON.stringify({ error: '无权访问该班级', request_id: 'REQ-PDF-403' }),
}))
await page.locator('tr', { hasText: '失败反馈 PDF' }).locator('button.handout-open').click()
await page.waitForTimeout(1000)
const forbidden = await page.locator('.reader .state.error').innerText().catch(() => '')
record('PDF 403 显示无权限', forbidden.includes('无权访问该班级'), forbidden.slice(0, 60))
record('PDF 403 不提供重试', await page.getByRole('button', { name: '重试' }).count() === 0)
await page.unroute(pdfFileURL)
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(400)

// 3. PDF 404：提示不可用、无重试。
await page.route(pdfFileURL, route => route.fulfill({
  status: 404, contentType: 'application/json',
  body: JSON.stringify({ error: '讲义不存在', request_id: 'REQ-PDF-404' }),
}))
await page.locator('tr', { hasText: '失败反馈 PDF' }).locator('button.handout-open').click()
await page.waitForTimeout(900)
const missing = await page.locator('.reader .state.error').innerText().catch(() => '')
record('PDF 404 显示不可用', missing.includes('讲义不存在'), missing.slice(0, 40))
await page.unroute(pdfFileURL)
await page.getByRole('button', { name: '← 返回讲义' }).click()
await page.waitForTimeout(400)

// 4. TXT 断网：错误提示 + 重试；恢复后重试成功。
await page.route(textFileURL, route => route.abort('internetdisconnected'))
await page.locator('tr', { hasText: '失败反馈 TXT' }).locator('button.handout-open').click()
await page.waitForTimeout(1000)
const network = await page.locator('.reader .state.error').innerText().catch(() => '')
record('TXT 断网显示错误', network.includes('网络不可达'), network.slice(0, 40))
record('TXT 断网提供重试', await page.getByRole('button', { name: '重试' }).count() === 1)
await page.unroute(textFileURL)
await page.getByRole('button', { name: '重试' }).click()
await page.waitForTimeout(900)
record('TXT 重试成功显示正文', (await page.locator('.reader-text').innerText().catch(() => '')).includes('网络重试样本正文'))

await context.close()
await browser.close()

// 清理样本
for (const id of [pdf?.id, textHandout?.id]) {
  if (id) await api('DELETE', `/handouts/${id}`, { token: teacherToken })
}

console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
