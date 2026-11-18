import { useState } from 'react'
import { api, ApiError, type Handout } from '../../api/client'
import { Empty, Failure, Loading } from '../../components/States'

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

  return (
    <div>
      {canEdit && (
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
        <table>
          <thead><tr><th>标题</th><th>文件</th><th>大小</th><th>操作</th></tr></thead>
          <tbody>
            {handouts.map(handout => (
              <tr key={handout.id}>
                <td>{handout.title}</td>
                <td>{handout.filename}</td>
                <td>{(handout.size / 1024).toFixed(1)} KiB</td>
                <td className="actions">
                  <a href={`/api/handouts/${encodeURIComponent(handout.id)}/file`}>下载</a>
                  {canEdit && <button type="button" className="danger" onClick={() => remove(handout)} disabled={busy}>删除</button>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
