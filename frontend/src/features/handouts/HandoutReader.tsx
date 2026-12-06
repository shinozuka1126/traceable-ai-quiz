import { useEffect, useRef, useState } from 'react'
import { Empty, Failure, Loading } from '../../components/States'
import type { Handout } from '../../api/client'

export type ReaderKind = 'pdf' | 'text' | null

// 判断讲义是否可在站内阅读：PDF 用内嵌，TXT/MD 用安全文本。
export function readerKind(handout: Handout): ReaderKind {
  if (handout.mime === 'application/pdf') return 'pdf'
  const name = handout.filename.toLowerCase()
  if (handout.mime.startsWith('text/') || name.endsWith('.txt') || name.endsWith('.md')) return 'text'
  return null
}

export function fileURL(handoutID: string, preview: boolean): string {
  const base = `/api/handouts/${encodeURIComponent(handoutID)}/file`
  return preview ? `${base}?preview=1` : base
}

type LoadState = 'loading' | 'ready' | 'empty' | 'error'

// 读取失败的类型：决定是否给重试入口。
type LoadFailure = {
  message: string
  requestID: string
  status: number // 0 表示网络异常
  retryable: boolean
}

const RETRYABLE_STATUS = new Set([0, 502, 503, 504])

async function describeFailure(response: Response): Promise<LoadFailure> {
  const status = response.status
  const body = await response.json().catch(() => null) as { error?: string; message?: string; request_id?: string } | null
  const requestID = body?.request_id ?? response.headers.get('X-Request-ID') ?? ''
  const fallback = status === 403 ? '没有权限阅读这份讲义'
    : status === 404 ? '讲义不存在或已被删除'
      : status === 401 ? '登录已失效，请重新登录'
        : `读取失败（HTTP ${status}）`
  return {
    message: body?.error ?? body?.message ?? fallback,
    requestID,
    status,
    retryable: RETRYABLE_STATUS.has(status),
  }
}

// 站内阅读视图：占用班级内容区，页头提供返回与下载。
export function HandoutReader({ handout, onBack }: { handout: Handout; onBack: () => void }) {
  const kind = readerKind(handout)
  const [state, setState] = useState<LoadState>('loading')
  const [text, setText] = useState('')
  const [failure, setFailure] = useState<LoadFailure | null>(null)
  const [attempt, setAttempt] = useState(0)
  const controllerRef = useRef<AbortController | null>(null)

  useEffect(() => {
    if (kind === null) { setState('ready'); return }
    // 切换讲义或卸载时终止上一次读取，避免旧正文串页。
    controllerRef.current?.abort()
    const controller = new AbortController()
    controllerRef.current = controller
    setState('loading')
    setText('')
    setFailure(null)

    const load = async () => {
      try {
        if (kind === 'pdf') {
          // PDF 交给浏览器内嵌渲染；先用一小段 Range 探测授权与依赖状态，
          // 这样 403/404/503 能被页面感知，而不是默默显示一个空白框。
          const response = await fetch(fileURL(handout.id, true), {
            credentials: 'include',
            headers: { Range: 'bytes=0-0' },
            signal: controller.signal,
          })
          if (controller.signal.aborted) return
          if (!response.ok && response.status !== 206) {
            setFailure(await describeFailure(response))
            setState('error')
            return
          }
          // 读掉探测响应，释放连接。
          await response.arrayBuffer().catch(() => null)
          if (controller.signal.aborted) return
          setState('ready')
          return
        }

        const response = await fetch(fileURL(handout.id, false), { credentials: 'include', signal: controller.signal })
        if (!response.ok) {
          setFailure(await describeFailure(response))
          setState('error')
          return
        }
        const content = await response.text()
        if (controller.signal.aborted) return
        if (content.trim() === '') { setState('empty'); return }
        setText(content)
        setState('ready')
      } catch (cause) {
        if (controller.signal.aborted) return
        const aborted = cause instanceof DOMException && cause.name === 'AbortError'
        if (aborted) return
        setFailure({
          message: '网络不可达，请检查连接后重试',
          requestID: '',
          status: 0,
          retryable: true,
        })
        setState('error')
      }
    }
    void load()
    return () => controller.abort()
  }, [handout.id, kind, attempt])

  return (
    <section className="reader" aria-label="讲义阅读">
      <header className="reader-head">
        <button type="button" className="link" onClick={onBack}>← 返回讲义</button>
        <div className="reader-title">
          <h2>{handout.title}</h2>
          <p className="meta">{handout.filename} · {(handout.size / 1024).toFixed(1)} KiB</p>
        </div>
        <a className="button-link" href={fileURL(handout.id, false)}>下载原文件</a>
      </header>

      {state === 'loading' && <Loading label="正在读取讲义…" />}
      {state === 'empty' && <Empty>这份讲义没有可显示的正文。</Empty>}
      {state === 'error' && (
        <Failure
          message={failure?.message ?? '读取失败'}
          requestID={failure?.requestID}
          onRetry={failure?.retryable ? () => setAttempt(value => value + 1) : undefined}
        />
      )}
      {state === 'ready' && kind === 'text' && (
        <div className="reader-body">
          <pre className="reader-text">{text}</pre>
        </div>
      )}
      {state === 'ready' && kind === 'pdf' && (
        <div className="reader-body">
          <iframe className="reader-pdf" src={fileURL(handout.id, true)} title={`${handout.title}（PDF）`} />
          <p className="meta">若浏览器不支持内嵌 PDF，可使用右上角「下载原文件」。</p>
        </div>
      )}
      {state === 'ready' && kind === null && (
        <Empty>该格式暂不支持站内阅读，请使用「下载原文件」。</Empty>
      )}
    </section>
  )
}
