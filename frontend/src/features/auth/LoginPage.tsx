import { useState } from 'react'
import { api, ApiError, type User } from '../../api/client'
import { Failure } from '../../components/States'

export function LoginPage({ onLogin }: { onLogin: (user: User) => void }) {
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [username, setUsername] = useState('')
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<{ message: string; requestID: string } | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!/^[a-z0-9_]{3,32}$/.test(username.trim().toLowerCase())) {
      setError({ message: '账号须为 3–32 位小写字母、数字或下划线', requestID: '' })
      return
    }
    if (password.length < 8) {
      setError({ message: '密码至少 8 个字节', requestID: '' })
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      const user = mode === 'login'
        ? await api.login(username.trim(), password)
        : await api.register(username.trim(), name.trim(), password)
      onLogin(user)
    } catch (cause) {
      setError(cause instanceof ApiError
        ? { message: cause.message, requestID: cause.requestID }
        : { message: '网络不可达，请检查连接后重试', requestID: '' })
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="auth-shell">
      <div className="auth-spread">
        <aside className="auth-cover" aria-label="平台介绍">
          <div className="cover-brand"><span className="book-mark" aria-hidden="true" />讲义 → 练习</div>
          <div className="folio" aria-hidden="true">
            <div className="sheet back-sheet" />
            <div className="sheet front-sheet">
              <span className="sheet-caption">讲义原文</span>
              <i className="ink-line" /><i className="ink-line highlight" /><i className="ink-line" />
              <span className="margin-note">引用</span>
            </div>
          </div>
          <div className="cover-caption"><h2>从讲义到练习</h2><p>基于班级讲义生成练习，逐题核对原文出处。</p></div>
        </aside>
        <section className="auth-card" aria-labelledby="auth-title">
          <h1 id="auth-title">{mode === 'login' ? '登录基础平台' : '注册学生账号'}</h1>
          <p className="intro">{mode === 'login' ? '使用已有账号进入班级工作区。' : '注册后，可使用教师提供的邀请码加入班级。'}</p>
          <div className="tabs">
            <button type="button" aria-pressed={mode === 'login'} className={mode === 'login' ? 'active' : ''} onClick={() => { setMode('login'); setError(null) }}>登录</button>
            <button type="button" aria-pressed={mode === 'register'} className={mode === 'register' ? 'active' : ''} onClick={() => { setMode('register'); setError(null) }}>学生注册</button>
          </div>
          <form onSubmit={submit} noValidate>
            <label>账号
              <input value={username} onChange={event => setUsername(event.target.value)} autoComplete="username" maxLength={32} required />
            </label>
            {mode === 'register' && (
              <label>姓名
                <input value={name} onChange={event => setName(event.target.value)} autoComplete="name" maxLength={40} required />
              </label>
            )}
            <label>密码
              <input type="password" value={password} onChange={event => setPassword(event.target.value)} autoComplete={mode === 'login' ? 'current-password' : 'new-password'} minLength={8} maxLength={72} required />
            </label>
            {error && <Failure message={error.message} requestID={error.requestID} />}
            <button className="primary" type="submit" disabled={submitting}>{submitting ? '提交中…' : mode === 'login' ? '登录' : '注册并登录'}</button>
          </form>
          <p className="account-note">教师与管理员请使用平台分配的账号。</p>
        </section>
      </div>
    </main>
  )
}
