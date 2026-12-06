// 评测→标注→裁定→基线 的真实链路验证。
// 用法：node tmp/eval-annotation-e2e.mjs
import { writeFileSync } from 'node:fs'

const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const adminUser = process.env.ADMIN_USERNAME ?? 'admin'
const adminPass = process.env.ADMIN_PASSWORD ?? 'adminpass123'
const suffix = `${Date.now().toString(36)}`
const results = []

const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
}

async function call(method, path, { token, body, headers: extra } = {}) {
  const response = await fetch(`${base}/api${path}`, {
    method,
    headers: {
      ...(extra ?? {}),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  const text = await response.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch { /* 非 JSON */ }
  return { status: response.status, json, text }
}
const login = async (username, password) => (await call('POST', '/auth/token', { body: { username, password } })).json?.token

const adminToken = await login(adminUser, adminPass)
const teacherName = `ev${suffix}`.slice(0, 32)
await call('POST', '/admin/teachers', { token: adminToken, body: { username: teacherName, name: '评测教师', password: 'verify-teacher-pass' } })
const token = await login(teacherName, 'verify-teacher-pass')

// 两名学生作为独立标注者；教师只做裁定（裁定人不得是标注者）。
const annAName = `eva${suffix}`.slice(0, 32)
const annBName = `evb${suffix}`.slice(0, 32)
for (const [username, display] of [[annAName, '标注学生甲'], [annBName, '标注学生乙']]) {
  await call('POST', '/auth/register', { body: { username, name: display, password: 'verify-teacher-pass' } })
}
const annotatorAToken = await login(annAName, 'verify-teacher-pass')
const annotatorBToken = await login(annBName, 'verify-teacher-pass')

const classroom = await call('POST', '/classes', { token, body: { name: `评测班 ${suffix}`, description: '' } })
const classID = classroom.json.id
record('创建班级', classroom.status === 201, `status=${classroom.status}`)

// 两名学生用邀请码加入班级。
const detail = await call('GET', `/classes/${classID}`, { token })
const inviteCode = detail.json?.classroom?.invite_code
const joinedA = await call('POST', '/classes/join', { token: annotatorAToken, body: { code: inviteCode } })
const joinedB = await call('POST', '/classes/join', { token: annotatorBToken, body: { code: inviteCode } })
record('两名标注者加入班级',
  [joinedA.status, joinedB.status].every(status => status === 200 || status === 201),
  `status=${joinedA.status}/${joinedB.status} code=${inviteCode}`)

// 讲义内容覆盖三个考点，便于出题用例稳定命中。
const material = [
  'OSI 参考模型共有七层。',
  '网络层负责路由与转发。',
  '传输层提供端到端可靠性。',
  'HTTP 默认端口是 80。',
  'B+ 树适合范围查询索引。',
].join('\n')
const form = new FormData()
form.append('file', new Blob([material], { type: 'text/plain' }), 'eval.txt')
form.append('title', '评测讲义')
const uploaded = await fetch(`${base}/api/classes/${classID}/handouts`, {
  method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form,
})
const handout = await uploaded.json()
await call('POST', `/classes/${classID}/knowledge/documents/${handout.id}/index`, { token, body: {} })
let ready = false
for (let attempt = 0; attempt < 45; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 2000))
  const docs = await call('GET', `/classes/${classID}/knowledge/documents`, { token })
  const doc = docs.json?.documents?.find(item => item.handout_id === handout.id)
  if (doc?.status === 'ready') { ready = true; break }
}
record('讲义索引就绪', ready)

// 先用检索确定“相关切片”作为 ground truth（数据集作者应人工核对后固化）。
const probe = await call('POST', `/classes/${classID}/knowledge/search`, {
  token, body: { query: 'HTTP 默认端口是多少？', mode: 'keyword', top_k: 5 },
})
const relevantChunks = (probe.json?.hits ?? []).map(hit => hit.chunk_id).slice(0, 1)
record('确定相关切片 ground truth', relevantChunks.length > 0, `hits=${(probe.json?.hits ?? []).length}`)

// 数据集用例引用真实讲义 ID。
const cases = [
  {
    id: 'gen-e2e-1', split: 'development', task_kind: 'generation',
    input: { handout_ids: [handout.id], scope: { kind: 'all' }, question_count: 1, type_counts: { single_choice: 1, true_false: 0, fill_blank: 0 }, difficulty_counts: { easy: 1, medium: 0, hard: 0 } },
    expected: { target_topics: ['OSI 分层'] },
  },
  {
    id: 'gen-e2e-2', split: 'development', task_kind: 'generation',
    input: { handout_ids: [handout.id], scope: { kind: 'all' }, question_count: 1, type_counts: { single_choice: 0, true_false: 1, fill_blank: 0 }, difficulty_counts: { easy: 0, medium: 1, hard: 0 } },
    expected: { target_topics: ['传输层'] },
  },
  {
    id: 'qa-e2e-1', split: 'development', task_kind: 'qa',
    input: { question: 'HTTP 默认端口是多少？', handout_ids: [handout.id] },
    expected: { answerable: true, relevant_chunk_ids: relevantChunks },
  },
]
const content = cases.map(item => JSON.stringify(item)).join('\n')

const imported = await call('POST', `/classes/${classID}/quiz/eval/datasets`, {
  token,
  body: { dataset_key: `e2e-${suffix}`, version: 1, split: 'development', rubric_version: 'v1', content },
})
record('导入评测集', imported.status === 201, `status=${imported.status} cases=${imported.json?.cases} body=${imported.text.slice(0,300)}`)

const created = await call('POST', `/classes/${classID}/quiz/eval/runs`, {
  token,
  body: { dataset_id: imported.json?.dataset_id, dataset_version: 1, prompt_version: 'v2', semantic_check: false, repeat_count: 1 },
})
record('创建评测运行', created.status === 202, `status=${created.status} id=${created.json?.id}`)
const runID = created.json?.id

let run = null
for (let attempt = 0; attempt < 120; attempt++) {
  await new Promise(resolve => setTimeout(resolve, 3000))
  const detail = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}`, { token })
  run = detail.json
  if (run && ['completed', 'awaiting_annotation', 'failed', 'cancelled'].includes(run.status)) break
}
record('评测运行到达终态', run?.status === 'awaiting_annotation' || run?.status === 'completed', `status=${run?.status}`)
record('门禁初始为 blocked（待标注）', run?.gate_status === 'blocked', `gate=${run?.gate_status}`)

const listed = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}/results`, { token })
const items = listed.json?.items ?? []
record('结果列表可读', listed.status === 200 && items.length >= 2, `status=${listed.status} items=${items.length}`)
const succeeded = items.filter(item => item.status === 'succeeded')
record('出题用例全部成功', items.filter(item => item.task_kind === 'generation' && item.status === 'succeeded').length === 2,
  `generation=${items.filter(item => item.task_kind === 'generation' && item.status === 'succeeded').length}/2`)
