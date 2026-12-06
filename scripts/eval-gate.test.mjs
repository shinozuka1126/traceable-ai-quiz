import assert from 'node:assert/strict'
import { test } from 'node:test'

import { evaluateGate, EXIT } from './eval-gate.mjs'

const baseline = {
  baseline_id: 'baseline-v1',
  annotation: { required: 30 },
  thresholds: { answerable_precision: 0.9, refusal_recall: 1.0 },
}

const annotations = { completed: 30 }

const realReport = {
  mode: 'real',
  metrics: { answerable_precision: 0.95, refusal_recall: 1.0 },
}

test('齐全且达标时通过', () => {
  const result = evaluateGate({ baseline, report: realReport, annotations })
  assert.equal(result.status, 'passed')
  assert.deepEqual(result.blockers, [])
  assert.equal(EXIT[result.status], 0)
})

test('缺少基线即阻断，不能提前宣称质量通过', () => {
  const result = evaluateGate({ baseline: null, report: realReport, annotations })
  assert.equal(result.status, 'blocked')
  assert.ok(result.blockers.some((item) => item.code === 'BASELINE_MISSING'))
  assert.equal(EXIT[result.status], 2)
})

test('缺少报告即阻断', () => {
  const result = evaluateGate({ baseline, report: null, annotations })
  assert.equal(result.status, 'blocked')
  assert.ok(result.blockers.some((item) => item.code === 'REPORT_MISSING'))
})

test('标注不足即阻断', () => {
  const result = evaluateGate({ baseline, report: realReport, annotations: { completed: 12 } })
  assert.equal(result.status, 'blocked')
  assert.ok(result.blockers.some((item) => item.code === 'ANNOTATION_INSUFFICIENT'))
})

test('基线未声明标注要求即阻断', () => {
  const result = evaluateGate({ baseline: { thresholds: {} }, report: realReport, annotations })
  assert.equal(result.status, 'blocked')
  assert.ok(result.blockers.some((item) => item.code === 'ANNOTATION_POLICY_MISSING'))
})

test('回放报告不算真实模型评测通过', () => {
  const result = evaluateGate({ baseline, report: { ...realReport, mode: 'replay' }, annotations })
  assert.equal(result.status, 'blocked')
  assert.ok(result.blockers.some((item) => item.code === 'REPLAY_NOT_EVALUATION'))
})

test('缺少指标时阻断而不是判失败', () => {
  const result = evaluateGate({ baseline, report: { mode: 'real', metrics: { answerable_precision: 0.95 } }, annotations })
  assert.equal(result.status, 'blocked')
  assert.ok(result.blockers.some((item) => item.code === 'METRIC_MISSING'))
})

test('指标低于阈值为失败', () => {
  const result = evaluateGate({
    baseline,
    report: { mode: 'real', metrics: { answerable_precision: 0.5, refusal_recall: 1.0 } },
    annotations,
  })
  assert.equal(result.status, 'failed')
  assert.ok(result.failures.some((item) => item.code === 'METRIC_BELOW_THRESHOLD'))
  assert.equal(EXIT[result.status], 1)
})

test('当前仓库里的基线是待跑状态，门禁应阻断', () => {
  const result = evaluateGate({ baseline: { annotation: { required: 30 } }, report: null, annotations: { completed: 0 } })
  assert.equal(result.status, 'blocked')
})
