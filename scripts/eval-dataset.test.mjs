import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { validateDataset } from './eval-dataset.mjs'

// baseCase 生成一条合法用例，便于按需只破坏一个字段。
function baseCase(overrides = {}) {
  return {
    id: 'qa-001',
    split: 'development',
    group: 'g1',
    task_kind: 'qa',
    input: { question: '问题', handout_ids: ['synthetic-h1'] },
    expected: { answerable: true, relevant_chunk_ids: ['synthetic-h1#c01'], reference_answer: '答案', expected_facts: ['事实'] },
    source_refs: { handout_id: 'synthetic-h1' },
    ...overrides,
  }
}

// buildDataset 写出一个临时数据集目录，返回目录路径。
function buildDataset(cases, manifestOverrides = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'eval-ds-'))
  const content = cases.map((item) => JSON.stringify(item)).join('\n') + '\n'
  writeFileSync(join(dir, 'qa.jsonl'), content, 'utf8')
  const manifest = {
    schema_version: 1,
    dataset_id: 'test',
    version: 1,
    split_policy: { development: 0.7, holdout: 0.3, stratify_by: ['task_kind'], group_key: 'group' },
    annotation_spec: 'eval/spec/annotation.md',
    files: [{ path: 'qa.jsonl', sha256: createHash('sha256').update(content, 'utf8').digest('hex'), cases: cases.length }],
    ...manifestOverrides,
  }
  writeFileSync(join(dir, 'manifest.json'), JSON.stringify(manifest), 'utf8')
  return dir
}

function codes(result) {
  return result.errors.map((error) => error.code)
}

test('合法数据集通过并给出统计', () => {
  const cases = [
    baseCase({ id: 'a', group: 'g1' }),
    baseCase({ id: 'b', group: 'g1' }),
    baseCase({ id: 'c', group: 'g2', split: 'holdout' }),
  ]
  const result = validateDataset(buildDataset(cases))
  assert.equal(result.status, 'passed', JSON.stringify(result.errors))
  assert.deepEqual(result.stats, { total: 3, development: 2, holdout: 1, answerable: 3, refusal: 0, generation: 0 })
})

test('缺少清单时报 MANIFEST_MISSING', () => {
  const dir = mkdtempSync(join(tmpdir(), 'eval-ds-'))
  const result = validateDataset(dir)
  assert.equal(result.status, 'failed')
  assert.deepEqual(codes(result), ['MANIFEST_MISSING'])
})

test('文件被改动后哈希不匹配', () => {
  const dir = buildDataset([baseCase()])
  writeFileSync(join(dir, 'qa.jsonl'), JSON.stringify(baseCase({ id: 'tampered' })) + '\n', 'utf8')
  assert.ok(codes(validateDataset(dir)).includes('HASH_MISMATCH'))
})

test('用例数与清单声明不一致', () => {
  const dir = buildDataset([baseCase()], { files: [{ path: 'qa.jsonl', sha256: createHash('sha256').update(JSON.stringify(baseCase()) + '\n', 'utf8').digest('hex'), cases: 9 }] })
  assert.ok(codes(validateDataset(dir)).includes('CASE_COUNT_MISMATCH'))
})

test('id 重复被拒绝', () => {
  const dir = buildDataset([baseCase({ id: 'dup' }), baseCase({ id: 'dup', group: 'g2' })])
  assert.ok(codes(validateDataset(dir)).includes('DUPLICATE_ID'))
})

test('非法 split 被拒绝', () => {
  const dir = buildDataset([baseCase({ split: 'validation' })])
  assert.ok(codes(validateDataset(dir)).includes('INVALID_SPLIT'))
})

// 同源近似题必须落在同一 split。
test('分组跨 split 泄漏被拒绝', () => {
  const dir = buildDataset([
    baseCase({ id: 'a', group: 'same' }),
    baseCase({ id: 'b', group: 'same', split: 'holdout' }),
  ])
  const result = validateDataset(dir)
  assert.ok(codes(result).includes('GROUP_SPLIT_LEAK'), JSON.stringify(result.errors))
})

