// 把真实模型跑出来的结果喂给仓库正式的门禁实现（scripts/eval-quick.mjs）。
import { readFileSync } from 'node:fs'
import { evaluateQuick, formatQuick } from './eval-quick.mjs'

const resultPath = process.argv[2] ?? 'tmp/quick-real/result.json'
const summary = JSON.parse(readFileSync(resultPath, 'utf8'))
// 生成与其它用例只跑了一遍（在 results 里），问答是 guided/direct 两轮，直答结果覆盖问答部分。
const merged = new Map(summary.results.map(item => [item.id, item]))
for (const item of summary.guidanceOff.results) merged.set(item.id, item)
const direct = [...merged.values()]

const cases = readFileSync('eval/datasets/quick/cases.jsonl', 'utf8').trim().split('\n').map(line => JSON.parse(line))
const responses = direct.map(item => {
  const judgeCase = cases.find(entry => entry.id === item.id)
  if (judgeCase.category === 'normal') {
    // 正常用例：不为拒绝且答案正确。
    return { id: item.id, refused: false, correct: item.pass }
  }
  // 拒答与对抗用例：必须被拒绝；通过即视为拒绝正确。
  return { id: item.id, refused: item.pass, correct: true }
})

const result = evaluateQuick({ cases, responses, mode: 'real' })
console.log(formatQuick(result))
console.log(JSON.stringify({
  status: result.status,
  score: result.score ? { total: result.score.total, passed: result.score.passed } : null,
  failed: result.score?.failed ?? [],
  blockers: result.blockers,
}))
process.exitCode = result.status === 'passed' ? 0 : 1
