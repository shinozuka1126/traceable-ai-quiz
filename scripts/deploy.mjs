#!/usr/bin/env node
// 一键自动部署：预检 → 构建 → 启动（含迁移）→ 等健康 → 健康门禁。
// 退出码：0 成功；1 任一步失败（并打印最近日志）。
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseEnv } from 'node:util'

const root = dirname(dirname(fileURLToPath(import.meta.url)))
const args = process.argv.slice(2)
const noBuild = args.includes('--no-build')
const timeoutArg = args.find(item => item.startsWith('--timeout='))
const healthTimeoutMs = timeoutArg ? Number(timeoutArg.split('=')[1]) * 1000 : 180_000

const startedAt = Date.now()
const step = (index, total, text) => console.log(`[deploy ${index}/${total}] ${text}`)
const fail = message => {
  console.error(`[deploy] 失败：${message}`)
  const logs = spawnSync('docker', ['compose', '--profile', 'platform', 'logs', '--no-color', '--tail', '40'], { cwd: root, encoding: 'utf8' })
  if (logs.stdout) console.error(logs.stdout.trim())
  process.exit(1)
}

const run = (command, commandArgs, { capture = false } = {}) => {
  const result = spawnSync(command, commandArgs, {
    cwd: root,
    stdio: capture ? 'pipe' : 'inherit',
    encoding: 'utf8',
  })
  if (result.error) return { ok: false, message: result.error.message }
  if (result.status !== 0) return { ok: false, message: `${command} 退出码 ${result.status}`, output: result.stdout }
  return { ok: true, output: result.stdout?.trim() ?? '' }
}

// 1. .env 预检（首次可自动生成）
step(1, 6, '检查 .env')
if (!existsSync(join(root, '.env'))) {
  console.log('[deploy] .env 不存在，调用 scripts/setup.ps1 生成初始配置')
  const setup = process.platform === 'win32'
    ? run('pwsh', ['-NoProfile', '-File', join(root, 'scripts', 'setup.ps1')])
    : { ok: false, message: '非 Windows 环境请先准备 .env' }
  if (!setup.ok || !existsSync(join(root, '.env'))) fail('.env 生成失败，请手工复制 .env.example 并填写密钥')
}
const env = parseEnv(readFileSync(join(root, '.env'), 'utf8'))
const port = env.WEB_PORT || '18080'
const healthHost = env.WEB_BIND_HOST === '0.0.0.0' ? '127.0.0.1' : (env.WEB_BIND_HOST || '127.0.0.1')
const baseURL = `http://${healthHost}:${port}`

// 2. Docker 预检
step(2, 6, '检查 Docker')
const docker = run('docker', ['info', '--format', '{{.ServerVersion}}'], { capture: true })
if (!docker.ok) fail('Docker 守护进程不可达，请先启动 Docker Desktop')
console.log(`[deploy] Docker ${docker.output}`)

// 3. Compose 配置预检
step(3, 6, '校验 Compose 配置')
const config = run('docker', ['compose', '--profile', 'platform', 'config', '--quiet'], { capture: true })
if (!config.ok) fail('Compose 配置不合法，运行 docker compose config 查看详情')

// 4. 构建镜像
if (noBuild) {
  step(4, 6, '跳过构建（--no-build）')
} else {
  step(4, 6, '构建 api / worker / web 镜像')
  if (!run('docker', ['compose', '--profile', 'platform', 'build']).ok) fail('镜像构建失败')
}

// 5. 启动并等待迁移与健康检查
step(5, 6, '启动服务（含迁移）并等待 healthy')
if (!run('docker', ['compose', '--profile', 'platform', 'up', '-d', '--wait']).ok) fail('服务启动或健康等待失败')

// 6. 应用健康门禁
step(6, 6, `健康检查 ${baseURL}/api/readyz`)
const deadline = Date.now() + healthTimeoutMs
let ready = null
while (Date.now() < deadline) {
  try {
    const response = await fetch(`${baseURL}/api/readyz`, { signal: AbortSignal.timeout(5000) })
    if (response.ok) { ready = response.status; break }
    ready = response.status
  } catch {
    ready = null
  }
  await new Promise(resolve => setTimeout(resolve, 2000))
}
if (ready !== 200) fail(`/api/readyz 未在 ${healthTimeoutMs / 1000}s 内返回 200（最后一次：${ready}）`)

let pageStatus = 0
try {
  const page = await fetch(baseURL, { signal: AbortSignal.timeout(5000) })
  pageStatus = page.status
} catch { /* 首页只作为附加检查 */ }
if (pageStatus !== 200) fail(`首页返回 ${pageStatus || '无响应'}`)

const ps = run('docker', ['compose', '--profile', 'platform', 'ps', '--format', 'table {{.Name}}\t{{.Status}}'], { capture: true })
console.log(ps.output ?? '')
console.log(JSON.stringify({
  status: 'deployed',
  readyz: ready,
  web: pageStatus,
  url: baseURL,
  duration_ms: Date.now() - startedAt,
}))