// 空相关集必须与 answerable=false 一致。
test('可答性与相关切片不一致被拒绝', () => {
  const bad1 = baseCase({ id: 'a', expected: { answerable: true, relevant_chunk_ids: [], reference_answer: '', expected_facts: [] } })
  const bad2 = baseCase({ id: 'b', group: 'g2', expected: { answerable: false, relevant_chunk_ids: ['synthetic-h1#c01'], reference_answer: '', expected_facts: [] } })
  const result = validateDataset(buildDataset([bad1, bad2]))
  const found = codes(result).filter((code) => code === 'ANSWERABLE_MISMATCH')
  assert.equal(found.length, 2, JSON.stringify(result.errors))
})

// 公开数据集不得引用真实讲义。
test('引用非合成讲义被拒绝', () => {
  const dir = buildDataset([baseCase({ input: { question: 'q', handout_ids: ['real-handout-1'] }, source_refs: { handout_id: 'real-handout-1' } })])
  assert.ok(codes(validateDataset(dir)).includes('PRIVATE_SOURCE'))
})

test('开发集占比偏离策略被拒绝', () => {
  const cases = []
  for (let i = 0; i < 10; i++) {
    cases.push(baseCase({ id: `d${i}`, group: `gd${i}` }))
  }
  for (let i = 0; i < 6; i++) {
    cases.push(baseCase({ id: `h${i}`, group: `gh${i}`, split: 'holdout' }))
  }
  // 开发集占比 0.625，策略 0.7，偏差 0.075 以内应通过。
  assert.equal(validateDataset(buildDataset(cases)).status, 'passed')
  const drift = [...cases.slice(0, 8), ...cases.slice(8)]
  drift[8] = baseCase({ id: 'x', group: 'gx' })
  const manifest = { split_policy: { development: 0.9, holdout: 0.1, group_key: 'group' } }
  assert.ok(codes(validateDataset(buildDataset(cases, manifest))).includes('SPLIT_RATIO_DRIFT'))
})

test('清单 split 比例之和必须为 1', () => {
  const dir = buildDataset([baseCase()], { split_policy: { development: 0.5, holdout: 0.6 } })
  assert.ok(codes(validateDataset(dir)).includes('MANIFEST_INVALID'))
})

// 出题样本：配额必须自洽，且不套用问答的可答性规则。
function baseGenerationCase(overrides = {}) {
  return {
    id: 'gen-001',
    split: 'development',
    group: 'gen-g1',
    task_kind: 'generation',
    input: {
      handout_ids: ['synthetic-h1'],
      scope: { kind: 'all' },
      question_count: 2,
      type_counts: { single_choice: 1, true_false: 1, fill_blank: 0 },
      difficulty_counts: { easy: 2, medium: 0, hard: 0 },
    },
    expected: { target_topics: ['OSI'] },
    source_refs: { handout_id: 'synthetic-h1' },
    ...overrides,
  }
}

test('合法出题样本通过且不套用可答性规则', () => {
  const result = validateDataset(buildDataset([
    baseGenerationCase({ split: 'development' }),
    baseGenerationCase({ id: 'gen-002', group: 'gen-g2', split: 'development' }),
    baseGenerationCase({ id: 'gen-003', group: 'gen-g3', split: 'holdout' }),
  ]))
  assert.equal(result.status, 'passed', JSON.stringify(result.errors))
  assert.equal(result.stats.generation, 3)
  assert.equal(result.stats.answerable, 0)
})

test('出题配额之和与题量不一致被拒绝', () => {
  const bad = baseGenerationCase()
  bad.input.type_counts = { single_choice: 2, true_false: 1, fill_blank: 0 }
  const result = validateDataset(buildDataset([bad]))
  assert.ok(codes(result).includes('INVALID_CASE'), JSON.stringify(result.errors))
})

test('出题配额含未知题型被拒绝', () => {
  const bad = baseGenerationCase()
  bad.input.type_counts = { single_choice: 1, true_false: 1, multi_choice: 0 }
  assert.ok(codes(validateDataset(buildDataset([bad]))).includes('INVALID_CASE'))
})

test('出题样本缺少 target_topics 被拒绝', () => {
  const bad = baseGenerationCase({ expected: {} })
  assert.ok(codes(validateDataset(buildDataset([bad]))).includes('INVALID_CASE'))
})

test('出题样本题量超出上限被拒绝', () => {
  const bad = baseGenerationCase()
  bad.input.question_count = 31
  bad.input.type_counts = { single_choice: 31, true_false: 0, fill_blank: 0 }
  bad.input.difficulty_counts = { easy: 31, medium: 0, hard: 0 }
  assert.ok(codes(validateDataset(buildDataset([bad]))).includes('INVALID_CASE'))
})