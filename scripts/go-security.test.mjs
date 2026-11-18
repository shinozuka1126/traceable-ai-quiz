import assert from 'node:assert/strict'
import test from 'node:test'
import {
  IMAGE_KEYS,
  checkEvidence,
  classifyBuildFailure,
  extractFailureContext,
  imageDriftError,
  validateImages,
} from './go-security.mjs'

const digest = 'a'.repeat(64)
const validImages = Object.fromEntries(
  IMAGE_KEYS.map(key => [key, `example.invalid/${key.toLowerCase()}@sha256:${digest}`]),
)

test('镜像引用必须是固定摘要', () => {
  assert.deepEqual(validateImages(validImages), [])
  const missing = { ...validImages, GO_IMAGE: '' }
  assert.match(validateImages(missing).join('\n'), /GO_IMAGE 为空/)
  const mutable = { ...validImages, GO_IMAGE: 'golang:1.26.11-alpine' }
  assert.match(validateImages(mutable).join('\n'), /GO_IMAGE 必须是带 64 位 sha256 摘要/)
  const shortDigest = { ...validImages, GO_IMAGE: `golang:1.26.11-alpine@sha256:${'a'.repeat(63)}` }
  assert.match(validateImages(shortDigest).join('\n'), /GO_IMAGE 必须是带 64 位 sha256 摘要/)
})

test('.env 镜像漂移必须阻断', () => {
  assert.match(imageDriftError({}, validImages.GO_IMAGE), /未设置 GO_IMAGE/)
  assert.match(
    imageDriftError({ GO_IMAGE: 'golang:1.26.8-alpine' }, validImages.GO_IMAGE),
    /不一致/,
  )
  assert.equal(imageDriftError({ GO_IMAGE: validImages.GO_IMAGE }, validImages.GO_IMAGE), null)
})

test('可达漏洞映射为退出码 1', () => {
  const result = classifyBuildFailure('Vulnerability #1: GO-2026-0001\nYour code is affected by 1 vulnerability.', 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'VULN_REACHABLE')
})

test('0 个受影响不应被当成可达漏洞', () => {
  const result = classifyBuildFailure('Your code is affected by 0 vulnerabilities.', 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'SCAN_FAILED')
})

test('镜像不存在映射为退出码 2', () => {
  const result = classifyBuildFailure('ERROR: failed to resolve source metadata for docker.io/library/golang@sha256:0000: not found', 1)
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'TOOLCHAIN_IMAGE_NOT_FOUND')
})

test('网络错误优先于“镜像元数据”片段', () => {
  const result = classifyBuildFailure(
    'ERROR: failed to resolve source metadata for docker.io/library/golang@sha256:0000: failed to do request: Head "https://registry-1.docker.io/v2/": dial tcp: i/o timeout',
    1,
  )
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'REGISTRY_UNREACHABLE')
})

test('单独出现 failed to resolve source metadata 不臆断为镜像不存在', () => {
  const result = classifyBuildFailure('failed to resolve source metadata for docker.io/library/golang', 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'SCAN_FAILED')
})

test('普通命令缺失不被当成镜像不存在', () => {
  const result = classifyBuildFailure('sh: go: not found', 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'SCAN_FAILED')
})

test('Docker 守护进程不可用优先于网络错误', () => {
  const result = classifyBuildFailure(
    'Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running? dial tcp: connection refused',
    1,
  )
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'DOCKER_UNAVAILABLE')
})

test('仓库拒绝拉取映射为退出码 2', () => {
  const result = classifyBuildFailure('ERROR: pull access denied for private/golang, repository does not exist', 1)
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'TOOLCHAIN_PULL_DENIED')
})

test('Go 模块代理不可达映射为退出码 2', () => {
  const result = classifyBuildFailure(
    'go: downloading golang.org/x/vuln v1.9.0\nproxyconnect tcp: dial tcp 127.0.0.1:1: connect: connection refused',
    1,
  )
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'VULN_DB_UNREACHABLE')
})

test('漏洞数据库不可达映射为退出码 2', () => {
  const result = classifyBuildFailure(
    'govulncheck: failed to load database: Get "https://vuln.go.dev/index/modules.json": dial tcp: i/o timeout',
    1,
  )
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'VULN_DB_UNREACHABLE')
})

test('工具链断言失败映射为退出码 1', () => {
  const result = classifyBuildFailure('GO_TOOLCHAIN_MISMATCH\ngo version go1.26.8 linux/amd64', 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'TOOLCHAIN_VERSION_MISMATCH')
})

test('成功构建必须带齐版本证据', () => {
  assert.deepEqual(checkEvidence('go version go1.26.11 linux/amd64\nScanner: govulncheck@v1.9.0'), [])
  assert.deepEqual(checkEvidence('go version go1.26.8 linux/amd64\nScanner: govulncheck@v1.9.0'), [
    'go1.26.11',
  ])
  assert.deepEqual(checkEvidence('go version go1.26.11 linux/amd64'), ['govulncheck@v1.9.0'])
})

