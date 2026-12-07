#!/usr/bin/env node
/**
 * 在真实构建镜像内运行 Go 漏洞扫描。
 *
 * 退出码：
 *   0  无代码可达漏洞，且工具链/扫描器证据完整
 *   1  仍有可达漏洞、工具链版本不符，或构建/测试失败
 *   2  Docker、镜像仓库、模块代理或漏洞数据库不可达，或镜像配置漂移
 *
 * 只读取 .env.example 的镜像引用；若根目录存在 .env，还会核对两者的
 * GO_IMAGE 是否一致，避免扫描模板镜像却用另一镜像部署。docker 输出
 * 原样回显，便于把原始错误保留到验证记录中。
 */
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'
import { parseEnv } from 'node:util'

export const EXPECTED_GO = 'go1.26.11'
export const EXPECTED_SCANNER = 'govulncheck@v1.9.0'
export const IMAGE_KEYS = ['GO_IMAGE', 'NODE_IMAGE', 'NGINX_IMAGE', 'ALPINE_IMAGE']
const IMAGE_RE = /^[^\s@]+@sha256:[0-9a-f]{64}$/i

class CliExit extends Error {
  constructor(code) {
    super(`exit ${code}`)
    this.code = code
  }
}

export function validateImages(config) {
  const errors = []
  for (const key of IMAGE_KEYS) {
    const value = (config[key] ?? '').trim()
    if (!value) {
      errors.push(`${key} 为空`)
    } else if (!IMAGE_RE.test(value)) {
      errors.push(`${key} 必须是带 64 位 sha256 摘要的镜像引用`)
    }
  }
  return errors
}

export function imageDriftError(localConfig, templateImage) {
  const localImage = (localConfig.GO_IMAGE ?? '').trim()
  if (!localImage) {
    return '根目录 .env 存在但未设置 GO_IMAGE；实际部署镜像无法确认。'
  }
  if (localImage !== templateImage) {
    return `根目录 .env 的 GO_IMAGE 与 .env.example 不一致：\n  .env          ${localImage}\n  .env.example  ${templateImage}`
  }
  return null
}

export function checkEvidence(output) {
  const missing = []
  if (!/\bgo1\.26\.11\b/.test(output)) missing.push(EXPECTED_GO)
  if (!/\bgovulncheck@v1\.9\.0\b/.test(output)) missing.push(EXPECTED_SCANNER)
  return missing
}

const BUILDKIT_STEP_LINE = /^#(\d+)(?:\s|$)/
const BUILDKIT_FAILURE_LINE =
  /ERROR: process ".+" did not complete successfully|ERROR: failed to (?:build|solve)|returned a non-zero code/i
const NETWORK_ERROR =
  /dial tcp|no such host|i\/o timeout|TLS handshake timeout|connection refused|network is unreachable|proxyconnect|server misbehaving|context deadline exceeded|temporary failure in name resolution|failed to do request/i
const REGISTRY_ERROR =
  /failed to resolve source metadata|failed to resolve reference|https?:\/\/registry-1\.docker\.io/i

/**
 * 把 BuildKit --progress=plain 输出按步骤切开，只保留真正失败步骤的上下文。
 *
 * 整份输出拼接会把成功的 “FROM docker.io/library/golang ...” 加载行与后续
 * 扫描步骤的漏洞库超时混在一起，从而把 VULN_DB_UNREACHABLE 误报成
 * REGISTRY_UNREACHABLE。这里以带 “#N” 前缀的步骤为边界，取最后一个带
 * ERROR 标记的步骤；没有 BuildKit 结构时退回整份文本，保持旧输入可用。
 */
export function extractFailureContext(output) {
  const lines = String(output ?? '').split(/\r?\n/)
  const steps = new Map()
  const order = []
  const bare = []

  for (const line of lines) {
    const match = BUILDKIT_STEP_LINE.exec(line)
    if (!match) {
      bare.push(line)
      continue
    }
    const step = match[1]
    if (!steps.has(step)) {
      steps.set(step, [])
      order.push(step)
    }
    steps.get(step).push(line)
  }

  if (steps.size === 0) {
    return { structured: false, step: null, lines }
  }

  let failingStep = null
  for (const step of order) {
    if (steps.get(step).some(line => BUILDKIT_FAILURE_LINE.test(line))) {
      failingStep = step
    }
  }

  if (failingStep === null) {
    return { structured: false, step: null, lines }
  }

  const scoped = [...steps.get(failingStep)]
  // BuildKit 还会在末尾用无 “#N” 前缀的摘要块重印失败输出；只吸收明显
  // 属于错误的裸行，不吸收其他步骤的正常加载行。
  for (const line of bare) {
    if (/ERROR|failed|dial tcp|i\/o timeout|connection refused|no such host/i.test(line)) {
      scoped.push(line)
    }
  }
  return { structured: true, step: failingStep, lines: scoped }
}

