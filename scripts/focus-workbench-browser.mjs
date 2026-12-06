import assert from 'node:assert/strict'
import { chromium } from 'playwright'

const url = process.env.BASE_URL || 'http://127.0.0.1:18084'
const browser = await chromium.launch(process.env.BROWSER_CHANNEL ? { channel: process.env.BROWSER_CHANNEL } : {})
const points = ['路由选择', '拥塞控制', '流量控制']
const classroom = { id: 'c', name: '网络课堂', owner_id: 'teacher', archived: false }
const run = { id: 'r', paper_id: 'p', title: '网络练习', status: 'succeeded', requested_count: 8, accepted_count: 8, settled_slots: 8 }

try {
  for (const width of [375, 768, 1440]) {
    const page = await browser.newPage({ viewport: { width, height: 900 } })
    const items = Array.from({ length: 8 }, (_, i) => ({
      id: String(i + 1), position: i + 1, revision: 1, type: 'true_false', stem: '原题 ' + (i + 1),
      options: [], answer: true, knowledge_points: [points[i < 5 ? 0 : 1]], sources: [], review_state: 'approved', check_state: 'pass',
    }))
    let paperFailure = 0
    let applies = 0, reads = 0, failRefresh = false, conflict = false, published = false, submitted
    await page.route('**/api/**', async route => {
      const path = new URL(route.request().url()).pathname
      const reply = (json, status = 200) => route.fulfill({ json, status })
      if (path === '/api/health') return reply({ status: 'ok' })
      if (path === '/api/auth/me') return reply({ id: 'teacher', role: 'teacher', name: '教师' })
      if (path === '/api/classes') return reply([classroom])
      if (path === '/api/classes/c') return reply({ classroom, members: [], handouts: [{ id: 'h', title: '网络讲义' }] })
      if (path.endsWith('/runs')) {
        if (route.request().method() === 'POST') { submitted = route.request().postDataJSON(); return reply({ run_id: 'new' }, 201) }
        return reply({ items: [...Array.from({ length: 30 }, (_, i) => ({ ...run, id: 'older-' + i, title: '其他任务 ' + i })), run] })
      }
      if (path === '/api/classes/c/quiz/sources') {
        return reply({ items: [{ handout_id: 'h', title: '网络讲义', generation_id: 'g', locator_types: ['all', 'pdf_page'], max_ordinal: 3, updated_at: '2026-12-06T12:00:00Z' }], next_cursor: null })
      }
      if (path === '/api/classes/c/quiz/runs/r') {
        return reply({
          id: 'r', class_id: 'c', paper_id: 'p', mode: 'production', status: 'succeeded',
          parameters: { title: run.title, sources: [{ handout_id: 'h', scope: { kind: 'all' } }], question_count: 8,
            type_counts: { single_choice: 0, true_false: 8, fill_blank: 0 },
            difficulty_counts: { easy: 8, medium: 0, hard: 0 } },
          requested_count: 8, settled_slots: 8, accepted_count: 8, rejected_attempts: 0,
          prompt_version: 'v1', model_config_version: 'm1', error_code: null,
          created_at: '2026-12-06T12:00:00Z', started_at: null, finished_at: '2026-12-06T12:05:00Z',
        })
      }
      if (path.endsWith('/papers/p')) {
        if (paperFailure) return reply({error:'详情读取失败'}, paperFailure)
        if (failRefresh) { failRefresh = false; return reply({error:'读取失败'}, 503) }
        const coverage = points.map(point => {
          const ids = items.filter(item => item.knowledge_points.includes(point)).map(item => item.id)
          return { point, item_ids: ids, covered: !!ids.length }
        })
        return reply({ id: 'p', title: run.title, status: published ? 'published' : 'draft', version: 1, focus_points: points,
          coverage, items: items.map(item => ({ item_id: item.id })) })
      }
      if (path.endsWith('/replacement-previews')) {
        assert.equal(route.request().postDataJSON().focus_point, points[2])
        return reply({ preview_id: 'seen', old: items[3], new: { ...items[3], stem: '候选题' },
          sources: [{ Quote: '接收窗口', Ordinal: 2, CharStart: 1, CharEnd: 5 }], expires_at: new Date(Date.now()+60000).toISOString() }, 201)
      }
      if (path.endsWith('/replacement')) {
        const body = route.request().postDataJSON()
        assert.equal(body.preview_id, 'seen')
        assert.equal(body.expected_revision, 1)
        assert.equal(body.expected_version, 1)
        if (conflict) return reply({code:'PREVIEW_EXPIRED',error:'预览已过期'}, 409)
        applies++
        items[3] = { ...items[3], stem: '候选题', knowledge_points: [points[2]], revision: 2, review_state: 'draft' }
        failRefresh = true
        return reply(items[3])
      }
      if (path.includes('/quiz/items/')) { reads++; return reply(items[Number(path.split('/').pop())-1]) }
      throw Error('未预期的请求 ' + path)
    })
    await page.goto(url)
    const picker = page.getByRole('button',{name:/^我的班级/})
    assert.ok(!(await page.locator('.class-picker').isVisible()))
    await picker.click()
    await page.locator('.class-list button').click()
    assert.ok(!(await page.locator('.class-picker').isVisible()))
    await page.getByRole('button', { name:'组卷',exact:true }).click()
    assert.equal(await page.locator('.quiz-form').count(),0)
    await page.getByRole('button',{name:'新建组卷',exact:true}).click()
    assert.equal(await page.locator('.run-list').count(),0)
    const input = page.getByLabel('本次重点', {exact:false})
    const submit = page.getByRole('button',{name:'提交组卷'})
    for (const invalid of ['IP, i p', 'a,,b', '超'.repeat(51), Array.from({length:11},(_,i)=>i).join(',')]) {
      await input.fill(invalid)
      await input.blur()
      assert.ok(await submit.isDisabled())
    }
    await input.fill('草稿重点')
    await page.getByRole('button',{name:'查看组卷任务'}).click()
    await page.getByRole('button',{name:'新建组卷',exact:true}).click()
    assert.equal(await input.inputValue(),'草稿重点')
    await input.fill(points[0]+'，'+points[1]+'\n'+points[2])
    await submit.click()
    await page.getByText('任务已提交：new').waitFor()
    assert.deepEqual(submitted.focus_points, points)
    assert.ok(await page.locator('.run-list').evaluate(el => el.scrollHeight > el.clientHeight))
    const selectedTask = page.locator('.run-list button').filter({hasText:run.title})
    paperFailure = 404
    await selectedTask.click()
    await page.getByRole('alert').getByText('详情读取失败').waitFor()
    assert.equal(await page.locator('.quiz-paper').count(),0)
    paperFailure = 503
    await Promise.all([page.waitForResponse(r=>r.status()===503),page.getByRole('button',{name:'重试'}).click()])
    paperFailure = 0
    await page.getByRole('button',{name:'重试'}).click()
    assert.equal(await page.locator('.quiz-list').isVisible(),width > 760)
    const counts = page.locator('.coverage strong')
    await counts.first().waitFor()
    assert.deepEqual(await counts.allTextContents(), ['5 题','3 题','0 题'])
    const choose = () => page.locator('.replace-select select').nth(3).selectOption(points[2])
    const modal = page.getByRole('dialog')
    await choose()
    await modal.getByText('接收窗口').waitFor()
    assert.equal(await modal.evaluate(el=>el.scrollWidth<=el.clientWidth),true)
    await modal.getByRole('button',{name:'放弃'}).click()
    assert.equal(applies,0)
    conflict = true
    await choose()
    await modal.getByRole('button',{name:'确认替换'}).click()
    await modal.getByRole('alert').waitFor()
    assert.ok(await modal.getByRole('button',{name:'确认替换'}).isDisabled())
    await modal.getByRole('button',{name:'关闭'}).click()
    conflict = false
    await choose()
    await modal.getByRole('button',{name:'确认替换'}).click()
    await page.getByText('覆盖统计未能更新').waitFor()
    await page.getByRole('button',{name:'重试'}).click()
    await counts.first().waitFor()
    assert.deepEqual(await counts.allTextContents(), ['4 题','3 题','1 题'])
    assert.equal(applies,1)
    assert.equal(reads,8)
    const changed = page.locator('.item-card').nth(3)
    await changed.getByText('候选题').waitFor()
    await changed.locator('.focus-tags').getByText(points[2]).waitFor()
    assert.equal(await page.locator('.item-card').getByText('已批准',{exact:true}).count(),7)
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
    published = true
    if (width <= 760) await page.getByRole('button',{name:'返回任务列表',exact:false}).click()
    await selectedTask.click()
    await page.getByText('已发布 · 版本', { exact:false }).waitFor()
    assert.equal(await page.locator('.replace-select').count(),0)
    console.log(width + 'px PASS: validation, 5/3/0, discard, conflict, apply, refresh retry, 4/3/1, published')
    await page.close()
  }
} finally { await browser.close() }
