// 人工标注控制台：把「建账号 → 看题 → 打分 → 提交 → 裁定」做成一条命令一件事。
//
// 用法（先看 docs/annotation-tutorial.md）：
//   node scripts/annotation-console.mjs status   --class <班级ID> --run <运行ID>
//   node scripts/annotation-console.mjs pending  --class <班级ID> --run <运行ID> --as a
//   node scripts/annotation-console.mjs submit   --class <班级ID> --run <运行ID> --as a --result <结果ID>
//   node scripts/annotation-console.mjs adjudicate --class <班级ID> --run <运行ID> --result <结果ID> --reason "…"
//
// 环境变量：BASE_URL（默认 http://127.0.0.1:18080）、ANNOTATOR_PASSWORD（默认 annotate-pass-2026）
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'

const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const annotatorPassword = process.env.ANNOTATOR_PASSWORD ?? 'annotate-pass-2026'
const stateDir = 'tmp/annotate'
const statePath = `${stateDir}/state.json`

function parseArgs(argv) {
  const out = { _: [] }
  for (let index = 0; index < argv.length; index++) {
    const token = argv[index]
    if (token.startsWith('--')) {
      out[token.slice(2)] = argv[index + 1]
      index++
    } else {
      out._.push(token)
    }
  }
  return out
}

