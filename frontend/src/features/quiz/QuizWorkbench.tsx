import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError } from '../../api/client'
import {
  quiz, runStatusLabel,
  type GenerationRequest, type ItemDetail, type PaperDetail, type RunDetail, type RunSummary,
  type SourceSummary,
} from '../../api/quiz'
import { Empty, Failure, Loading } from '../../components/States'
import { ReplacementDialog } from './ReplacementDialog'
import { ItemCard } from './ItemCard'

type Handout = { id: string; title: string }

type Props = { classID: string; handouts: Handout[]; canEdit: boolean }

function messageOf(cause: unknown): string {
  return cause instanceof ApiError ? cause.message : '网络不可达，正在自动重试'
}

const runDateFormat = new Intl.DateTimeFormat('zh-CN', {
  month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
})

function runDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : runDateFormat.format(date)
}

const POLL_MS = 2000

export function QuizWorkbench({ classID, handouts, canEdit }: Props) {
  const [view, setView] = useState<'browse' | 'create'>('browse')
  const [selectedRun, setSelectedRun] = useState<RunSummary | null>(null)
  const [mobileList, setMobileList] = useState(true)
  const [paperState, setPaperState] = useState<'idle' | 'loading' | 'error'>('idle')
  const [runs, setRuns] = useState<RunSummary[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const [paper, setPaper] = useState<PaperDetail | null>(null)
  const [items, setItems] = useState<ItemDetail[]>([])
  const [pickedItem, setPickedItem] = useState<ItemDetail | null>(null)
  const [runDetail, setRunDetail] = useState<RunDetail | null>(null)
  const [sources, setSources] = useState<SourceSummary[] | null>(null)
  const [sourcesError, setSourcesError] = useState<string | null>(null)

  const [focusInput, setFocusInput] = useState('')
  const [focusTouched, setFocusTouched] = useState(false)
  const [target, setTarget] = useState<{ item: ItemDetail; point: string } | null>(null)
  const [coverageState, setCoverageState] = useState<'ready' | 'loading' | 'error'>('ready')
  const paperSequence = useRef(0)
  const focusPoints = focusInput.trim() ? focusInput.split(/[,，\n]/).map(point => point.trim()) : []
  const normalized = focusPoints.map(point => point.replace(/[ \t\r　]/g, '').toLowerCase())
  const focusError = focusPoints.length > 10 ? '最多可填写 10 个重点' :
    focusPoints.some(point => !point) ? '分隔符之间须填写重点' :
    focusPoints.some(point => [...point].length > 50) ? '每个重点最多 50 字' :
    new Set(normalized).size !== focusPoints.length ? '本次重点不能重复' : ''
  const [title, setTitle] = useState('随堂练习')
  const [count, setCount] = useState(3)
  const [types, setTypes] = useState({ single_choice: 2, true_false: 1, fill_blank: 0 })
  const [levels, setLevels] = useState({ easy: 2, medium: 1, hard: 0 })
  const [handoutID, setHandoutID] = useState<string>(handouts[0]?.id ?? '')

  const pollRef = useRef<number | undefined>(undefined)

  // 选材列表只来自服务端的已发布讲义；失败时退回班级讲义列表并明确提示。
  useEffect(() => {
    let alive = true
    quiz.sources(classID)
      .then(list => { if (alive) { setSources(list.items); setSourcesError(null) } })
      .catch(cause => {
        if (alive) setSourcesError(cause instanceof ApiError ? cause.message : '选材列表加载失败，请刷新页面重试')
      })
    return () => { alive = false }
  }, [classID])

  const handoutOptions: { id: string; title: string; locatorTypes?: string[]; maxOrdinal?: number }[] =
    sources ? sources.map(item => ({
      id: item.handout_id, title: item.title, locatorTypes: item.locator_types, maxOrdinal: item.max_ordinal,
    })) : handouts.map(item => ({ id: item.id, title: item.title }))

  useEffect(() => {
    if (handoutOptions.length === 0) return
    if (!handoutOptions.some(option => option.id === handoutID)) setHandoutID(handoutOptions[0].id)
  }, [handoutOptions, handoutID])

  const loadRuns = useCallback(async () => {
    try {
      const list = await quiz.runs(classID)
      setRuns(list.items)
      setError(null)
    } catch (cause) {
      // 失败时保留上一份数据；没有数据时保持 null，绝不把失败伪装成空态。
      setError(messageOf(cause))
    }
  }, [classID])

  useEffect(() => {
    let alive = true
    const tick = () => { if (alive) void loadRuns() }
    tick()
    pollRef.current = window.setInterval(tick, POLL_MS)
    // 页面回到前台时立即补一次，避免后台标签页暂停轮询后数据过期。
    const onVisible = () => { if (document.visibilityState === 'visible') tick() }
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      alive = false
      if (pollRef.current) window.clearInterval(pollRef.current)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [loadRuns])

  const typeSum = types.single_choice + types.true_false + types.fill_blank
  const levelSum = levels.easy + levels.medium + levels.hard
  const invalidReason =
    count < 1 || count > 30 ? '题量须为 1–30' :
    !handoutID ? '请选择讲义' :
    typeSum !== count ? `题型合计 ${typeSum} 与题量 ${count} 不一致` :
    levelSum !== count ? `难度合计 ${levelSum} 与题量 ${count} 不一致` : null

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (focusError) { setFocusTouched(true); return }
    if (invalidReason) { setNotice(invalidReason); return }
    setBusy(true); setNotice(null)
    const body: GenerationRequest = {
      title: title.trim() || '未命名练习',
      sources: [{ handout_id: handoutID, scope: { kind: 'all' } }],
      question_count: count,
      type_counts: types,
      difficulty_counts: levels,
      include_explanation: true,
      ...(focusPoints.length ? { focus_points: focusPoints } : {}),
    }
    try {
      // 每次提交生成独立幂等键：网络重试不会重复建任务。
      const created = await quiz.submitRun(classID, body, crypto.randomUUID())
      ++paperSequence.current
      setSelectedRun(null)
      setPaper(null)
      setPickedItem(null)
      setPaperState('idle')
      setMobileList(true)
      setView('browse')
      setNotice(`任务已提交：${created.run_id}`)
      await loadRuns()
    } catch (cause) {
      setNotice(messageOf(cause))
    } finally {
      setBusy(false)
    }
  }

  const openRun = async (run: RunSummary) => {
    setSelectedRun(run)
    setMobileList(false)
    const sequence = ++paperSequence.current
    setNotice(null)
    setPaper(null)
    setRunDetail(null)
    setPickedItem(null)
    setTarget(null)
    setCoverageState('ready')
    setPaperState('loading')
    try {
      const info = await quiz.run(classID, run.id)
      if (sequence !== paperSequence.current) return
      setRunDetail(info)
      const detail = run.paper_id ? await quiz.paper(classID, run.paper_id) : null
      if (sequence !== paperSequence.current) return
      if (!detail) { setPaperState('idle'); return }
      const loaded = await Promise.all(detail.items.map(ref => quiz.item(classID, ref.item_id)))
      if (sequence !== paperSequence.current) return
      setPaper(detail)
      setPaperState('idle')
      setItems(loaded)
    } catch (cause) {
      if (sequence !== paperSequence.current) return
      setPaperState('error')
      setNotice(cause instanceof ApiError ? cause.message : '无法读取任务或试卷，请检查网络连接')
    }
  }

  const refreshCoverage = async () => {
    if (!paper) return
    const sequence = paperSequence.current
    setCoverageState('loading')
    try {
      const updated = await quiz.paper(classID, paper.id)
      if (sequence !== paperSequence.current) return
      if (paper.focus_points?.length && !updated.coverage?.length) throw new Error()
      setPaper(updated)
      setCoverageState('ready')
    } catch {
      if (sequence === paperSequence.current) setCoverageState('error')
    }
  }

  const active = runs?.some(run => run.status === 'queued' || run.status === 'running') ?? false

  // 发布需要显式确认实际题数；题量不足时这一确认就是教师的知情同意。
  const publishPaper = async () => {
    if (!paper) return
    const confirmed = window.confirm(`确认发布「${paper.title}」？实际题数：${paper.items.length} 题（要求 ${paper.requested_count} 题）。`)
    if (!confirmed) return
    setBusy(true); setNotice(null)
    try {
      const published = await quiz.publish(classID, paper.id, {
        expected_version: paper.version,
        confirm_actual_count: paper.items.length,
      })
      setPaper(published)
      setNotice('已发布，可导出学生版与教师版')
    } catch (cause) {
      setNotice(messageOf(cause))
    } finally {
      setBusy(false)
    }
  }

  // 取消只改变任务状态；已接受草稿保留，因此不需要二次确认题量。
  const cancelSelectedRun = async () => {
    if (!selectedRun) return
    if (!window.confirm(`确认取消「${selectedRun.title}」？已生成的草稿会保留。`)) return
    setBusy(true); setNotice(null)
    try {
      const updated = await quiz.cancelRun(classID, selectedRun.id)
      setRunDetail(updated)
      setSelectedRun(previous => previous ? { ...previous, status: updated.status } : previous)
      setNotice('任务已取消，已接受草稿保留')
      await loadRuns()
    } catch (cause) {
      setNotice(messageOf(cause))
    } finally {
      setBusy(false)
    }
  }

  // 整卷重生成创建新任务与新草稿卷，旧卷及其审核记录保持不变。
  const regenerateWholePaper = async () => {
    if (!paper) return
    if (!window.confirm(`将按当前参数创建新的草稿卷，旧卷「${paper.title}」保持不变。继续？`)) return
    setBusy(true); setNotice(null)
    try {
      const created = await quiz.regeneratePaper(classID, paper.id,
        { expected_version: paper.version, reason: '教师整卷重生成' }, crypto.randomUUID())
      setNotice(`已创建整卷重生成任务：${created.run_id}`)
      await loadRuns()
    } catch (cause) {
      setNotice(messageOf(cause))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="quiz">
      <nav className="workbench-nav" aria-label="组卷工作区">
        <button type="button" aria-pressed={view === 'browse'} onClick={() => setView('browse')}>查看组卷任务</button>
        {canEdit && <button type="button" aria-pressed={view === 'create'} onClick={() => setView('create')}>新建组卷</button>}
      </nav>
      {view === 'create' && canEdit ? <section className="quiz-form">
        <h2>新建组卷</h2>
        <form className="stack" onSubmit={submit}>
          <label>标题<input value={title} onChange={e => setTitle(e.target.value)} maxLength={100} /></label>
          <label>讲义
            <select value={handoutID} onChange={e => setHandoutID(e.target.value)}>
              {handoutOptions.length === 0 && <option value="">（暂无已发布讲义）</option>}
              {handoutOptions.map(option => <option key={option.id} value={option.id}>{option.title}</option>)}
            </select>
          </label>
          {sourcesError && <p className="meta warn">选材列表加载失败，暂用班级讲义列表：{sourcesError}</p>}
          <label>本次重点（选填）
            <textarea value={focusInput} onChange={e => setFocusInput(e.target.value)} onBlur={() => setFocusTouched(true)}
              aria-invalid={focusTouched && Boolean(focusError)} aria-describedby="focus-help"
              placeholder="路由选择，拥塞控制，流量控制" rows={2} />
          </label>
          <p id="focus-help" className="meta">{focusTouched && focusError || '用逗号或换行分隔，最多 10 个重点，每个最多 50 字。'}</p>
          <label>题量<input type="number" min={1} max={30} value={count} onChange={e => setCount(Number(e.target.value))} /></label>
          <fieldset>
            <legend>题型</legend>
            {(['single_choice', 'true_false', 'fill_blank'] as const).map(key => (
              <label key={key}>
                {key === 'single_choice' ? '单选' : key === 'true_false' ? '判断' : '填空'}
                <input type="number" min={0} value={types[key]} onChange={e => setTypes({ ...types, [key]: Number(e.target.value) })} />
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>难度</legend>
            {(['easy', 'medium', 'hard'] as const).map(key => (
              <label key={key}>
                {key === 'easy' ? '容易' : key === 'medium' ? '中等' : '困难'}
                <input type="number" min={0} value={levels[key]} onChange={e => setLevels({ ...levels, [key]: Number(e.target.value) })} />
              </label>
            ))}
          </fieldset>
          <button className="primary" type="submit" disabled={busy || !canEdit || Boolean(invalidReason || focusError)}>{busy ? '提交中…' : '提交组卷'}</button>
          {invalidReason && <p className="meta warn">{invalidReason}</p>}
          {notice && <p className="meta">{notice}</p>}
        </form>
      </section> : <>
      {notice && paperState !== 'error' && <p className="meta" role="status">{notice}</p>}
      <div className={`run-workspace ${mobileList ? 'show-list' : 'show-paper'}`}>
      <aside className="quiz-list" aria-label="组卷任务列表">
        <header className="quiz-list-head">
          <h2>组卷任务</h2>
          <button type="button" className="run-refresh" onClick={() => void loadRuns()}><span aria-hidden="true">↻</span> 刷新</button>
        </header>
        {error && <Failure message={error} onRetry={() => void loadRuns()} />}
        {runs === null ? (error ? null : <Loading label="正在加载任务…" />) : runs.length === 0 ? (error ? null : <Empty>还没有组卷任务。{canEdit ? '可从「新建组卷」创建第一个任务。' : '等待老师创建。'}</Empty>) : (
          <ul className="run-list">
            {runs.map(run => (
              <li key={run.id}>
                <button type="button" aria-current={selectedRun?.id === run.id || undefined} onClick={() => void openRun(run)}>
                  <span className="run-caption">
                    <span className={`run-status ${run.status}`}>{runStatusLabel[run.status]}</span>
                    <time dateTime={run.created_at}>{runDate(run.created_at)}</time>
                  </span>
                  <strong>{run.title}</strong>
                  <span className="run-metrics">
                    <span>已生成 <b>{run.accepted_count}</b> / {run.requested_count} 题</span>
                    <span>已结算 {run.settled_slots}</span>
                  </span>
                  {(run.status === 'running' || run.status === 'queued') && run.requested_count > 0 &&
                    <progress className="run-progress" value={run.settled_slots} max={run.requested_count} aria-label="题位结算进度" />}
                </button>
              </li>
            ))}
          </ul>
        )}
        {active && <p className="meta">生成进行中，每 2 秒自动刷新。</p>}
      </aside>
      <div className="paper-reader">
        <button type="button" className="task-back" onClick={() => setMobileList(true)}>← 返回任务列表</button>
        {runDetail && (
          <section className="run-detail" aria-label="任务详情">
            <header className="quiz-list-head">
              <h2>任务详情</h2>
              {canEdit && (runDetail.status === 'queued' || runDetail.status === 'running') &&
                <button type="button" className="danger" disabled={busy} onClick={() => void cancelSelectedRun()}>取消任务</button>}
            </header>
            <p className="meta">
              {runStatusLabel[runDetail.status]} · 已结算 {runDetail.settled_slots}/{runDetail.requested_count}
              {' · '}自检通过 {runDetail.accepted_count} · 拒绝尝试 {runDetail.rejected_attempts}
            </p>
            {runDetail.error_code && <p className="meta warn">失败原因：{runDetail.error_code}</p>}
            <p className="meta">
              提示词 {runDetail.prompt_version} · 模型配置 {runDetail.model_config_version}
              {' · '}创建 {runDate(runDetail.created_at)}
              {runDetail.started_at ? ` · 开始 ${runDate(runDetail.started_at)}` : ''}
              {runDetail.finished_at ? ` · 结束 ${runDate(runDetail.finished_at)}` : ''}
            </p>
            {Boolean(runDetail.parameters?.focus_points?.length) &&
              <p className="meta">本次重点：{runDetail.parameters.focus_points?.join('、')}</p>}
          </section>
        )}
        {paperState === 'error' && selectedRun ? <Failure message={notice ?? '无法读取试卷'} onRetry={() => void openRun(selectedRun)} /> :
          paperState === 'loading' ? <Loading label="正在读取试卷与题目…" /> :
          !paper && <Empty>{selectedRun ? '该任务尚无可查看的试卷。' : '选择一个组卷任务，查看本次生成的题目。'}</Empty>}
      {paper && (
        <section className="quiz-paper">
          <header className="quiz-list-head">
            <h2>{paper.title}</h2>
            <span className="meta">
              {paper.status === 'published' ? '已发布' : '草稿'} · 版本 {paper.version} · {paper.items.length} 题
            </span>
            {paper.status === 'draft' ? (
              <div className="row">
                {canEdit && <button type="button" disabled={busy} onClick={() => void regenerateWholePaper()}>整卷重生成</button>}
                <button
                  type="button"
                  className="primary"
                  disabled={!canEdit}
                  onClick={() => void publishPaper()}
                >发布</button>
              </div>
            ) : (
              <div className="row">
                {canEdit && <button type="button" disabled={busy} onClick={() => void regenerateWholePaper()}>整卷重生成</button>}
                <a href={quiz.exportURL(classID, paper.id, 'json', 'student')}>学生版 JSON</a>
                <a href={quiz.exportURL(classID, paper.id, 'markdown', 'student')}>学生版 Markdown</a>
                <a href={quiz.exportURL(classID, paper.id, 'json', 'teacher')}>教师版 JSON</a>
              </div>
            )}
          </header>
          {coverageState === 'loading' && <Loading label="正在更新覆盖统计…" />}
          {coverageState === 'error' && <Failure message="覆盖统计未能更新" onRetry={() => void refreshCoverage()} />}
          {coverageState === 'ready' && Boolean(paper.coverage?.length) && <section className="coverage" aria-label="重点覆盖" aria-live="polite">
            <h3>重点覆盖</h3>
            <ul>{paper.coverage?.map(entry => <li key={entry.point} className={entry.item_ids.length ? '' : 'uncovered'}>
              {entry.point} <strong>{entry.item_ids.length} 题</strong>{!entry.item_ids.length && <small>未覆盖</small>}
            </li>)}</ul>
          </section>}
          {items.length === 0 ? <Empty>这份试卷还没有题目。</Empty> : items.map(item => (
            <ItemCard key={item.id} item={item} onPick={canEdit && paper.status === 'draft' ? setPickedItem : undefined}
              tags={coverageState === 'ready' ? paper.coverage?.filter(entry => entry.item_ids.includes(item.id)).map(entry => entry.point) : undefined}
              targets={canEdit && paper.status === 'draft' && coverageState === 'ready' ? paper.focus_points : undefined}
              onReplace={point => setTarget({ item, point })} />
          ))}
        </section>
      )}

      {target && paper && <ReplacementDialog classID={classID} paper={paper} item={target.item} point={target.point}
        onClose={() => setTarget(null)} onApplied={saved => {
          setItems(previous => previous.map(entry => entry.id === saved.id ? saved : entry))
          setPickedItem(previous => previous?.id === saved.id ? null : previous)
          setTarget(null)
          void refreshCoverage()
        }} />}

      {pickedItem && (
        <section className="quiz-editor">
          <header className="quiz-list-head">
            <h2>编辑题 {pickedItem.position ?? ''}</h2>
            <button type="button" onClick={() => setPickedItem(null)}>关闭</button>
          </header>
          <ItemEditor
            classID={classID}
            item={pickedItem}
            onSaved={async saved => {
              setPickedItem(saved)
              if (paper?.focus_points?.length) await refreshCoverage()
              setItems(previous => previous.map(entry => (entry.id === saved.id ? saved : entry)))
            }}
          />
        </section>
      )}
      </div>
      </div></>}
    </div>
  )
}

// ItemEditor 负责全量提交可编辑字段：保存后修订 +1、审核回到待审。
function ItemEditor({ classID, item, onSaved }: { classID: string; item: ItemDetail; onSaved: (item: ItemDetail) => Promise<void> }) {
  const [stem, setStem] = useState(item.stem)
  const [options, setOptions] = useState(item.options)
  const [answer, setAnswer] = useState(String(item.answer))
  const [explanation, setExplanation] = useState(item.explanation ?? '')
  const [points, setPoints] = useState(item.knowledge_points.join('、'))
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<string | null>(null)

  const save = async (event: React.FormEvent) => {
    event.preventDefault()
    setBusy(true); setMessage(null)
    try {
      const saved = await quiz.patchItem(classID, item.id, {
        expected_revision: item.revision,
        stem,
        options,
        answer: item.type === 'true_false' ? answer === 'true' : answer,
        explanation: explanation.trim() ? explanation : null,
        difficulty: item.difficulty,
        knowledge_points: points.split('、').map(value => value.trim()).filter(Boolean),
      })
      setMessage('已保存，审核状态回到待审')
      await onSaved(saved)
    } catch (cause) {
      setMessage(cause instanceof ApiError ? cause.message : '保存失败')
    } finally {
      setBusy(false)
    }
  }

  // 重新自检：按当前修订重跑结构与来源校验，结果会覆盖待自检状态。
  const recheck = async () => {
    setBusy(true); setMessage(null)
    try {
      const checked = await quiz.recheckItem(classID, item.id)
      setMessage(checked.check_state === 'pass' ? '自检通过' : '自检仍未通过')
      await onSaved(checked)
    } catch (cause) {
      setMessage(cause instanceof ApiError ? cause.message : '重新自检失败')
    } finally {
      setBusy(false)
    }
  }

  const review = async (decision: 'approve' | 'reject') => {
    setBusy(true); setMessage(null)
    try {
      const saved = await quiz.reviewItem(classID, item.id, {
        expected_revision: item.revision,
        decision,
        comment: decision === 'reject' ? '题干或答案需要调整' : null,
      })
      setMessage(decision === 'approve' ? '已批准' : '已驳回')
      await onSaved(saved)
    } catch (cause) {
      setMessage(cause instanceof ApiError ? cause.message : '审核失败')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="stack" onSubmit={save}>
      <label>题干<textarea value={stem} onChange={e => setStem(e.target.value)} rows={3} maxLength={1000} /></label>
      {item.type === 'single_choice' && options.map((option, index) => (
        <label key={option.id}>
          选项 {option.id}
          <input
            value={option.text}
            onChange={e => setOptions(options.map((entry, i) => (i === index ? { ...entry, text: e.target.value } : entry)))}
          />
        </label>
      ))}
      <label>答案
        {item.type === 'true_false' ? (
          <select value={answer} onChange={e => setAnswer(e.target.value)}>
            <option value="true">正确</option>
            <option value="false">错误</option>
          </select>
        ) : <input value={answer} onChange={e => setAnswer(e.target.value)} />}
      </label>
      <label>解析<textarea value={explanation} onChange={e => setExplanation(e.target.value)} rows={2} maxLength={2000} /></label>
      <label>知识点<input value={points} onChange={e => setPoints(e.target.value)} /></label>
      <div className="row">
        <button className="primary" type="submit" disabled={busy}>保存</button>
        <button type="button" onClick={() => void recheck()} disabled={busy}>重新自检</button>
        <button type="button" onClick={() => void review('approve')} disabled={busy}>批准</button>
        <button type="button" className="danger" onClick={() => void review('reject')} disabled={busy}>驳回</button>
      </div>
      {message && <p className="meta">{message}</p>}
    </form>
  )
}