const fullBuildOutput = `#0 building with "desktop-linux" instance using docker driver

#1 [internal] load build definition from Dockerfile
#1 transferring dockerfile: 2.34kB done
#1 DONE 0.0s

#2 [internal] load metadata for docker.io/library/golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
#2 DONE 0.2s

#3 [go-security 1/6] FROM docker.io/library/golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab
#3 CACHED

#4 [go-security 2/6] RUN go version && go version | grep -q 'go version go1\\.26\\.11 ' || (echo 'GO_TOOLCHAIN_MISMATCH' >&2; exit 1)
#4 0.2 go version go1.26.11 linux/amd64
#4 DONE 0.3s

#5 [go-security 5/6] RUN echo "scan epoch: 1760000000000" && go version && govulncheck -version && govulncheck ./...
#5 0.2 go version go1.26.11 linux/amd64
#5 0.3 Scanner: govulncheck@v1.9.0
#5 1.5 govulncheck: failed to load database: Get "https://vuln.go.dev/index/modules.json": dial tcp 142.250.72.14:443: i/o timeout
#5 ERROR: process "/bin/sh -c echo \\"scan epoch: 1760000000000\\" && go version && govulncheck -version && govulncheck ./..." did not complete successfully: exit code: 1

------
 > [go-security 5/6] RUN echo "scan epoch: 1760000000000" && go version && govulncheck -version && govulncheck ./...:
1.5 govulncheck: failed to load database: Get "https://vuln.go.dev/index/modules.json": dial tcp 142.250.72.14:443: i/o timeout
------
ERROR: failed to build: failed to solve: process "/bin/sh -c echo \\"scan epoch: 1760000000000\\" && go version && govulncheck -version && govulncheck ./..." did not complete successfully: exit code: 1
`

test('完整 BuildKit 输出中的正常镜像加载行不得污染漏洞库超时', () => {
  const context = extractFailureContext(fullBuildOutput)
  assert.equal(context.structured, true)
  assert.equal(context.step, '5')

  const result = classifyBuildFailure(fullBuildOutput, 1)
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'VULN_DB_UNREACHABLE')
})

test('失败步骤自身的镜像元数据网络错误仍判为仓库不可达', () => {
  const output = `#1 [internal] load build definition from Dockerfile
#1 DONE 0.0s

#2 [internal] load metadata for docker.io/library/golang@sha256:0000
#2 ERROR: failed to resolve source metadata for docker.io/library/golang@sha256:0000: failed to do request: Head "https://registry-1.docker.io/v2/": dial tcp: i/o timeout
`
  const result = classifyBuildFailure(output, 1)
  assert.equal(result.code, 2)
  assert.equal(result.errorCode, 'REGISTRY_UNREACHABLE')
})

test('其他步骤的正常镜像加载行不得把扫描失败误判为镜像不存在', () => {
  const output = `#1 [internal] load metadata for docker.io/library/alpine:3.23@sha256:1111
#1 DONE 0.1s

#2 [go-security 5/6] RUN govulncheck ./...
#2 0.2 govulncheck: failed to load database: 404 Not Found
#2 ERROR: process "/bin/sh -c govulncheck ./..." did not complete successfully: exit code: 1
`
  const result = classifyBuildFailure(output, 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'SCAN_FAILED')
})

test('失败步骤之外的成功网络警告不得覆盖真实扫描结果', () => {
  const output = `#1 [internal] load metadata for docker.io/library/golang@sha256:a201
#1 WARNING: failed to do request: Head "https://registry-1.docker.io/v2/": i/o timeout
#1 DONE 0.2s

#2 [go-security 6/6] RUN govulncheck ./...
#2 0.4 Vulnerability #1: GO-2026-0001
#2 0.4 Your code is affected by 1 vulnerability.
#2 ERROR: process "/bin/sh -c govulncheck ./..." did not complete successfully: exit code: 3
`
  const result = classifyBuildFailure(output, 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'VULN_REACHABLE')
})

test('结构化输出中的工具链断言失败仍映射为退出码 1', () => {
  const output = `#1 [go-security 1/6] FROM docker.io/library/golang@sha256:old
#1 DONE 0.0s

#2 [go-security 2/6] RUN go version && ... || (echo 'GO_TOOLCHAIN_MISMATCH' >&2; exit 1)
#2 0.1 go version go1.26.8 linux/amd64
#2 0.1 GO_TOOLCHAIN_MISMATCH
#2 ERROR: process "/bin/sh -c ..." did not complete successfully: exit code: 1
`
  const result = classifyBuildFailure(output, 1)
  assert.equal(result.code, 1)
  assert.equal(result.errorCode, 'TOOLCHAIN_VERSION_MISMATCH')
})
