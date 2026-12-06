// 真实两页 PDF：生成合法 PDF → 上传 → 浏览器打开 → 检查内嵌与下载。
import { chromium } from 'playwright'

const base = 'http://127.0.0.1:18080'
const classID = process.env.CLASS_ID ?? 'b67d096f533b8e5de7054faa6ba45ee8'
const results = []
const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
}

// 生成带 xref 的两页 PDF。
function buildTwoPagePDF() {
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 5 0 R /Resources << /Font << /F1 7 0 R >> >> >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 6 0 R /Resources << /Font << /F1 7 0 R >> >> >>',
    null, null,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
  ]
  const streams = {
    4: 'BT /F1 20 Tf 40 120 Td (Page One - OSI Model) Tj ET',
    5: 'BT /F1 20 Tf 40 120 Td (Page Two - TCP Handshake) Tj ET',
  }
  let body = '%PDF-1.4\n'
  const offsets = []
  objects.forEach((value, index) => {
    offsets[index] = Buffer.byteLength(body)
    if (value === null) {
      const stream = streams[index]
      body += `${index + 1} 0 obj\n<< /Length ${Buffer.byteLength(stream)} >>\nstream\n${stream}\nendstream\nendobj\n`
      return
    }
    body += `${index + 1} 0 obj\n${value}\nendobj\n`
  })
  const xrefStart = Buffer.byteLength(body)
  body += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`
  offsets.forEach(offset => { body += `${String(offset).padStart(10, '0')} 00000 n \n` })
  body += `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xrefStart}\n%%EOF\n`
  return Buffer.from(body, 'binary')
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
const pdfBytes = buildTwoPagePDF()
record('生成两页 PDF', (pdfBytes.toString('binary').match(/\/Type \/Page\b/g) ?? []).length === 2)

const form = new FormData()
form.append('file', new Blob([pdfBytes], { type: 'application/pdf' }), 'two-pages.pdf')
form.append('title', '两页 PDF 验收')
const uploadResponse = await fetch(`${base}/api/classes/${classID}/handouts`, {
  method: 'POST', headers: { Authorization: `Bearer ${teacherToken}` }, body: form,
})
const uploaded = await uploadResponse.json()
record('上传两页 PDF', uploadResponse.status === 201, `status=${uploadResponse.status}`)

const preview = await fetch(`${base}/api/handouts/${uploaded.id}/file?preview=1`, { headers: { Authorization: `Bearer ${teacherToken}` } })
const served = Buffer.from(await preview.arrayBuffer()).toString('binary')
record('preview 返回完整两页内容', preview.status === 200 && (served.match(/\/Type \/Page\b/g) ?? []).length === 2,
  `status=${preview.status} pages=${(served.match(/\/Type \/Page\b/g) ?? []).length}`)

const browser = await chromium.launch()
const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
const pdfResponses = []
page.on('response', response => {
  if (response.url().includes(`/api/handouts/${uploaded.id}/file`)) pdfResponses.push(response)
})
await page.goto(base, { waitUntil: 'networkidle' })
await page.getByLabel('账号').fill('dsmxap4rs5')
await page.getByLabel('密码').fill('verify-teacher-pass')
await page.locator('button[type=submit]').click()
await page.waitForLoadState('networkidle')
await page.getByRole('button', { name: '讲义', exact: true }).click()
await page.waitForTimeout(700)
await page.locator('tr', { hasText: '两页 PDF 验收' }).locator('button.handout-open').click()
await page.waitForTimeout(4000)
record('内嵌框出现', await page.locator('iframe.reader-pdf').count() === 1)
const iframeStatuses = pdfResponses.map(response => response.status())
record('文件请求成功', iframeStatuses.length > 0 && iframeStatuses.every(status => status < 400), `statuses=${iframeStatuses.join(',')}`)
await page.screenshot({ path: 'tmp/ui-shots/47-two-page-pdf.png', fullPage: true })
record('下载入口保留', await page.getByRole('link', { name: '下载原文件' }).count() === 1)
await browser.close()

// 清理
await api('DELETE', `/handouts/${uploaded.id}`, { token: teacherToken })
console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