async function call(method, path, { token, body } = {}) {
  const response = await fetch(`${base}/api${path}`, {
    method,
    headers: {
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

function loadState() {
  if (!existsSync(statePath)) return { classes: {}, results: {} }
  return JSON.parse(readFileSync(statePath, 'utf8'))
}
function saveState(state) {
  mkdirSync(stateDir, { recursive: true })
  writeFileSync(statePath, JSON.stringify(state, null, 2), 'utf8')
}

function requireArg(args, name) {
  if (!args[name]) {
    console.error(`缺少参数 --${name}`)
    process.exit(2)
  }
  return args[name]
}

async function annotatorToken(state, classID, slot) {
  const account = state.classes[classID]?.annotators?.[slot]
  if (!account) {
    console.error(`还没有标注者 ${slot}，先运行 setup`)
    process.exit(2)
  }
  const token = await login(account.username, account.password)
  if (!token) {
    console.error(`登录失败：${account.username}`)
    process.exit(1)
  }
  return token
}

// —— setup：创建两名学生标注者并入班 ——
async function setup(args) {
  const classID = requireArg(args, 'class')
  const invite = requireArg(args, 'invite')
  const names = {
    a: { username: args['user-a'] ?? `ann_a_${classID.slice(0, 6)}`, display: '标注者甲' },
    b: { username: args['user-b'] ?? `ann_b_${classID.slice(0, 6)}`, display: '标注者乙' },
  }
  const state = loadState()
  state.classes[classID] ??= { annotators: {} }
  for (const [slot, info] of Object.entries(names)) {
    await call('POST', '/auth/register', {
      body: { username: info.username, name: info.display, password: annotatorPassword },
    })
    const token = await login(info.username, annotatorPassword)
    if (!token) {
      console.error(`账号已存在且密码不同：${info.username}（可用 ANNOTATOR_PASSWORD 指定密码）`)
      process.exit(1)
    }
    const joined = await call('POST', '/classes/join', { token, body: { code: invite } })
    if (![200, 201].includes(joined.status)) {
      console.error(`加入班级失败 ${info.username}: ${joined.status} ${joined.text.slice(0, 120)}`)
      process.exit(1)
    }
    state.classes[classID].annotators[slot] = {
      username: info.username, password: annotatorPassword, display: info.display,
    }
    console.log(`PASS 标注者 ${slot}：${info.username}（${info.display}）已入班`)
  }
  // 教师账号用于裁定与查看进度；只在 setup 时记录一次。
  if (args.teacher) {
    const teacherPassword = args['teacher-pass'] ?? annotatorPassword
    const teacherToken = await login(args.teacher, teacherPassword)
    if (!teacherToken) {
      console.error(`教师登录失败：${args.teacher}`)
      process.exit(1)
    }
    state.classes[classID].teacher = { username: args.teacher, password: teacherPassword }
    console.log(`PASS 教师：${args.teacher}`)
  }
  saveState(state)
  console.log(`\n接下来每个人运行：`)
  console.log(`  node scripts/annotation-console.mjs pending --class ${classID} --run <运行ID> --as a`)
  console.log(`  node scripts/annotation-console.mjs pending --class ${classID} --run <运行ID> --as b`)
}

// —— pending：列出还没标的结果，并打印完整题目内容 ——
async function pending(args) {
  const classID = requireArg(args, 'class')
  const runID = requireArg(args, 'run')
  const slot = args.as ?? 'a'
  const limit = Number(args.limit ?? 5)
  const state = loadState()
  const token = await annotatorToken(state, classID, slot)
  const listed = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}/results`, { token })
  if (listed.status !== 200) {
    console.error(`读取结果失败: ${listed.status} ${listed.text.slice(0, 160)}`)
    process.exit(1)
  }
  const done = state.results[runID] ?? {}
  const todo = (listed.json.items ?? []).filter(item => !done[item.id]?.[slot])
  console.log(`共 ${listed.json.items?.length ?? 0} 条结果，标注者 ${slot} 还有 ${todo.length} 条未标\n`)
  for (const item of todo.slice(0, limit)) {
    printItem(item)
    const templatePath = `${stateDir}/${runID}-${item.id}-${slot}.json`
    const template = {
      answer_correct: null, source_correct: null, unambiguous: null,
      difficulty_match: null, duplicate_group: null, topic_labels: [],
    }
    mkdirSync(stateDir, { recursive: true })
    writeFileSync(templatePath, JSON.stringify(template, null, 2), 'utf8')
    console.log(`  待填标签模板：${templatePath}`)
    console.log(`  提交命令：node scripts/annotation-console.mjs submit --class ${classID} --run ${runID} --as ${slot} --result ${item.id}\n`)
  }
}

function printItem(item) {
  console.log(`—— 结果 ${item.id}（${item.task_kind}，第 ${item.repeat_no} 次）——`)
  if (item.task_kind === 'qa') {
    console.log(`  问题：${item.input?.question ?? ''}`)
    console.log(`  期望：可回答=${item.expected?.answerable}；参考答案=${item.expected?.reference_answer ?? ''}`)
    console.log(`  期望要点：${(item.expected?.expected_facts ?? []).join(' / ') || '（无）'}`)
    console.log(`  系统作答：${(item.metrics?.answer ?? '').slice(0, 200)}`)
    console.log(`  引用切片：${(item.metrics?.chunk_ids ?? []).join(', ') || '（无）'}`)
    console.log(`  期望相关切片：${(item.expected?.relevant_chunk_ids ?? []).join(', ') || '（无，属于拒答样本）'}`)
  } else {
    console.log(`  请求题数：${item.metrics?.requested ?? '?'}，接受：${item.metrics?.accepted ?? '?'}`)
    for (const question of item.metrics?.items ?? []) {
      console.log(`  [${question.type}｜${question.difficulty}] ${question.stem}`)
      const options = Array.isArray(question.options) ? question.options : []
      for (const option of options) console.log(`      ${option.id}. ${option.text}`)
      console.log(`      答案：${JSON.stringify(question.answer)}`)
      if (question.explanation) console.log(`      解析：${question.explanation.slice(0, 120)}`)
    }
    if ((item.metrics?.items ?? []).length === 0) console.log('  （没有产出题目，见 attempts）')
  }
  console.log('')
}

// —— submit：提交一条标注 ——
async function submit(args) {
  const classID = requireArg(args, 'class')
  const runID = requireArg(args, 'run')
  const resultID = requireArg(args, 'result')
  const slot = args.as ?? 'a'
  const state = loadState()
  const token = await annotatorToken(state, classID, slot)
  const labelsPath = args.labels ?? `${stateDir}/${runID}-${resultID}-${slot}.json`
  if (!existsSync(labelsPath)) {
    console.error(`找不到标签文件：${labelsPath}`)
    process.exit(2)
  }
  // 兼容 Windows 记事本/PowerShell 写出的 UTF-8 BOM。
  const labels = JSON.parse(readFileSync(labelsPath, 'utf8').replace(/^\uFEFF/, ''))
  const filled = ['answer_correct', 'source_correct', 'unambiguous', 'difficulty_match']
    .filter(key => typeof labels[key] !== 'boolean')
  if (filled.length > 0) {
    console.error(`这些字段必须是 true/false：${filled.join(', ')}`)
    process.exit(2)
  }
  const version = state.results[runID]?.[resultID]?.[slot] ? 1 : 0
  const response = await call('POST', `/classes/${classID}/quiz/eval/runs/${runID}/annotations`, {
    token, body: { result_id: resultID, rubric_version: 'v1', labels, expected_annotation_version: version },
  })
  if (response.status !== 200) {
    console.error(`提交失败: ${response.status} ${response.text.slice(0, 200)}`)
    process.exit(1)
  }
  state.results[runID] ??= {}
  state.results[runID][resultID] ??= {}
  state.results[runID][resultID][slot] = response.json.id
  saveState(state)
  console.log(`PASS 标注者 ${slot} 已提交 ${resultID}（标注 ID ${response.json.id}）`)
  await status(args)
}

// —— adjudicate：教师裁定 ——
async function adjudicate(args) {
  const classID = requireArg(args, 'class')
  const runID = requireArg(args, 'run')
  const resultID = requireArg(args, 'result')
  const reason = requireArg(args, 'reason')
  const state = loadState()
  const teacher = state.classes[classID]?.teacher
  if (!teacher) {
    console.error('缺少教师账号：先运行 setup --teacher <用户名> --teacher-pass <密码>')
    process.exit(2)
  }
  const token = await login(teacher.username, teacher.password)
  if (!token) {
    console.error('教师登录失败')
    process.exit(1)
  }
  const both = state.results[runID]?.[resultID] ?? {}
  const annotationIDs = [both.a, both.b].filter(Boolean)
  if (annotationIDs.length < 2) {
    console.error(`该结果还缺标注：${resultID}（当前 ${annotationIDs.length}/2）`)
    process.exit(2)
  }
  const labelsPath = args.labels ?? `${stateDir}/final-${runID}-${resultID}.json`
  if (!existsSync(labelsPath)) {
    console.error(`找不到最终标签文件：${labelsPath}`)
    process.exit(2)
  }
  const finalLabels = JSON.parse(readFileSync(labelsPath, 'utf8').replace(/^\uFEFF/, ''))
  const response = await call('POST', `/classes/${classID}/quiz/eval/runs/${runID}/adjudications`, {
    token,
    body: { result_id: resultID, annotation_ids: annotationIDs, final_labels: finalLabels, reason },
  })
  if (response.status === 409 && response.json?.code === 'NO_DIVERGENCE') {
    console.log(`两位标注一致，无需裁定：${resultID}`)
    return
  }
  if (response.status !== 200) {
    console.error(`裁定失败: ${response.status} ${response.text.slice(0, 200)}`)
    process.exit(1)
  }
  console.log(`PASS 已裁定 ${resultID}`)
  await status(args)
}

// —— status：进度 ——
async function status(args) {
  const classID = requireArg(args, 'class')
  const runID = requireArg(args, 'run')
  const state = loadState()
  const teacher = state.classes[classID]?.teacher
  const token = teacher
    ? await login(teacher.username, teacher.password)
    : await annotatorToken(state, classID, 'a')
  const run = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}`, { token })
  const listed = await call('GET', `/classes/${classID}/quiz/eval/runs/${runID}/results`, { token })
  const total = listed.json?.items?.length ?? 0
  const progress = state.results[runID] ?? {}
  let a = 0, b = 0, both = 0
  for (const item of listed.json?.items ?? []) {
    const entry = progress[item.id] ?? {}
    if (entry.a) a++
    if (entry.b) b++
    if (entry.a && entry.b) both++
  }
  console.log(`运行 ${runID}`)
  console.log(`  状态：${run.json?.status}；标注进度（服务端）：${run.json?.annotation_status}`)
  console.log(`  结果 ${total} 条；甲已标 ${a}，乙已标 ${b}，两人都标 ${both}`)
}

// —— baseline：冻结基线（教师）——
async function baseline(args) {
  const classID = requireArg(args, 'class')
  const runID = requireArg(args, 'run')
  const reason = requireArg(args, 'reason')
  const state = loadState()
  const teacher = state.classes[classID]?.teacher
  if (!teacher) {
    console.error('缺少教师账号：先运行 setup --teacher <用户名> --teacher-pass <密码>')
    process.exit(2)
  }
  const token = await login(teacher.username, teacher.password)
  const thresholdsPath = args.file ?? `${stateDir}/thresholds.json`
  if (!existsSync(thresholdsPath)) {
    console.error(`找不到阈值文件：${thresholdsPath}`)
    process.exit(2)
  }
  const thresholds = JSON.parse(readFileSync(thresholdsPath, 'utf8').replace(/^\uFEFF/, ''))
  const response = await call('POST', `/classes/${classID}/quiz/eval/baselines`, {
    token, body: { completed_eval_run_id: runID, thresholds, reason },
  })
  if (response.status !== 201) {
    console.error(`冻结失败: ${response.status} ${response.text.slice(0, 200)}`)
    process.exit(1)
  }
  console.log(`PASS 基线已冻结：版本 ${response.json.version}，门禁 ${response.json.gate_status}`)
}
const args = parseArgs(process.argv.slice(2))
const command = args._[0]
switch (command) {
  case 'setup': await setup(args); break
  case 'pending': await pending(args); break
  case 'submit': await submit(args); break
  case 'adjudicate': await adjudicate(args); break
  case 'baseline': await baseline(args); break
  case 'status': await status(args); break
  default:
    console.log('用法：setup | pending | submit | adjudicate | status | baseline（详见 docs/annotation-tutorial.md）')
    process.exit(2)
}
