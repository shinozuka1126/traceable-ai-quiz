import { useEffect, useRef, useState } from 'react'
import { api, ApiError, type User } from './api/client'
import { LoginPage } from './features/auth/LoginPage'
import { ClassesPage } from './features/classes/ClassesPage'
import { Failure, Loading } from './components/States'

type Session =
  | { kind: 'loading' }
  | { kind: 'anonymous' }
  | { kind: 'ready'; user: User }
  | { kind: 'error'; message: string; requestID: string }

export function App() {
  const classPicker = useRef<HTMLDialogElement>(null)
  const [session, setSession] = useState<Session>({ kind: 'loading' })
  const [health, setHealth] = useState<string>('检查中')

  const loadSession = async () => {
    try {
      setSession({ kind: 'ready', user: await api.me() })
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 401) {
        setSession({ kind: 'anonymous' })
      } else {
        setSession(cause instanceof ApiError
          ? { kind: 'error', message: cause.message, requestID: cause.requestID }
          : { kind: 'error', message: '网络不可达，请检查连接后重试', requestID: '' })
      }
    }
  }

  useEffect(() => { void loadSession() }, [])
  useEffect(() => {
    const controller = new AbortController()
    fetch('/api/health', { signal: controller.signal })
      .then(async response => {
        if (!response.ok) throw new Error(`HTTP ${response.status}`)
        const data = (await response.json()) as { status?: string; version?: string }
        setHealth(data.status === 'ok' ? `API 已连接 · ${data.version ?? ''}` : '健康响应异常')
      })
      .catch(() => { if (!controller.signal.aborted) setHealth('API 未连接') })
    return () => controller.abort()
  }, [])

  if (session.kind === 'loading') return <main className="center"><Loading label="正在检查登录状态…" /></main>
  if (session.kind === 'error') return <main className="center"><Failure message={session.message} requestID={session.requestID} onRetry={() => void loadSession()} /></main>
  if (session.kind === 'anonymous') return <LoginPage onLogin={user => setSession({ kind: 'ready', user })} />

  const logout = async () => {
    try { await api.logout() } finally { setSession({ kind: 'anonymous' }) }
  }

  return (
    <main>
      <header className="topbar">
        <div className="brand"><span className="book-mark" aria-hidden="true" />讲义 → 练习<span className="phase">基础平台</span></div>
        <div className="who">
          <button type="button" className="class-switch" aria-haspopup="dialog" onClick={() => classPicker.current?.showModal()}>我的班级 <span aria-hidden="true">⌄</span></button>
          <span>{session.user.name} · {roleLabel(session.user.role)}</span>
          <span className={`health ${health === 'API 已连接' || health.startsWith('API 已连接') ? 'ok' : 'bad'}`}>{health}</span>
          <button type="button" onClick={logout}>退出登录</button>
        </div>
      </header>
      <ClassesPage user={session.user} picker={classPicker} />
      <footer><span>徐焜 · 徐高鹏</span><span>React + TypeScript / Go / MySQL / Qdrant</span></footer>
    </main>
  )
}

function roleLabel(role: User['role']): string {
  return role === 'admin' ? '管理员' : role === 'teacher' ? '教师' : '学生'
}
