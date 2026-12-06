import { useEffect, useRef, useState } from 'react'
import { ApiError } from '../../api/client'
import { quiz, type ItemDetail, type PaperDetail, type ReplacementPreview } from '../../api/quiz'
import { Failure, Loading } from '../../components/States'

type Props = {
  classID: string
  paper: PaperDetail
  item: ItemDetail
  point: string
  onClose: () => void
  onApplied: (saved: ItemDetail) => void
}

function Question({ heading, question }: { heading: string; question: ReplacementPreview['new'] }) {
  const answer = typeof question.answer === 'boolean' ? (question.answer ? '正确' : '错误') : question.answer
  return <section>
    <h3>{heading}</h3>
    <p className="item-stem">{question.stem}</p>
    {question.type === 'single_choice' && <ul className="options">{question.options.map(option =>
      <li key={option.id} className={option.id === question.answer ? 'correct' : ''}>{option.id} · {option.text}</li>
    )}</ul>}
    <p className="answer-line">答案：{answer}</p>
    {question.explanation && <p>解析：{question.explanation}</p>}
    {!!question.knowledge_points?.length && <p className="meta">知识点：{question.knowledge_points.join('、')}</p>}
  </section>
}

export function ReplacementDialog({ classID, paper, item, point, onClose, onApplied }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [preview, setPreview] = useState<ReplacementPreview | null>(null)
  const [error, setError] = useState('')
  const [applying, setApplying] = useState(false)
  const [expired, setExpired] = useState(false)

  useEffect(() => {
    const node = dialog.current!
    node.showModal()
    const controller = new AbortController()
    quiz.previewReplacement(classID, paper.id, item.id, point, controller.signal)
      .then(result => { if (!controller.signal.aborted) setPreview(result) })
      .catch(cause => {
        if (!controller.signal.aborted) setError(cause instanceof ApiError ? cause.message : '无法取得换题预览，请检查连接后重试')
      })
    return () => { controller.abort(); node.close() }
  }, [classID, paper.id, item.id, point])

  useEffect(() => {
    if (!preview) return
    const timer = window.setTimeout(() => setExpired(true), Math.max(0, Date.parse(preview.expires_at) - Date.now()))
    return () => window.clearTimeout(timer)
  }, [preview])

  const confirm = async () => {
    if (!preview || applying || expired || error) return
    setApplying(true)
    try {
      const saved = await quiz.applyReplacement(classID, paper.id, item.id, {
        preview_id: preview.preview_id, expected_version: paper.version,
        expected_revision: preview.old.revision, reason: `按本次重点换成「${point}」`,
      })
      onApplied(saved)
    } catch (cause) {
      const message = cause instanceof ApiError ? cause.message : '未收到确认结果'
      setError(`${message}。请关闭弹层，重新打开试卷核对后再换题。`)
      setApplying(false)
    }
  }

  return <dialog ref={dialog} className="replacement-dialog" aria-labelledby="replacement-title"
    onCancel={event => { event.preventDefault(); if (!applying) onClose() }}>
    <h2 id="replacement-title">换题对比 · 第 {item.position ?? '—'} 题</h2>
    <p className="meta">目标重点：{point}</p>
    {!preview && !error && <Loading label="正在生成并校验候选题…" />}
    {preview && <div className="compare-grid">
      <Question heading="旧题" question={preview.old} />
      <Question heading="新题" question={preview.new} />
      <section className="sources"><h3>引用原文</h3>
        {preview.sources.map((source, i) => <blockquote key={i}>
          <p>{source.Quote}</p>
          <cite>{source.Locator?.label || `第 ${source.Ordinal} 段`} · 字符 {source.CharStart}–{source.CharEnd}</cite>
        </blockquote>)}
      </section>
    </div>}
    {error && <Failure message={error} />}
    {expired && <Failure message="预览已过期，请关闭后重新选择目标重点。" />}
    <div className="dialog-actions">
      <button type="button" onClick={onClose} disabled={applying}>{error || expired ? '关闭' : '放弃'}</button>
      <button type="button" className="primary" onClick={() => void confirm()} disabled={!preview || applying || expired || !!error}>
        {applying ? '正在替换…' : '确认替换'}
      </button>
    </div>
  </dialog>
}