export function classifyBuildFailure(output, status = 1) {
  const text = String(output ?? '')
  const context = extractFailureContext(text)
  const scoped = context.lines.join('\n')

  // 先识别 Docker 守护进程，避免它的 “dial tcp” 被误判成漏洞库故障。
  if (
    /cannot connect to the Docker daemon|error during connect|Is the docker daemon running|docker daemon is not running/i.test(
      text,
    )
  ) {
    return {
      code: 2,
      errorCode: 'DOCKER_UNAVAILABLE',
      message: 'Docker 守护进程不可用；保留上方原始错误。',
    }
  }

  // 鉴权/拒绝优先于网络，避免 401/403 被当成普通超时。
  if (
    /pull access denied|unauthorized|denied: requested access|authentication required|403 Forbidden/i.test(
      text,
    )
  ) {
    return {
      code: 2,
      errorCode: 'TOOLCHAIN_PULL_DENIED',
      message: '镜像仓库拒绝拉取固定镜像；保留上方仓库返回信息。',
    }
  }

  if (NETWORK_ERROR.test(scoped)) {
    // 仅在失败步骤自身同时出现镜像解析/仓库片段时判为仓库不可达。
    // 成功步骤的 FROM/load 行不会进入 scoped，因此不会污染扫描超时。
    if (REGISTRY_ERROR.test(scoped)) {
      return {
        code: 2,
        errorCode: 'REGISTRY_UNREACHABLE',
        message: '镜像仓库或镜像元数据不可达；保留上方网络错误。',
      }
    }
    return {
      code: 2,
      errorCode: 'VULN_DB_UNREACHABLE',
      message: '漏洞数据库或 Go 模块代理不可达；不得沿用历史结果。',
    }
  }

  // 不使用裸 “: not found”，避免把 “sh: go: not found” 误判为镜像不存在。
  if (
    /manifest unknown|no such manifest|not found: manifest|failed to resolve reference[\s\S]*not found|failed to resolve source metadata[\s\S]*not found/i.test(
      scoped,
    )
  ) {
    return {
      code: 2,
      errorCode: 'TOOLCHAIN_IMAGE_NOT_FOUND',
      message: '固定镜像摘要或标签不存在；保留上方 manifest 错误。',
    }
  }

  if (/GO_TOOLCHAIN_MISMATCH/i.test(scoped)) {
    return {
      code: 1,
      errorCode: 'TOOLCHAIN_VERSION_MISMATCH',
      message: '镜像内 go version 不是 go1.26.11；不得记为通过。',
    }
  }

  // “Vulnerability #” 是 govulncheck 文本模式中可达发现的编号；同时要求
  // 受影响计数大于 0，避免把 “affected by 0 vulnerabilities” 误判。
  if (
    /Vulnerability #\d+:/i.test(scoped) ||
    /Your code is affected by\s+[1-9]\d*\s+vulnerabilit/i.test(scoped)
  ) {
    return {
      code: 1,
      errorCode: 'VULN_REACHABLE',
      message: '仍存在代码可达漏洞；不得写入通过记录。',
    }
  }

  return {
    code: 1,
    errorCode: 'SCAN_FAILED',
    message: `docker build 退出码 ${status}，未能归类为环境阻断；按失败处理并保留原文。`,
  }
}

function fail(code, errorCode, message) {
  console.error(`\nRESULT ${code === 2 ? 'BLOCKED' : 'FAILED'} ${errorCode}`)
  if (message) console.error(message)
  // 抛出而不是 process.exit，确保已写出的 Docker 原始输出被 Node 刷新。
  throw new CliExit(code)
}

export function main() {
  const config = parseEnv(readFileSync('.env.example', 'utf8'))
  const imageErrors = validateImages(config)
  if (imageErrors.length > 0) {
    fail(2, 'TOOLCHAIN_IMAGE_INVALID', imageErrors.join('\n'))
  }

  const image = config.GO_IMAGE.trim()
  let local = {}
  if (existsSync('.env')) {
    local = parseEnv(readFileSync('.env', 'utf8'))
    const drift = imageDriftError(local, image)
    if (drift) {
      fail(2, 'GO_IMAGE_DRIFT', drift)
    }
  }
  // 与 Compose 一致：显式环境变量优先，其次 .env，最后模板；未设置时用 Dockerfile 默认。
  const goProxy = (process.env.GOPROXY ?? local.GOPROXY ?? config.GOPROXY ?? '').trim()

  console.log('Go toolchain security scan')
  console.log(`image: ${image}`)

  const dockerVersion = spawnSync('docker', ['version', '--format', '{{.Server.Version}}'], {
    encoding: 'utf8',
    maxBuffer: 8 * 1024 * 1024,
  })
  if (dockerVersion.error || dockerVersion.status !== 0) {
    const detail = dockerVersion.error?.message ?? dockerVersion.stderr ?? ''
    fail(2, 'DOCKER_UNAVAILABLE', `Docker 守护进程不可用：${detail.trim()}`)
  }
  console.log(`docker: ${dockerVersion.stdout.trim()}`)

  const result = spawnSync(
    'docker',
    [
      'build',
      '--progress=plain',
      ...IMAGE_KEYS.flatMap(key => ['--build-arg', `${key}=${config[key] ?? ''}`]),
      ...(goProxy ? ['--build-arg', `GOPROXY=${goProxy}`] : []),
      '--build-arg',
      `SCAN_EPOCH=${Date.now()}`,
      '--target',
      'go-security',
      '.',
    ],
    { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 },
  )

  const stdout = result.stdout ?? ''
  const stderr = result.stderr ?? ''
  const output = `${stdout}\n${stderr}`
  process.stdout.write(stdout)
  process.stderr.write(stderr)

  if (result.error) {
    fail(2, 'DOCKER_UNAVAILABLE', result.error.message)
  }

  if (result.status === 0) {
    const missing = checkEvidence(output)
    if (missing.length > 0) {
      fail(
        1,
        'EVIDENCE_INCOMPLETE',
        `构建成功但缺少版本证据：${missing.join(', ')}。不得记为通过。`,
      )
    }
    console.log('\nRESULT PASS（无代码可达漏洞；工具链与扫描器证据完整）')
    return
  }

  const failure = classifyBuildFailure(output, result.status)
  fail(failure.code, failure.errorCode, failure.message)
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    main()
  } catch (error) {
    if (error instanceof CliExit) {
      process.exitCode = error.code
    } else {
      throw error
    }
  }
}
