// 组卷控制端点前端回归：选材列表、任务详情、取消、整卷重生成。
// 使用 API 路由替身隔离界面状态；真实后端行为由 Go 集成测试与 controls-smoke.mjs 覆盖。
import assert from 'node:assert/strict'
import { chromium } from 'playwright'

const url = process.env.BASE_URL || 'http://127.0.0.1:18080'
const browser = await chromium.launch(process.env.BROWSER_CHANNEL ? { channel: process.env.BROWSER_CHANNEL } : {})
const classroom = { id: 'c', name: '控制端点班', owner_id: 'teacher', archived: false }
const run = {
  id: 'r', paper_id: 'p', title: '控制练习', status: 'queued',
  requested_count: 2, settled_slots: 1, accepted_count: 1, rejected_attempts: 0,
  created_at: '2026-12-06T12:00:00Z',
}
const parameters = {
  title: run.title,
  sources: [{ handout_id: 'h', scope: { kind: 'all' } }],
  question_count: 2,
  type_counts: { single_choice: 1, true_false: 1, fill_blank: 0 },
  difficulty_counts: { easy: 1, medium: 1, hard: 0 },
  focus_points: ['路由选择'],
}
const item = {
  id: 'i1', class_id: 'c', paper_id: 'p', position: 1, revision: 1, type: 'single_choice',
  stem: '哪一层负责路由？', options: [{ id: 'A', text: '物理层' }, { id: 'B', text: '网络层' }],
  answer: 'B', explanation: null, difficulty: 'easy', knowledge_points: ['路由选择'],
  review_state: 'draft', check_state: 'pass', source_validity: 'valid', sources: [],
  updated_at: '2026-12-06T12:00:00Z',
}
let cancelCalls = 0
let regenerateBody = null
let regenerateKey = ''
let cancelled = false

try {
  for (const width of [375, 768, 1440]) {
    cancelCalls = 0
    cancelled = false
    regenerateBody = null
    regenerateKey = ''
    const page = await browser.newPage({ viewport: { width, height: 900 } })
    page.on('dialog', dialog => dialog.accept())
    await page.route('**/api/**', async route => {
      const path = new URL(route.request().url()).pathname
      const method = route.request().method()
      const reply = (json, status = 200) => route.fulfill({ json, status })
      if (path === '/api/health') return reply({ status: 'ok' })
      if (path === '/api/auth/me') return reply({ id: 'teacher', role: 'teacher', name: '教师' })
      if (path === '/api/classes') return reply([classroom])
      if (path === '/api/classes/c') return reply({ classroom, members: [], handouts: [{ id: 'h', title: '班级讲义' }] })
      if (path === '/api/classes/c/quiz/sources') {
        return reply({ items: [{ handout_id: 'h', title: '服务端已发布讲义', generation_id: 'g', locator_types: ['all'], max_ordinal: 3, updated_at: '2026-12-06T12:00:00Z' }], next_cursor: null })
      }
      if (path === '/api/classes/c/quiz/runs' && method === 'GET') return reply({ items: [{ ...run, status: cancelled ? 'cancelled' : run.status }], next_cursor: null })
      if (path === '/api/classes/c/quiz/runs/r' && method === 'GET') {
        return reply({
          id: 'r', class_id: 'c', paper_id: 'p', mode: 'production',
          status: cancelled ? 'cancelled' : run.status, parameters,
          requested_count: 2, settled_slots: 1, accepted_count: 1, rejected_attempts: 0,
          prompt_version: 'v1', model_config_version: 'm1', error_code: null,
          created_at: run.created_at, started_at: null, finished_at: cancelled ? '2026-12-06T12:05:00Z' : null,
        })
      }
      if (path === '/api/classes/c/quiz/runs/r/cancel' && method === 'POST') {
        cancelCalls++
        cancelled = true
        return reply({
          id: 'r', class_id: 'c', paper_id: 'p', mode: 'production', status: 'cancelled', parameters,
          requested_count: 2, settled_slots: 1, accepted_count: 1, rejected_attempts: 0,
          prompt_version: 'v1', model_config_version: 'm1', error_code: null,
          created_at: run.created_at, started_at: null, finished_at: '2026-12-06T12:05:00Z',
        })
      }
      if (path === '/api/classes/c/quiz/papers/p' && method === 'GET') {
        return reply({
          id: 'p', class_id: 'c', title: run.title, status: 'draft', version: 1, requested_count: 2,
          effective_validity: 'valid', focus_points: ['路由选择'],
          coverage: [{ point: '路由选择', item_ids: ['i1'], covered: true }],
          items: [{ item_id: 'i1', position: 1, revision: 1, type: 'single_choice', check_state: 'pass', review_state: 'draft', source_validity: 'valid' }],
          published_at: null, created_at: run.created_at,
        })
      }
      if (path === '/api/classes/c/quiz/items/i1') return reply(item)
      if (path === '/api/classes/c/quiz/papers/p/regenerate' && method === 'POST') {
        regenerateBody = route.request().postDataJSON()
        regenerateKey = route.request().headers()['idempotency-key'] ?? ''
        return reply({ run_id: 'r2', paper_id: 'p2', status: 'queued' }, 202)
      }
      throw Error(`未预期的请求 ${method} ${path}`)
    })

    await page.goto(url)
    await page.getByRole('button', { name: /^我的班级/ }).click()
    await page.locator('.class-list button').first().click()
    await page.getByRole('button', { name: '组卷', exact: true }).click()

    // 浏览器打开任务列表时同时拉取任务详情；详情区必须显示冻结参数与状态。
    await page.getByRole('button', { name: /控制练习/ }).click()
    await page.getByRole('heading', { name: '任务详情' }).waitFor({ timeout: 10000 })
    assert.equal(await page.getByText('排队中', { exact: false }).count() > 0, true)
    assert.equal(await page.getByText('本次重点：路由选择', { exact: false }).count() > 0, true)
    assert.equal(await page.getByRole('button', { name: '取消任务' }).isVisible(), true)

    await page.getByRole('button', { name: '取消任务' }).click()
    await page.getByText('任务已取消，已接受草稿保留', { exact: false }).waitFor({ timeout: 10000 })
    assert.equal(cancelCalls, 1)
    assert.equal(await page.getByRole('button', { name: '取消任务' }).count(), 0)

    await page.getByRole('button', { name: '整卷重生成' }).click()
    await page.getByText('已创建整卷重生成任务：r2', { exact: false }).waitFor({ timeout: 10000 })
    assert.deepEqual(regenerateBody, { expected_version: 1, reason: '教师整卷重生成' })
    assert.ok(regenerateKey.length >= 1)

    // 新建视图的讲义下拉必须使用 /quiz/sources 的服务端列表，而不是班级讲义兜底。
    await page.getByRole('button', { name: '新建组卷' }).click()
    const select = page.locator('.quiz-form select').first()
    assert.equal(await select.locator('option').first().innerText(), '服务端已发布讲义')

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
    assert.ok(overflow <= 1, `${width}px 水平溢出 ${overflow}px`)
    await page.close()
  }
  console.log('PASS 选材列表来自 /quiz/sources')
  console.log('PASS 任务详情显示状态、计数与重点')
  console.log('PASS 取消任务调用端点并刷新为已取消')
  console.log('PASS 整卷重生成携带 expected_version 与幂等键')
  console.log('PASS 375/768/1440 px 无水平溢出')
  console.log('RESULT PASS')
} catch (error) {
  console.error(`FAIL ${error.message}`)
  process.exitCode = 1
} finally {
  await browser.close()
}
