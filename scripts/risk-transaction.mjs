// 高风险：换题事务。预览后按草稿应用；版本不匹配必须整体拒绝且不留下部分修改。
const base = process.env.BASE_URL ?? 'http://127.0.0.1:18080'
const classID = process.env.CLASS_ID ?? 'b67d096f533b8e5de7054faa6ba45ee8'
const results = []
const record = (name, pass, detail = '') => {
  results.push({ name, pass, detail })
  console.log(`${pass ? 'PASS' : 'FAIL'} ${name}${detail ? ` | ${detail}` : ''}`)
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

const teacher = (await call('POST', '/auth/token', { body: { username: 'dsmxap4rs5', password: 'verify-teacher-pass' } })).json?.token
const papers = (await call('GET', `/classes/${classID}/quiz/papers`, { token: teacher })).json?.items ?? []
const draft = papers.find(paper => paper.status === 'draft' && paper.item_count >= 2)
if (!draft) { console.error('没有至少两题的草稿'); process.exit(2) }
const detail = (await call('GET', `/classes/${classID}/quiz/papers/${draft.id}`, { token: teacher })).json
const target = detail.items[0]
const sibling = detail.items[1]
const focusPoint = (detail.focus_points ?? [])[0] ?? (target.knowledge_points ?? [])[0]
record('选中草稿与目标题', Boolean(focusPoint), `paper=${draft.title} item=${target.position} focus=${focusPoint}`)

// 预览（调用模型，约 10–15 秒）
const preview = await call('POST', `/classes/${classID}/quiz/papers/${draft.id}/items/${target.item_id}/replacement-previews`, {
  token: teacher, body: { focus_point: focusPoint },
})
record('生成换题预览', preview.status === 201, `status=${preview.status}`)
const previewID = preview.json?.preview_id
if (!previewID) { console.error(preview.text.slice(0, 200)); process.exit(1) }

const beforeTarget = (await call('GET', `/classes/${classID}/quiz/papers/${draft.id}`, { token: teacher })).json.items.find(item => item.item_id === target.item_id)
const beforeSibling = (await call('GET', `/classes/${classID}/quiz/papers/${draft.id}`, { token: teacher })).json.items.find(item => item.item_id === sibling.item_id)

// 版本不匹配：整体拒绝
const stale = await call('POST', `/classes/${classID}/quiz/papers/${draft.id}/items/${target.item_id}/replacement`, {
  token: teacher,
  body: { preview_id: previewID, expected_version: detail.version, expected_revision: beforeTarget.revision + 9, reason: '事务回滚验证' },
})
record('版本不匹配返回 409', stale.status === 409, `status=${stale.status}`)
const afterStale = (await call('GET', `/classes/${classID}/quiz/papers/${draft.id}`, { token: teacher })).json
record('失败后目标题未改', afterStale.items.find(item => item.item_id === target.item_id).revision === beforeTarget.revision,
  `revision=${afterStale.items.find(item => item.item_id === target.item_id).revision}`)
record('失败后试卷版本未改', afterStale.version === detail.version, `version=${afterStale.version}`)

// 正确应用：只改目标题
const applied = await call('POST', `/classes/${classID}/quiz/papers/${draft.id}/items/${target.item_id}/replacement`, {
  token: teacher,
  body: { preview_id: previewID, expected_version: detail.version, expected_revision: beforeTarget.revision, reason: '事务提交验证' },
})
record('正确应用返回 200', applied.status === 200, `status=${applied.status}`)
const afterApply = (await call('GET', `/classes/${classID}/quiz/papers/${draft.id}`, { token: teacher })).json
const targetAfter = afterApply.items.find(item => item.item_id === target.item_id)
const siblingAfter = afterApply.items.find(item => item.item_id === sibling.item_id)
record('目标题修订号 +1', targetAfter.revision === beforeTarget.revision + 1, `revision=${targetAfter.revision}`)
record('其余题修订号不变', siblingAfter.revision === beforeSibling.revision, `revision=${siblingAfter.revision}`)
record('草稿内应用不改试卷发布版本', afterApply.version === detail.version, `version=${afterApply.version}（发布版本只在发布时递增）`)

// 同一预览再用一次：已消费，拒绝
const reused = await call('POST', `/classes/${classID}/quiz/papers/${draft.id}/items/${target.item_id}/replacement`, {
  token: teacher,
  body: { preview_id: previewID, expected_version: afterApply.version, expected_revision: targetAfter.revision, reason: '重复应用' },
})
record('同一预览不可重放', reused.status === 409, `status=${reused.status}`)

console.log(JSON.stringify({ passed: results.filter(item => item.pass).length, total: results.length }))
process.exitCode = results.every(item => item.pass) ? 0 : 1
