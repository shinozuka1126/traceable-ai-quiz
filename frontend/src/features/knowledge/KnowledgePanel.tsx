import { useEffect, useRef, useState } from 'react'
import { api, ApiError, askStream, type KnowledgeDocument, type SearchHit, type SearchResult } from '../../api/client'
import { Empty, Failure, Loading } from '../../components/States'

export function KnowledgePanel({ classID, canEdit }: { classID: string; canEdit: boolean }) {
  const [documents, setDocuments] = useState<KnowledgeDocument[] | null>(null)
  const [docsError, setDocsError] = useState<{ message: string; requestID: string } | null>(null)
  const [query, setQuery] = useState('')
  const [mode, setMode] = useState<'keyword' | 'vector' | 'hybrid'>('keyword')
  const [searching, setSearching] = useState(false)
  const [result, setResult] = useState<SearchResult | null>(null)
  const [searchError, setSearchError] = useState<{ message: string; requestID: string } | null>(null)
  const [source, setSource] = useState<{ title: string; content: string; locator: string; download_url: string } | null>(null)
  const [answer, setAnswer] = useState('')
  const [answerMode, setAnswerMode] = useState<'guided' | 'direct'>('guided')
  const [asking, setAsking] = useState(false)
  const [askError, setAskError] = useState<string | null>(null)
  const [citations, setCitations] = useState<Array<{ index: number; title: string; ordinal: number }>>([])
  const [indexing, setIndexing] = useState('')
  const requestRef = useRef(0)

  const loadDocuments = async () => {
    try {
      const data = await api.knowledgeDocuments(classID)
      setDocuments(data.documents)
      setDocsError(null)
    } catch (cause) {
      setDocuments(null)
      setDocsError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    }
  }

  useEffect(() => { void loadDocuments() }, [classID])

  const index = async (document: KnowledgeDocument) => {
    setIndexing(document.handout_id); setDocsError(null)
    try { await api.indexDocument(classID, document.handout_id); await loadDocuments() }
    catch (cause) { setDocsError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' }) }
    finally { setIndexing('') }
  }

  const search = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!query.trim()) { setSearchError({ message: '请输入检索内容', requestID: '' }); return }
    const request = ++requestRef.current
    setSearching(true); setSearchError(null)
    try {
      const data = await api.search(classID, query.trim(), mode, 5)
      if (request === requestRef.current) setResult(data)
    } catch (cause) {
      if (request === requestRef.current) {
        setResult(null)
        setSearchError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
      }
    } finally {
      if (request === requestRef.current) setSearching(false)
    }
  }

  const ask = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!query.trim()) { setAskError('请输入问题'); return }
    setAsking(true); setAskError(null); setAnswer(''); setCitations([])
    try {
      await askStream(classID, query.trim(), event => {
        if (event.type === 'delta') setAnswer(previous => previous + event.text)
        if (event.type === 'citations') setCitations(event.citations)
        if (event.type === 'error') setAskError(event.message)
        if (event.type === 'done' && event.status === 'no_ready_documents') setAskError('尚无可检索的讲义')
      }, answerMode)
    } catch (cause) {
      setAskError(cause instanceof ApiError ? cause.message : '网络不可达，请重试')
    } finally {
      setAsking(false)
    }
  }

  const openSource = async (hit: SearchHit) => {
    try {
      const data = await api.source(classID, hit.chunk_id)
      setSource({ title: data.title, content: data.content, locator: data.locator.label, download_url: data.download_url })
    } catch (cause) {
      setSearchError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    }
  }

  return (
    <div className="knowledge">
      <h3>索引状态</h3>
      {docsError && <Failure message={docsError.message} requestID={docsError.requestID} onRetry={() => void loadDocuments()} />}
      {documents === null && !docsError ? <Loading label="正在加载索引状态…" /> : documents && documents.length === 0 ? <Empty>本班尚无讲义，上传后可建立索引。</Empty> : documents && (
        <table>
          <thead><tr><th>讲义</th><th>状态</th><th>切片策略</th><th>说明</th><th>操作</th></tr></thead>
          <tbody>
            {documents.map(document => (
              <tr key={document.handout_id}>
                <td>{document.title}</td>
                <td><span className={`badge ${document.status}`}>{statusLabel(document.status)}</span></td>
                <td>{document.strategy || document.requested_strategy || '—'}</td>
                <td>{document.chunk_note || document.error_code || '—'}</td>
                <td>{canEdit && <button type="button" onClick={() => void index(document)} disabled={indexing === document.handout_id}>{indexing === document.handout_id ? '排队中…' : '建立索引'}</button>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <h3>检索与问答</h3>
      <form className="search-form" onSubmit={search}>
        <label>问题或关键词
          <input value={query} onChange={event => setQuery(event.target.value)} maxLength={1000} placeholder="例如：课程考核方式" />
        </label>
        <label>模式
          <select value={mode} onChange={event => setMode(event.target.value as typeof mode)}>
            <option value="keyword">关键字（仅 MySQL）</option>
            <option value="vector">向量（需网关）</option>
            <option value="hybrid">混合（需网关）</option>
          </select>
        </label>
        <button type="submit" disabled={searching}>{searching ? '检索中…' : '检索'}</button>
        <label>问答场景
          <select value={answerMode} onChange={event => setAnswerMode(event.target.value as typeof answerMode)}>
            <option value="guided">解题引导（默认）</option>
            <option value="direct">直答（直接给结论）</option>
          </select>
        </label>
        <button type="button" className="primary" onClick={ask} disabled={asking || !query.trim()}>{asking ? '回答中…' : '依据讲义问答'}</button>
      </form>
      {searchError && <Failure message={searchError.message} requestID={searchError.requestID} />}
      {answer && (
        <article className="answer">
          <h4>回答</h4>
          <p className="answer-text">{answer}</p>
          {citations.length > 0 && <p className="citations">依据：{citations.map(citation => `[${citation.index}] ${citation.title} 第 ${citation.ordinal} 段`).join('；')}</p>}
        </article>
      )}
      {askError && <Failure message={askError} />}
      {searching ? <Loading label="正在检索…" /> : result === null ? null : result.status !== 'ok' ? <Empty>{result.message || '资料中未找到相关内容'}</Empty> : (
        <ul className="hits">
          {result.hits.map(hit => (
            <li key={hit.chunk_id}>
              <header><strong>{hit.title}</strong><span>{hit.locator.label || `第 ${hit.ordinal} 段`}</span></header>
              <p>{hit.content.slice(0, 220)}{hit.content.length > 220 ? '…' : ''}</p>
              <button type="button" onClick={() => void openSource(hit)}>查看原文</button>
            </li>
          ))}
        </ul>
      )}
      {source && (
        <section className="source">
          <header><strong>{source.title}</strong><button type="button" onClick={() => setSource(null)}>关闭</button></header>
          <p className="meta">{source.locator}</p>
          <p className="source-text">{source.content}</p>
          <a href={source.download_url}>下载原讲义</a>
        </section>
      )}
    </div>
  )
}

function statusLabel(status: string): string {
  const labels: Record<string, string> = {
    not_indexed: '未索引', queued: '排队中', extracting: '提取中', embedding: '向量化中',
    ready: '可检索', failed: '失败', unsupported: '不支持', paused: '已暂停',
  }
  return labels[status] ?? status
}
