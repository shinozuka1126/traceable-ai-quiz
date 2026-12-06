// 评测门禁：基线缺失、标注不足或报告不可用时报 blocked，绝不提前宣称质量通过。
//
// 退出码约定（对应 docs/evaluation.md）：0 passed / 1 failed / 2 blocked。
import { existsSync, readFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'

export const EXIT = { passed: 0, failed: 1, blocked: 2 }

const fail = (code, detail) => ({ code, detail })

// evaluateGate 是纯函数：输入基线、本次报告与标注进度，返回门禁结论。
export function evaluateGate({ baseline, report, annotations }) {
  const blockers = []
  const failures = []

  if (!baseline) {
    blockers.push(fail('BASELINE_MISSING', '缺少基线文件'))
  } else {
    const required = Number(baseline.annotation?.required ?? 0)
    const completed = Number(annotations?.completed ?? 0)
    if (required <= 0) {
      blockers.push(fail('ANNOTATION_POLICY_MISSING', '基线未声明标注数量要求'))
    } else if (completed < required) {
      blockers.push(fail('ANNOTATION_INSUFFICIENT', `已标注 ${completed} 条，基线要求 ${required} 条`))
    }
  }

  if (!report) {
    blockers.push(fail('REPORT_MISSING', '缺少本次评测报告'))
  } else if (report.mode !== 'real') {
    // 回放只验证确定性规则，不能当作真实模型评测。
    blockers.push(fail('REPLAY_NOT_EVALUATION', `报告模式为 ${report.mode}，回放不计为真实模型评测`))
  }

  if (blockers.length === 0) {
    for (const [name, threshold] of Object.entries(baseline.thresholds ?? {})) {
      const actual = report.metrics?.[name]
      if (typeof actual !== 'number') {
        blockers.push(fail('METRIC_MISSING', `报告中缺少指标 ${name}`))
        continue
      }
      if (actual < Number(threshold)) {
        failures.push(fail('METRIC_BELOW_THRESHOLD', `${name}=${actual} 低于阈值 ${threshold}`))
      }
    }
  }

  let status = 'passed'
  if (blockers.length > 0) status = 'blocked'
  else if (failures.length > 0) status = 'failed'
  return { status, blockers, failures, metrics: report?.metrics ?? null }
}

// readJSON 读取可选 JSON 文件，不存在时返回 null。
export function readJSON(path) {
  if (!path || !existsSync(path)) return null
  try {
    return JSON.parse(readFileSync(path, 'utf8'))
  } catch {
    return null
  }
}

export function formatGate(result) {
  if (result.status === 'passed') {
    return `评测门禁通过：${Object.entries(result.metrics ?? {}).map(([k, v]) => `${k}=${v}`).join(' ')}`
  }
  const lines = [...result.blockers, ...result.failures].map((item) => `  ${item.code}: ${item.detail}`)
  const label = result.status === 'blocked' ? '阻断（blocked）' : '失败（failed）'
  return `评测门禁${label}：\n${lines.join('\n')}`
}

// CLI：node scripts/eval-gate.mjs [基线] [报告] [标注]，缺省从 eval/ 读取。
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const baseline = readJSON(process.argv[2] ?? 'eval/baselines/baseline-v1.json')
  const report = readJSON(process.argv[3] ?? 'eval/reports/latest.json')
  const annotations = readJSON(process.argv[4] ?? 'eval/reports/annotations.json')
  const result = evaluateGate({ baseline, report, annotations })
  console.log(formatGate(result))
  process.exit(EXIT[result.status])
}