const qaResult = items.find(item => item.task_kind === 'qa')
record('问答用例被执行', qaResult?.status === 'succeeded',
  `status=${qaResult?.status} answer=${(qaResult?.metrics?.answer ?? '').slice(0, 40)}`)
record('问答用例带回引用切片', (qaResult?.metrics?.chunk_ids ?? []).length > 0,
  `chunk_ids=${(qaResult?.metrics?.chunk_ids ?? []).length}`)

// 自动检索指标：不依赖人工标注。
const metrics = (await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}`, { token })).json?.metrics ?? {}
record('召回率指标已计算', metrics.recall_at_4?.value === 1,
  `recall_at_4=${metrics.recall_at_4?.value} samples=${metrics.recall_at_4?.sample_count}`)
record('MRR 指标已计算', (metrics.mrr_at_4?.value ?? 0) > 0,
  `mrr_at_4=${metrics.mrr_at_4?.value}`)
record('拒答准确率已计算', metrics.refusal_accuracy?.value === 1,
  `refusal_accuracy=${metrics.refusal_accuracy?.value} samples=${metrics.refusal_accuracy?.sample_count}`)

// 双人独立标注同一条结果。
const target = succeeded[0]
if (!target) {
  console.log(JSON.stringify({ results }))
  process.exit(1)
}
const labelsA = {
  answer_correct: true, source_correct: true, unambiguous: true,
  difficulty_match: true, duplicate_group: null, topic_labels: ['OSI 分层'],
}
const labelsB = { ...labelsA, difficulty_match: false }

// 每条结果都要两人标注并裁定，进程状态才会变成 complete。
let annotated = 0
let adjudicatedCount = 0
for (const item of succeeded) {
  const annA = await call('POST', `/classes/${classID}/quiz/eval/runs/${runID}/annotations`, {
    token: annotatorAToken, body: { result_id: item.id, rubric_version: 'v1', labels: labelsA, expected_annotation_version: 0 },
  })
  const annB = await call('POST', `/classes/${classID}/quiz/eval/runs/${runID}/annotations`, {
    token: annotatorBToken, body: { result_id: item.id, rubric_version: 'v1', labels: labelsB, expected_annotation_version: 0 },
  })
  if (annA.status === 200 && annB.status === 200) annotated += 1
  const adjudicated = await call('POST', `/classes/${classID}/quiz/eval/runs/${runID}/adjudications`, {
    token,
    body: {
      result_id: item.id,
      annotation_ids: [annA.json?.id, annB.json?.id].filter(Boolean),
      final_labels: labelsB,
      reason: '两位在 difficulty_match 上分歧：题位要求 easy，实际偏 medium，按 B 的判断计 false',
    },
  })
  if (adjudicated.status === 200) adjudicatedCount += 1
  if (item === succeeded[0]) {
    record('标注者 A/B 提交', annA.status === 200 && annB.status === 200, `A=${annA.status} B=${annB.status}`)
    record('裁定提交', adjudicated.status === 200, `status=${adjudicated.status}`)
  }
}
record('全部结果完成双人标注', annotated === succeeded.length, `annotated=${annotated}/${succeeded.length}`)
record('全部结果完成裁定', adjudicatedCount === succeeded.length, `adjudicated=${adjudicatedCount}/${succeeded.length}`)

const afterAdjudication = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}`, { token })
record('裁定后标注完成', afterAdjudication.json?.annotation_status === 'complete', `status=${afterAdjudication.json?.annotation_status}`)

const baseline = await call('POST', `/classes/${classID}/quiz/eval/baselines`, {
  token,
  body: {
    completed_eval_run_id: runID,
    thresholds: { delivery_completion: { value: 0.5, numerator: null, denominator: null, sample_count: null, missing_reason: null } },
    reason: '首次端到端基线：2 条出题用例，双人标注并裁定',
  },
})
record('冻结基线', baseline.status === 201, `status=${baseline.status} gate=${baseline.json?.gate_status}`)
record('基线门禁为 passed', baseline.json?.gate_status === 'passed', `gate=${baseline.json?.gate_status}`)

const finalRun = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}`, { token })
record('运行回填基线 ID', Boolean(finalRun.json?.baseline_id), `baseline=${finalRun.json?.baseline_id}`)

writeFileSync('tmp/eval-annotation-e2e.json', JSON.stringify({ classID, runID, results }, null, 2))
const failed = results.filter(item => !item.pass)
console.log(JSON.stringify({ passed: results.length - failed.length, failed: failed.map(item => item.name) }))
process.exitCode = failed.length === 0 ? 0 : 1
