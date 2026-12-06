import { useEffect, useRef, useState } from 'react'
import { api, ApiError, type Handout } from '../../api/client'
import { Empty, Failure, Loading } from '../../components/States'
import { HandoutReader, readerKind } from './HandoutReader'

// 讲义列表：可读格式的标题是入口，Office 只提供下载；教师上传默认收起。
export function HandoutsPanel({ classID, handouts, canEdit, onChanged }: {
  classID: string
  handouts: Handout[] | null
  canEdit: boolean
  onChanged: () => Promise<void>
}) {
  const [title, setTitle] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ message: string; requestID: string } | null>(null)
  const [showUpload, setShowUpload] = useState(false)
  const [reading, setReading] = useState<Handout | null>(null)
  const scrollRef = useRef(0)
  const triggerRef = useRef<string>('')
  const pendingRestore = useRef(false)

  const upload = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!file) { setError({ message: '请选择文件', requestID: '' }); return }
    setBusy(true); setError(null)
    try {
      await api.uploadHandout(classID, file, title)
      setFile(null); setTitle('')
      const input = document.getElementById('handout-file') as HTMLInputElement | null
      if (input) input.value = ''
      await onChanged()
    } catch (cause) {
      setError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    } finally {
      setBusy(false)
    }
  }

  const remove = async (handout: Handout) => {
    if (!window.confirm(`确认删除讲义「${handout.title}」？`)) return
    setBusy(true); setError(null)
    try { await api.deleteHandout(handout.id); await onChanged() }
    catch (cause) { setError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' }) }
    finally { setBusy(false) }
  }

  const open = (handout: Handout) => {
    scrollRef.current = window.scrollY
    triggerRef.current = `handout-title-${handout.id}`
    window.history.pushState({ handoutReader: handout.id }, '')
    setReading(handout)
  }

  const close = () => {
    pendingRestore.current = true
    setReading(null)
    window.history.back()
  }

  // 浏览器后退：只负责关闭，焦点恢复统一放到列表重新渲染之后。
  useEffect(() => {
    const onPop = () => {
      pendingRestore.current = true
      setReading(null)
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  // 列表重新渲染后再恢复滚动与焦点，避免在旧 DOM 上聚焦。
  useEffect(() => {
    if (reading !== null || !pendingRestore.current) return
    pendingRestore.current = false
    const frame = window.requestAnimationFrame(() => {
      window.scrollTo({ top: scrollRef.current })
      const target = document.getElementById(triggerRef.current)
        ?? document.getElementById('handouts-heading')
      target?.focus({ preventScroll: true })
    })
    return () => window.cancelAnimationFrame(frame)
  }, [reading])

  if (reading) {
    // 原讲义可能已被删除：仍交给阅读视图处理 404 并返回。
    return <HandoutReader handout={reading} onBack={close} />
  }

  return (
    <div>
      <div className="handouts-head">
        <h2 id="handouts-heading" tabIndex={-1}>文件列表</h2>
        {canEdit && (
          <button type="button" onClick={() => setShowUpload(value => !value)} disabled={busy}>
            {showUpload ? '收起上传' : '上传讲义'}
          </button>
        )}
      </div>
      {canEdit && showUpload && (
        <form className="inline-form" onSubmit={upload}>
          <label>讲义文件
            <input id="handout-file" type="file" accept=".pdf,.doc,.docx,.ppt,.pptx,.txt,.md" onChange={event => setFile(event.target.files?.[0] ?? null)} />
          </label>
          <label>标题（可选）
            <input value={title} maxLength={120} onChange={event => setTitle(event.target.value)} />
          </label>
          <button className="primary" type="submit" disabled={busy}>{busy ? '上传中…' : '上传讲义'}</button>
        </form>
      )}
      {error && <Failure message={error.message} requestID={error.requestID} />}
      {handouts === null ? <Loading label="正在加载讲义…" /> : handouts.length === 0 ? <Empty>本班尚无讲义，{canEdit ? '请先上传 PDF、Word、PowerPoint、TXT 或 MD 文件。' : '等待教师上传。'}</Empty> : (
        <table className="handout-files">
          <thead><tr><th>标题</th><th>大小</th><th>操作</th></tr></thead>
          <tbody>
            {handouts.map(handout => {
              const readable = readerKind(handout) !== null
              return (
                <tr key={handout.id}>
                  <td><div className="file-line"><span className="file-mark" aria-hidden="true">{handout.filename.split('.').pop()?.toUpperCase()}</span><div>
                    {readable ? (
                      <button
                        type="button"
                        id={`handout-title-${handout.id}`}
                        className="link handout-open"
                        onClick={() => open(handout)}
                      >
                        {handout.title}
                      </button>
                    ) : (
                      <span>{handout.title}</span>
                    )}
                    <small className="file-name">{handout.filename}</small></div></div>
                  </td>
                  <td>{(handout.size / 1024).toFixed(1)} KiB</td>
                  <td className="actions">
                    <a href={`/api/handouts/${encodeURIComponent(handout.id)}/file`}>下载原文件</a>
                    {canEdit && <button type="button" className="danger" onClick={() => remove(handout)} disabled={busy}>删除</button>}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
    </div>
  )
}
