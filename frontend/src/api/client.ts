// 基础平台 API 客户端。浏览器只访问本站 /api；会话 Cookie 由浏览器自动携带。
export type Role = 'admin' | 'teacher' | 'student'

export type User = { id: string; username: string; name: string; role: Role }

export type Classroom = {
  id: string
  name: string
  description: string
  owner_id: string
  teacher: string
  invite_code?: string
  archived: boolean
  created_at: string
  member_count: number
  handout_count: number
}

export type Handout = {
  id: string
  class_id: string
  title: string
  filename: string
  size: number
  mime: string
  uploaded_at: string
}

export type KnowledgeDocument = {
  handout_id: string
  title: string
  filename: string
  status: string
  error_code: string
  has_ready_index: boolean
  strategy?: string
  requested_strategy?: string
  chunk_note?: string
  updated_at?: string
}

export type SearchHit = {
  chunk_id: string
  handout_id: string
  title: string
  filename: string
  content: string
  content_version: string
  locator: { type: string; start: number; end: number; label: string; converted?: boolean }
  ordinal: number
  char_start: number
  char_end: number
  similarity?: number
}

export type SearchResult = {
  status: 'ok' | 'no_ready_documents' | 'no_matches'
  mode: 'keyword' | 'vector' | 'hybrid'
  hits: SearchHit[]
  message?: string
  ready_documents?: number
  total_documents?: number
  partial?: boolean
}

export class ApiError extends Error {
  status: number
  code: string
  requestID: string
  constructor(status: number, code: string, message: string, requestID = '') {
    super(message)
    this.status = status
    this.code = code
    this.requestID = requestID
  }
}

type ErrorBody = { error?: string; code?: string; message?: string; request_id?: string }

export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !(init.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  const response = await fetch(`/api${path}`, { credentials: 'include', ...init, headers })
  if (!response.ok) {
    let body: ErrorBody = {}
    try { body = (await response.json()) as ErrorBody } catch { /* 非 JSON 错误按状态处理 */ }
    throw new ApiError(response.status, body.code ?? '', body.error ?? body.message ?? `请求失败（HTTP ${response.status}）`, body.request_id ?? '')
  }
  if (response.status === 204) return undefined as T
  const text = await response.text()
  return (text ? JSON.parse(text) : undefined) as T
}

export const api = {
  me: () => request<User>('/auth/me'),
  login: (username: string, password: string) =>
    request<User>('/auth/login', { method: 'POST', body: JSON.stringify({ username, password }) }),
  register: (username: string, name: string, password: string) =>
    request<User>('/auth/register', { method: 'POST', body: JSON.stringify({ username, name, password }) }),
  logout: () => request<{ ok: boolean }>('/auth/logout', { method: 'POST' }),
  classes: () => request<Classroom[]>('/classes'),
  createClass: (name: string, description: string) =>
    request<Classroom>('/classes', { method: 'POST', body: JSON.stringify({ name, description }) }),
  joinClass: (code: string) => request<{ id: string }>('/classes/join', { method: 'POST', body: JSON.stringify({ code }) }),
  classDetail: (id: string) =>
    request<{ classroom: Classroom; members: User[]; handouts: Handout[] }>(`/classes/${encodeURIComponent(id)}`),
  archiveClass: (id: string) => request<Classroom>(`/classes/${encodeURIComponent(id)}/archive`, { method: 'POST' }),
  removeMember: (id: string, userID: string) =>
    request<{ ok: boolean }>(`/classes/${encodeURIComponent(id)}/members/${encodeURIComponent(userID)}`, { method: 'DELETE' }),
  uploadHandout: (classID: string, file: File, title: string) => {
    const form = new FormData()
    form.append('file', file)
    if (title.trim()) form.append('title', title.trim())
    return request<{ id: string }>(`/classes/${encodeURIComponent(classID)}/handouts`, { method: 'POST', body: form })
  },
  deleteHandout: (id: string) => request<{ ok: boolean }>(`/handouts/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  knowledgeDocuments: (classID: string) =>
    request<{ documents: KnowledgeDocument[] }>(`/classes/${encodeURIComponent(classID)}/knowledge/documents`),
  indexDocument: (classID: string, handoutID: string) =>
    request<{ queued: boolean }>(`/classes/${encodeURIComponent(classID)}/knowledge/documents/${encodeURIComponent(handoutID)}/index`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),
  search: (classID: string, query: string, mode: 'keyword' | 'vector' | 'hybrid', topK: number) =>
    request<SearchResult>(`/classes/${encodeURIComponent(classID)}/knowledge/search`, {
      method: 'POST',
      body: JSON.stringify({ query, mode, top_k: topK }),
    }),
  source: (classID: string, chunkID: string) =>
    request<{ title: string; content: string; locator: { label: string }; download_url: string }>(
      `/classes/${encodeURIComponent(classID)}/knowledge/chunks/${encodeURIComponent(chunkID)}/source`,
    ),
}

export type Citation = { index: number; title: string; ordinal: number }

export type AskEvent =
  | { type: 'delta'; text: string }
  | { type: 'citations'; citations: Citation[] }
  | { type: 'done'; status: string }
  | { type: 'error'; message: string }

// ask 读取真实 SSE：先按行解析 event/data，再按空行分派事件。
export async function askStream(classID: string, query: string, onEvent: (event: AskEvent) => void, mode: 'guided' | 'direct' = 'guided'): Promise<void> {
  const response = await fetch(`/api/classes/${encodeURIComponent(classID)}/knowledge/ask`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ query, app: 'qa', mode }),
  })
  if (!response.ok) {
    let body: ErrorBody = {}
    try { body = (await response.json()) as ErrorBody } catch { /* ignore */ }
    throw new ApiError(response.status, body.code ?? '', body.error ?? `问答失败（HTTP ${response.status}）`, body.request_id ?? '')
  }
  if (!response.body) throw new ApiError(502, 'NO_STREAM', '浏览器未收到流式响应')
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    let boundary = buffer.indexOf('\n\n')
    while (boundary >= 0) {
      const block = buffer.slice(0, boundary)
      buffer = buffer.slice(boundary + 2)
      let event = 'message'
      let data = ''
      for (const line of block.split('\n')) {
        if (line.startsWith('event:')) event = line.slice(6).trim()
        if (line.startsWith('data:')) data += line.slice(5).trim()
      }
      if (data) {
        try {
          const payload = JSON.parse(data) as Record<string, unknown>
          if (event === 'delta' && typeof payload.text === 'string') onEvent({ type: 'delta', text: payload.text })
          if (event === 'citations' && Array.isArray(payload.citations)) onEvent({ type: 'citations', citations: payload.citations as Citation[] })
          if (event === 'done' && typeof payload.status === 'string') onEvent({ type: 'done', status: payload.status })
          if (event === 'error') onEvent({ type: 'error', message: String(payload.error ?? '回答中断') })
        } catch { /* 心跳或非 JSON 注释忽略 */ }
      }
      boundary = buffer.indexOf('\n\n')
    }
  }
}
