// 性能基线：学生做题列表接口在 C=10、N=300 下的延迟与吞吐。
const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const classID = process.env.CLASS_ID ?? 'b67d096f533b8e5de7054faa6ba45ee8'
const invite = process.env.INVITE_CODE ?? '793762C4B7'
const total = Number(process.env.BENCH_N ?? 300)
const concurrency = Number(process.env.BENCH_C ?? 10)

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
  return { status: response.status, text }
}

const teacher = (await call('POST', '/auth/token', { body: { username: 'dsmxap4rs5', password: 'verify-teacher-pass' } })).json?.token
const studentName = `bn_${Date.now().toString(36)}`
await call('POST', '/auth/register', { body: { username: studentName, name: '压测学生', password: 'bench-pass-2026' } })
const token = JSON.parse((await call('POST', '/auth/token', { body: { username: studentName, password: 'bench-pass-2026' } })).text).token
await call('POST', '/classes/join', { token, body: { code: invite } })

const request = () => call('GET', `/classes/${classID}/practice/papers`, { token })
for (let index = 0; index < 20; index++) await request()

const latencies = []
let failures = 0
const startedAt = process.hrtime.bigint()
let next = 0
async function worker() {
  while (true) {
    const index = next++
    if (index >= total) return
    const begin = process.hrtime.bigint()
    const response = await request()
    const elapsed = Number(process.hrtime.bigint() - begin) / 1e6
    if (response.status !== 200) failures++
    latencies.push(elapsed)
  }
}
await Promise.all(Array.from({ length: concurrency }, () => worker()))
const wallMs = Number(process.hrtime.bigint() - startedAt) / 1e6
latencies.sort((a, b) => a - b)
const percentile = p => latencies[Math.min(latencies.length - 1, Math.floor(latencies.length * p))]
const report = {
  endpoint: `GET /api/classes/{class_id}/practice/papers`,
  requests: total,
  concurrency,
  failures,
  wall_ms: Math.round(wallMs),
  rps: Number((total / (wallMs / 1000)).toFixed(1)),
  p50_ms: Number(percentile(0.5).toFixed(1)),
  p95_ms: Number(percentile(0.95).toFixed(1)),
  p99_ms: Number(percentile(0.99).toFixed(1)),
  max_ms: Number(latencies[latencies.length - 1].toFixed(1)),
}
console.log(JSON.stringify(report, null, 2))
process.exitCode = failures === 0 ? 0 : 1
