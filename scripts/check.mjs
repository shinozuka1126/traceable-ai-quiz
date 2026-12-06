import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { parseEnv } from 'node:util'

import { EXIT, GateError, runGate } from './gate.mjs'

// 一键门禁入口。退出码语义见 scripts/gate.mjs：
// 0 passed / 1 failed / 2 blocked（工具缺失、依赖不可达或门禁配置不合法）。
// 本门禁只覆盖各自步骤声明的范围，不代替数据库、真实模型与完整质量评测。

const config = parseEnv(readFileSync('.env.example', 'utf8'))
const wanted = (flag) => process.argv.includes(flag)

const tools = {
  node: () => ({ ok: true }),
  openspec: () =>
    existsSync('node_modules/@fission-ai/openspec/bin/openspec.js')
      ? { ok: true }
      : { ok: false, reason: '未安装 OpenSpec，请先执行 npm ci' },
  docker: () => {
    const result = spawnSync('docker', ['info', '--format', '{{.ServerVersion}}'], { encoding: 'utf8' })
    if (result.error) return { ok: false, reason: 'docker CLI 不可用' }
    if (result.status !== 0) return { ok: false, reason: 'Docker 守护进程不可达' }
    return { ok: true }
  },
}

// GOPROXY 只在显式提供时才传给构建；传空值会覆盖 Dockerfile 默认值，
// 反而把受限网络下的构建打回 proxy.golang.org。
const goProxy = process.env.GOPROXY ?? config.GOPROXY
const buildArgs = [
  ...['GO_IMAGE', 'NODE_IMAGE', 'NGINX_IMAGE', 'ALPINE_IMAGE']
    .flatMap((key) => ['--build-arg', `${key}=${config[key]}`]),
  ...(goProxy ? ['--build-arg', `GOPROXY=${goProxy}`] : []),
]
const openspec = 'node_modules/@fission-ai/openspec/bin/openspec.js'

const steps = [
  {
    id: 'gate-selftest',
    title: '门禁执行器单元测试',
    command: process.execPath,
    args: ['--test', 'scripts/gate.test.mjs', 'scripts/eval-dataset.test.mjs', 'scripts/eval-gate.test.mjs', 'scripts/eval-quick.test.mjs'],
    requires: ['node'],
  },
  {
    id: 'dataset',
    title: '评测数据集清单校验',
    command: process.execPath,
    args: ['scripts/eval-dataset.mjs', 'eval/datasets/quiz'],
    requires: ['node'],
  },
  {
    id: 'eval-fixtures',
    title: '评测门禁 fixture 三态校验',
    command: process.execPath,
    args: ['scripts/eval-gate-fixtures.mjs'],
    requires: ['node'],
  },
  {
    id: 'spec',
    title: 'OpenSpec 严格校验',
    command: process.execPath,
    args: [openspec, 'validate', '--all', '--strict'],
    requires: ['node', 'openspec'],
  },
  {
    id: 'contract',
    title: '契约与嵌入副本一致性',
    command: process.execPath,
    args: ['scripts/sync-openapi.mjs', '--check'],
    requires: ['node'],
  },
  {
    id: 'go',
    title: '容器内 go test 与 go vet',
    command: 'docker',
    args: ['build', ...buildArgs, '--target', 'backend-test', '.'],
    requires: ['docker'],
  },
  {
    id: 'frontend',
    title: '前端类型检查与构建',
    command: 'docker',
    args: ['build', ...buildArgs, '--target', 'frontend-build', '.'],
    requires: ['docker'],
  },
]

if (!wanted('--unit-only')) {
  steps.push({
    id: 'skeleton',
    title: '隔离容器骨架验收',
    command: process.execPath,
    args: ['scripts/skeleton-smoke.mjs'],
    requires: ['node', 'docker'],
  })
}

if (wanted('--list')) {
  for (const step of steps) {
    const toolsText = (step.requires ?? []).join(',') || '无'
    console.log(`${step.id}\t${step.title}\t需要: ${toolsText}`)
  }
  process.exit(EXIT.passed)
}

const execute = (step) => {
  const result = spawnSync(step.command, step.args, { stdio: 'inherit' })
  if (result.error) {
    console.error(`ERROR: 无法执行 ${step.command}：${result.error.message}`)
    return 1
  }
  return result.status ?? 1
}

let outcome
try {
  outcome = runGate({ steps, tools, execute })
} catch (error) {
  if (error instanceof GateError) {
    console.error(`BLOCKED: 门禁配置不合法：${error.message}`)
    process.exit(EXIT.blocked)
  }
  throw error
}

if (outcome.status === 'passed') {
  console.log(
    wanted('--unit-only')
      ? '门禁通过（--unit-only：未执行隔离容器骨架验收）。'
      : '门禁通过；不含数据库、真实模型与完整质量评测，见 docs/testing.md。',
  )
}

process.exit(outcome.exitCode)
