// 固定 fixture 门禁 CI：不依赖网关，只验证门禁三态与退出码。
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import { evaluateGate, EXIT } from './eval-gate.mjs'

export const FIXTURE_DIR = 'eval/fixtures'

// runFixtures 逐个执行 fixture，返回每项实际与期望。
export function runFixtures(dir = FIXTURE_DIR) {
  const files = readdirSync(dir).filter((name) => name.startsWith('gate-') && name.endsWith('.json')).sort()
  const results = []
  for (const name of files) {
    const fixture = JSON.parse(readFileSync(join(dir, name), 'utf8'))
    const result = evaluateGate({
      baseline: fixture.baseline,
      report: fixture.report,
      annotations: fixture.annotations,
    })
    results.push({
      fixture: fixture.fixture ?? name,
      expected: fixture.expected,
      actual: { status: result.status, exit: EXIT[result.status] },
      ok: result.status === fixture.expected.status && EXIT[result.status] === fixture.expected.exit,
      blockers: result.blockers,
      failures: result.failures,
    })
  }
  return results
}

export function formatFixtures(results) {
  const lines = results.map((item) =>
    `${item.ok ? '✓' : '✗'} ${item.fixture}: 期望 ${item.expected.status}/${item.expected.exit}，实际 ${item.actual.status}/${item.actual.exit}`)
  const failed = results.filter((item) => !item.ok)
  if (failed.length > 0) {
    for (const item of failed) {
      for (const detail of [...item.blockers, ...item.failures]) {
        lines.push(`    ${detail.code}: ${detail.detail}`)
      }
    }
    return `门禁 fixture 校验失败：\n${lines.join('\n')}`
  }
  return `门禁 fixture 校验通过：${results.length} 个 fixture 的三态与退出码均符合预期`
}

// CLI：node scripts/eval-gate-fixtures.mjs，退出码 0 通过 / 1 失败。
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const results = runFixtures()
  console.log(formatFixtures(results))
  process.exit(results.every((item) => item.ok) ? 0 : 1)
}
