// 门禁执行器：把检查登记成步骤，统一处理通过 / 失败 / 阻断三种退出码。
//
// 约定（与 docs/evaluation.md 的门禁退出码一致）：
//   0 passed —— 全部步骤退出码 0
//   1 failed —— 某个步骤退出码非 0，后续步骤不再执行
//   2 blocked —— 必需工具缺失或依赖不可达，或门禁配置本身不合法
//
// 步骤必须真的执行命令。未实现的检查不得登记为空命令冒充通过：
// command 为空、implemented=false 或 id 重复都会在运行前抛错，最终以 blocked 退出。

export const EXIT = { passed: 0, failed: 1, blocked: 2 }

export class GateError extends Error {}

// assertRunnable 在执行前拒绝任何“看起来有步骤、实际什么也没做”的登记。
export function assertRunnable(steps) {
  if (!Array.isArray(steps) || steps.length === 0) {
    throw new GateError('门禁没有任何步骤')
  }
  const seen = new Set()
  for (const step of steps) {
    if (!step || typeof step.id !== 'string' || step.id.trim() === '') {
      throw new GateError('步骤缺少 id')
    }
    if (seen.has(step.id)) {
      throw new GateError(`步骤 id 重复：${step.id}`)
    }
    seen.add(step.id)
    if (typeof step.title !== 'string' || step.title.trim() === '') {
      throw new GateError(`步骤 ${step.id} 缺少标题`)
    }
    if (step.implemented === false) {
      throw new GateError(`步骤 ${step.id} 尚未实现，不能登记为空检查`)
    }
    if (typeof step.command !== 'string' || step.command.trim() === '') {
      throw new GateError(`步骤 ${step.id} 没有可执行命令`)
    }
    if (step.args !== undefined && !Array.isArray(step.args)) {
      throw new GateError(`步骤 ${step.id} 的 args 必须是数组`)
    }
  }
  return steps
}

// missingTools 汇总所有步骤声明的必需工具，并调用各自的探针。
// 探针返回 { ok: true } 或 { ok: false, reason }；未登记的工具同样视为阻断。
export function missingTools(steps, tools) {
  const required = new Set(steps.flatMap((step) => step.requires ?? []))
  const missing = []
  for (const name of required) {
    const probe = tools[name]
    if (typeof probe !== 'function') {
      missing.push({ name, reason: '未登记探针' })
      continue
    }
    const result = probe()
    if (!result || result.ok !== true) {
      missing.push({ name, reason: result?.reason ?? '不可用' })
    }
  }
  return missing
}

// runGate 依次执行步骤；execute(step) 必须同步返回退出码。
export function runGate({ steps, tools = {}, execute, log = console.log }) {
  assertRunnable(steps)
  if (typeof execute !== 'function') {
    throw new GateError('缺少 execute 回调')
  }

  const missing = missingTools(steps, tools)
  if (missing.length > 0) {
    for (const item of missing) {
      log(`BLOCKED: 必需工具 ${item.name} 不可用（${item.reason}）`)
    }
    return { status: 'blocked', exitCode: EXIT.blocked, missing, completed: [] }
  }

  const completed = []
  for (const step of steps) {
    log(`==> [${step.id}] ${step.title}`)
    const code = execute(step)
    if (code !== 0) {
      log(`FAILED: [${step.id}] 退出码 ${code}`)
      return { status: 'failed', exitCode: EXIT.failed, step: step.id, completed }
    }
    completed.push(step.id)
  }
  return { status: 'passed', exitCode: EXIT.passed, completed }
}
