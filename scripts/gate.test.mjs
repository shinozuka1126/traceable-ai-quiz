import assert from 'node:assert/strict'
import { test } from 'node:test'

import { EXIT, GateError, assertRunnable, missingTools, runGate } from './gate.mjs'

const quiet = () => {}

const okStep = (id, requires = []) => ({ id, title: `步骤 ${id}`, command: 'true', requires })

// 正常路径：全部步骤退出码 0，结尾为 passed，并按顺序执行。
test('全部步骤通过时返回 passed 与退出码 0', () => {
  const executed = []
  const result = runGate({
    steps: [okStep('a'), okStep('b')],
    tools: {},
    execute: (step) => {
      executed.push(step.id)
      return 0
    },
    log: quiet,
  })
  assert.equal(result.status, 'passed')
  assert.equal(result.exitCode, EXIT.passed)
  assert.deepEqual(executed, ['a', 'b'])
  assert.deepEqual(result.completed, ['a', 'b'])
})

// 失败路径：任一步非 0 即整体失败，且后续步骤不得执行。
test('任一步失败时返回 failed 与退出码 1，并停止后续步骤', () => {
  const executed = []
  const result = runGate({
    steps: [okStep('a'), okStep('b'), okStep('c')],
    tools: {},
    execute: (step) => {
      executed.push(step.id)
      return step.id === 'b' ? 3 : 0
    },
    log: quiet,
  })
  assert.equal(result.status, 'failed')
  assert.equal(result.exitCode, EXIT.failed)
  assert.equal(result.step, 'b')
  assert.deepEqual(executed, ['a', 'b'])
})

// 阻断路径：必需工具缺失时不执行任何步骤，退出码 2。
test('必需工具缺失时返回 blocked 且一步都不执行', () => {
  let called = false
  const result = runGate({
    steps: [okStep('go', ['docker'])],
    tools: { docker: () => ({ ok: false, reason: '守护进程不可达' }) },
    execute: () => {
      called = true
      return 0
    },
    log: quiet,
  })
  assert.equal(result.status, 'blocked')
  assert.equal(result.exitCode, EXIT.blocked)
  assert.equal(called, false)
  assert.deepEqual(result.missing, [{ name: 'docker', reason: '守护进程不可达' }])
})

test('步骤声明了未登记的工具时同样阻断', () => {
  const result = runGate({
    steps: [okStep('x', ['mystery'])],
    tools: {},
    execute: () => 0,
    log: quiet,
  })
  assert.equal(result.exitCode, EXIT.blocked)
  assert.equal(result.missing[0].name, 'mystery')
})

// 边界：空命令、未实现标记、缺 id、重复 id、空步骤表都必须在运行前被拒绝。
test('未实现的检查不得以空命令冒充通过', () => {
  assert.throws(() => assertRunnable([{ id: 'x', title: '空的', command: '   ' }]), GateError)
  assert.throws(() => assertRunnable([{ id: 'x', title: '未实现', command: 'true', implemented: false }]), GateError)
  assert.throws(() => assertRunnable([{ id: 'x', title: '无命令' }]), GateError)
})

test('步骤表本身不合法时拒绝运行', () => {
  assert.throws(() => assertRunnable([]), GateError)
  assert.throws(() => assertRunnable([{ title: '缺 id', command: 'true' }]), GateError)
  assert.throws(() => assertRunnable([okStep('a'), okStep('a')]), GateError)
  assert.throws(() => assertRunnable([{ id: 'a', title: '参数类型错', command: 'true', args: 'nope' }]), GateError)
})

test('missingTools 只汇总声明过的工具并去重', () => {
  const missing = missingTools([okStep('a', ['docker', 'node']), okStep('b', ['node'])], {
    docker: () => ({ ok: true }),
    node: () => ({ ok: false, reason: '缺少' }),
  })
  assert.deepEqual(missing.map((item) => item.name), ['node'])
})
