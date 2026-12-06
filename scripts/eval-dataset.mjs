// 评测数据集清单与校验：manifest 的哈希、split 策略、分组隔离与公开样本边界。
//
// 校验项（对应 docs/evaluation.md）：
//   - manifest 与文件哈希一致、用例数与声明一致；
//   - 同一 group 的近似题不得跨 split；
//   - 空相关集与 answerable 必须一致；
//   - 公开样本只能引用合成讲义（synthetic- 前缀）；
//   - 开发/保留比例与策略的偏差不超过 0.15。
import { createHash } from 'node:crypto'
import { readFileSync, existsSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const SPLITS = ['development', 'holdout']
const TASK_KINDS = ['qa', 'generation']
const SPLIT_TOLERANCE = 0.15
const PUBLIC_PREFIX = 'synthetic-'

const fail = (code, detail) => ({ code, detail })

// loadManifest 读取 manifest；不存在或结构不对时返回错误列表。
export function loadManifest(dir) {
  const path = join(dir, 'manifest.json')
  if (!existsSync(path)) return { errors: [fail('MANIFEST_MISSING', path)] }
  try {
    return { manifest: JSON.parse(readFileSync(path, 'utf8')), errors: [] }
  } catch (error) {
    return { errors: [fail('MANIFEST_INVALID', `无法解析 manifest.json：${error.message}`)] }
  }
}

// validateManifest 只检查清单自身。
export function validateManifest(manifest) {
  const errors = []
  if (!manifest || typeof manifest !== 'object') {
    return [fail('MANIFEST_INVALID', 'manifest 必须是对象')]
  }
  if (manifest.schema_version !== 1) errors.push(fail('MANIFEST_INVALID', 'schema_version 必须为 1'))
  if (!manifest.dataset_id) errors.push(fail('MANIFEST_INVALID', '缺少 dataset_id'))
  if (!Number.isInteger(manifest.version) || manifest.version < 1) {
    errors.push(fail('MANIFEST_INVALID', 'version 必须为正整数'))
  }
  const policy = manifest.split_policy ?? {}
  const sum = Number(policy.development ?? 0) + Number(policy.holdout ?? 0)
  if (Math.abs(sum - 1) > 1e-9) errors.push(fail('MANIFEST_INVALID', `split 比例之和为 ${sum}，必须为 1`))
  if (!Array.isArray(manifest.files) || manifest.files.length === 0) {
    errors.push(fail('MANIFEST_INVALID', 'files 不能为空'))
  }
  if (typeof manifest.annotation_spec !== 'string' || !manifest.annotation_spec) {
    errors.push(fail('MANIFEST_INVALID', '缺少 annotation_spec'))
  }
  return errors
}

// validateDataset 读取目录中的清单与数据文件，返回 {status, errors, stats}。
export function validateDataset(dir) {
  const loaded = loadManifest(dir)
  if (loaded.errors.length > 0) return { status: 'failed', errors: loaded.errors, stats: null }

  const manifest = loaded.manifest
  const errors = validateManifest(manifest)
  if (errors.length > 0) return { status: 'failed', errors, stats: null }

  const cases = []
  for (const file of manifest.files) {
    const path = join(dir, file.path)
    if (!existsSync(path)) {
      errors.push(fail('HASH_MISMATCH', `缺少数据文件 ${file.path}`))
      continue
    }
    const raw = readFileSync(path)
    const actual = createHash('sha256').update(raw).digest('hex')
    if (actual !== file.sha256) {
      errors.push(fail('HASH_MISMATCH', `${file.path} 哈希为 ${actual}，清单声明 ${file.sha256}`))
    }
    const lines = raw.toString('utf8').split('\n').filter((line) => line.trim() !== '')
    if (Number.isInteger(file.cases) && lines.length !== file.cases) {
      errors.push(fail('CASE_COUNT_MISMATCH', `${file.path} 有 ${lines.length} 条，清单声明 ${file.cases}`))
    }
    lines.forEach((line, index) => {
      try {
        cases.push({ ...JSON.parse(line), __file: file.path, __line: index + 1 })
      } catch (error) {
        errors.push(fail('INVALID_CASE', `${file.path} 第 ${index + 1} 行不是合法 JSON`))
      }
    })
  }

  errors.push(...validateCases(cases))
  const stats = computeStats(cases)
  errors.push(...validateRatio(manifest.split_policy ?? {}, stats))

  return { status: errors.length === 0 ? 'passed' : 'failed', errors, stats, cases }
}

// validateCases 检查单条用例与跨用例约束。
export function validateCases(cases) {
  const errors = []
  const seen = new Set()
  const groupSplit = new Map()

  for (const item of cases) {
    const where = `${item.__file ?? '?'} 第 ${item.__line ?? '?'} 行（${item.id ?? '无 id'}）`
    if (!item.id) errors.push(fail('INVALID_CASE', `${where} 缺少 id`))
    else if (seen.has(item.id)) errors.push(fail('DUPLICATE_ID', `${where} id 重复`))
    else seen.add(item.id)

    if (!SPLITS.includes(item.split)) errors.push(fail('INVALID_SPLIT', `${where} split 为 ${item.split}`))
    if (!TASK_KINDS.includes(item.task_kind)) errors.push(fail('INVALID_CASE', `${where} task_kind 非法`))
    if (!item.group) errors.push(fail('INVALID_CASE', `${where} 缺少 group`))

    const expected = item.expected ?? {}
    if (item.task_kind === 'qa') {
      const chunks = Array.isArray(expected.relevant_chunk_ids) ? expected.relevant_chunk_ids : []
      if (Boolean(expected.answerable) !== (chunks.length > 0)) {
        errors.push(fail('ANSWERABLE_MISMATCH', `${where} answerable=${expected.answerable} 但相关切片 ${chunks.length} 条`))
      }
    } else {
      errors.push(...validateGenerationCase(item, where))
    }

    const handouts = new Set([
      ...(Array.isArray(item.input?.handout_ids) ? item.input.handout_ids : []),
      item.source_refs?.handout_id,
    ].filter(Boolean))
    if (handouts.size === 0) errors.push(fail('INVALID_CASE', `${where} 未引用任何讲义`))
    for (const handout of handouts) {
      if (!String(handout).startsWith(PUBLIC_PREFIX)) {
        errors.push(fail('PRIVATE_SOURCE', `${where} 引用非合成讲义 ${handout}`))
      }
    }

    if (item.group) {
      const known = groupSplit.get(item.group)
      if (known && known !== item.split) {
        errors.push(fail('GROUP_SPLIT_LEAK', `${where} 分组 ${item.group} 同时出现在 ${known} 与 ${item.split}`))
      } else {
        groupSplit.set(item.group, item.split)
      }
    }
  }
  return errors
}

function computeStats(cases) {
  const stats = { total: cases.length, development: 0, holdout: 0, answerable: 0, refusal: 0, generation: 0 }
  for (const item of cases) {
    if (item.split === 'development') stats.development++
    if (item.split === 'holdout') stats.holdout++
    if (item.task_kind === 'generation') {
      stats.generation++
      continue
    }
    if (item.expected?.answerable) stats.answerable++
    else stats.refusal++
  }
  return stats
}

// validateGenerationCase 校验出题样本的配额一致性。
function validateGenerationCase(item, where) {
  const errors = []
  const input = item.input ?? {}
  const count = input.question_count
  if (!Number.isInteger(count) || count < 1 || count > 30) {
    errors.push(fail('INVALID_CASE', `${where} question_count 须为 1–30 的整数`))
    return errors
  }
  for (const [field, keys] of [['type_counts', ['single_choice', 'true_false', 'fill_blank']], ['difficulty_counts', ['easy', 'medium', 'hard']]]) {
    const counts = input[field]
    if (!counts || typeof counts !== 'object') {
      errors.push(fail('INVALID_CASE', `${where} 缺少 ${field}`))
      continue
    }
    for (const key of Object.keys(counts)) {
      if (!keys.includes(key)) errors.push(fail('INVALID_CASE', `${where} ${field} 含未知键 ${key}`))
    }
    let sum = 0
    for (const key of keys) {
      if (!Number.isInteger(counts[key]) || counts[key] < 0) {
        errors.push(fail('INVALID_CASE', `${where} ${field}.${key} 必须是非负整数`))
      } else {
        sum += counts[key]
      }
    }
    if (sum !== count) errors.push(fail('INVALID_CASE', `${where} ${field} 之和 ${sum} 与题量 ${count} 不一致`))
  }
  if (!input.scope || typeof input.scope !== 'object') {
    errors.push(fail('INVALID_CASE', `${where} 缺少 scope`))
  }
  const topics = Array.isArray(item.expected?.target_topics) ? item.expected.target_topics : []
  if (topics.length === 0) errors.push(fail('INVALID_CASE', `${where} 缺少 target_topics`))
  return errors
}

// validateRatio 检查开发集占比是否偏离策略；样本过少时跳过。
function validateRatio(policy, stats) {
  if (!stats || stats.total === 0 || policy.development === undefined) return []
  const expected = Number(policy.development)
  const actual = stats.development / stats.total
  if (Math.abs(actual - expected) > SPLIT_TOLERANCE) {
    return [fail('SPLIT_RATIO_DRIFT', `开发集占比 ${actual.toFixed(2)}，策略要求 ${expected}（容差 ${SPLIT_TOLERANCE}）`)]
  }
  return []
}

// formatResult 输出人类可读的校验摘要。
export function formatResult(result) {
  if (result.errors.length === 0) {
    const s = result.stats
    const extra = s.generation > 0 ? `，出题 ${s.generation}` : ''
    return `数据集校验通过：${s.total} 例（开发 ${s.development} / 保留 ${s.holdout}，可答 ${s.answerable} / 拒答 ${s.refusal}${extra}）`
  }
  const lines = result.errors.map((error) => `  ${error.code}: ${error.detail}`)
  return `数据集校验失败（${result.errors.length} 项）：\n${lines.join('\n')}`
}

// CLI：node scripts/eval-dataset.mjs [目录]，退出码 0 通过 / 1 失败。
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const dir = process.argv[2] ?? 'eval/datasets/quiz'
  const result = validateDataset(dir)
  console.log(formatResult(result))
  process.exit(result.status === 'passed' ? 0 : 1)
}
