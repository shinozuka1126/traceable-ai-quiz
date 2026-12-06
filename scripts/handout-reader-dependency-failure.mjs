// 真实依赖故障：停掉 MySQL 后读取讲义应得 503，恢复后重试成功。
import { execFileSync } from 'node:child_process'

const base = 'http://127.0.0.1:18080'
const container = 'traceable-ai-quiz-mysql-1'
const classID = 'b67d096f533b8e5de7054faa6ba45ee8'
const results = []
const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
}
const docker = (...args) => execFileSync('docker', args, { encoding: 'utf8' }).trim()

const token = (await (await fetch(`${base}/api/auth/token`, {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: 'dsmxap4rs5', password: 'verify-teacher-pass' }),
})).json()).token
const detail = await (await fetch(`${base}/api/classes/${classID}`, { headers: { Authorization: `Bearer ${token}` } })).json()
const handout = detail.handouts.find(item => item.title.startsWith('synthetic-'))
record('准备讲义', Boolean(handout?.id), `id=${handout?.id}`)

const getFile = async () => {
  try {
    const response = await fetch(`${base}/api/handouts/${handout.id}/file`, { headers: { Authorization: `Bearer ${token}` } })
    const body = await response.text().catch(() => '')
    return { status: response.status, requestID: response.headers.get('X-Request-ID') ?? '', body: body.slice(0, 120) }
  } catch (cause) {
    return { status: 0, requestID: '', body: String(cause) }
  }
}

const healthy = await getFile()
record('正常情况下读取成功', healthy.status === 200, `status=${healthy.status}`)

docker('stop', container)
await new Promise(resolve => setTimeout(resolve, 3000))
const failed = await getFile()
record('MySQL 停止后返回 503', failed.status === 503, `status=${failed.status} body=${failed.body}`)
record('503 带错误信息', failed.body.length > 0, failed.body.slice(0, 60))

docker('start', container)
let ready = false
for (let attempt = 0; attempt < 60; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 2000))
  const status = docker('inspect', '--format', '{{.State.Health.Status}}', container)
  if (status === 'healthy') { ready = true; break }
}
record('MySQL 恢复健康', ready)
await new Promise(resolve => setTimeout(resolve, 4000))
const recovered = await getFile()
record('恢复后重试成功', recovered.status === 200, `status=${recovered.status}`)

console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
