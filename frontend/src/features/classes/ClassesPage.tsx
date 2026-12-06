import { useEffect, useRef, useState, type RefObject } from 'react'
import { api, ApiError, type Classroom, type Handout, type User } from '../../api/client'
import { Empty, Failure, Loading } from '../../components/States'
import { HandoutsPanel } from '../handouts/HandoutsPanel'
import { KnowledgePanel } from '../knowledge/KnowledgePanel'
import { QuizWorkbench } from '../quiz/QuizWorkbench'
import './module-pages.css'
import { moduleCards, ClassHome, type ClassModule } from './ClassHome'
import { StudentPractice } from '../practice/StudentPractice'

type Detail = { classroom: Classroom; members: User[]; handouts: Handout[] }

export function ClassesPage({ user, picker }: { user: User; picker: RefObject<HTMLDialogElement | null> }) {
  const [classes, setClasses] = useState<Classroom[] | null>(null)
  const [listError, setListError] = useState<{ message: string; requestID: string } | null>(null)
  const [selected, setSelected] = useState<string | null>(null)
  const [detail, setDetail] = useState<Detail | null>(null)
  const [detailError, setDetailError] = useState<{ message: string; requestID: string } | null>(null)
  const [tab, setTab] = useState<ClassModule | 'home'>('home')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [inviteCode, setInviteCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState<{ message: string; requestID: string } | null>(null)

  const detailRequest = useRef(0)
  const loadClasses = async () => {
    try {
      const list = await api.classes()
      setClasses(list)
      setSelected(current => list.find(entry => entry.id === current)?.id ?? list[0]?.id ?? null)
      setListError(null)
    } catch (cause) {
      setClasses(null)
      setListError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    }
  }

  const loadDetail = async (id: string) => {
    const request = ++detailRequest.current
    try {
      const result = await api.classDetail(id)
      if (request !== detailRequest.current) return
      setDetail(result)
      setDetailError(null)
    } catch (cause) {
      if (request !== detailRequest.current) return
      setDetail(null)
      setDetailError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    }
  }

  useEffect(() => { void loadClasses() }, [])
  useEffect(() => { if (selected) void loadDetail(selected) }, [selected])

  const chooseClass = (id: string) => {
    setActionError(null)
    setDetailError(null)
    if (id === selected) void loadDetail(id)
    else { detailRequest.current++; setDetail(null); setSelected(id) }
    setTab('home')
    picker.current?.close()
  }

  const create = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!name.trim()) { setActionError({ message: '请输入班级名称', requestID: '' }); return }
    setBusy(true); setActionError(null)
    try {
      const created = await api.createClass(name.trim(), description.trim())
      setName(''); setDescription('')
      await loadClasses()
      chooseClass(created.id)
    } catch (cause) {
      setActionError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    } finally { setBusy(false) }
  }

  const join = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!inviteCode.trim()) { setActionError({ message: '请输入邀请码', requestID: '' }); return }
    setBusy(true); setActionError(null)
    try {
      const joined = await api.joinClass(inviteCode.trim())
      setInviteCode('')
      await loadClasses()
      chooseClass(joined.id)
    } catch (cause) {
      setActionError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    } finally { setBusy(false) }
  }

  const archive = async () => {
    if (!selected || !window.confirm('确认归档该班级？归档后不能上传或修改。')) return
    setBusy(true); setActionError(null)
    try { await api.archiveClass(selected); await loadClasses(); await loadDetail(selected) }
    catch (cause) { setActionError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' }) }
    finally { setBusy(false) }
  }

  const removeMember = async (member: User) => {
    if (!selected || !window.confirm(`确认移除成员「${member.name}」？`)) return
    setBusy(true); setActionError(null)
    try { await api.removeMember(selected, member.id); await loadDetail(selected) }
    catch (cause) { setActionError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' }) }
    finally { setBusy(false) }
  }

  const classroom = detail?.classroom ?? null
  const isOwner = classroom?.owner_id === user.id
  const canEdit = Boolean(isOwner && classroom && !classroom.archived)

  const destinations = classroom ? moduleCards(classroom, user.role === 'student') : []
  const current = destinations.find(entry => entry.module === tab)

  return (
    <div className="class-workspace">
      <dialog ref={picker} className="class-picker sidebar" aria-labelledby="class-picker-title">
        <header><h2 id="class-picker-title">我的班级</h2><button type="button" onClick={() => picker.current?.close()}>关闭</button></header>
        {listError && <Failure message={listError.message} requestID={listError.requestID} onRetry={() => void loadClasses()} />}
        {classes === null && !listError ? <Loading label="正在加载班级…" /> : classes && classes.length === 0 ? <Empty>尚无班级。{user.role === 'teacher' ? '创建第一个班级。' : '用邀请码加入班级。'}</Empty> : classes && (
          <ul className="class-list">
            {classes.map(item => (
              <li key={item.id}>
                <button type="button" className={selected === item.id ? 'active' : ''} onClick={() => chooseClass(item.id)}>
                  <strong>{item.name}</strong>
                  <span>{item.archived ? '已归档 · ' : ''}{item.member_count} 人 · {item.handout_count} 份讲义</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        {user.role === 'teacher' && (
          <form className="stack" onSubmit={create}>
            <h3>新建班级</h3>
            <input value={name} onChange={event => setName(event.target.value)} placeholder="班级名称" maxLength={80} />
            <textarea value={description} onChange={event => setDescription(event.target.value)} placeholder="描述（可选）" maxLength={1000} rows={2} />
            <button className="primary" type="submit" disabled={busy}>创建</button>
          </form>
        )}
        {user.role === 'student' && (
          <form className="stack" onSubmit={join}>
            <h3>加入班级</h3>
            <input value={inviteCode} onChange={event => setInviteCode(event.target.value)} placeholder="邀请码" maxLength={32} />
            <button className="primary" type="submit" disabled={busy}>加入</button>
          </form>
        )}
        {actionError && <Failure message={actionError.message} requestID={actionError.requestID} />}
      </dialog>

      <section className={tab === 'home' && classroom && !detailError ? 'content home-surface' : current && !detailError ? 'content module-surface' : 'content'}>
        {actionError && !picker.current?.open && <Failure message={actionError.message} requestID={actionError.requestID} />}
        {!selected && listError ? <Failure message={listError.message} requestID={listError.requestID} onRetry={() => void loadClasses()} /> :
          !selected && classes === null ? <Loading label="正在加载班级…" /> :
          !selected ? <Empty>尚无班级。<button type="button" onClick={() => picker.current?.showModal()}>打开我的班级</button></Empty> : detailError ? <Failure message={detailError.message} requestID={detailError.requestID} onRetry={() => void loadDetail(selected)} /> : (!classroom || !detail) ? <Loading label="正在加载班级详情…" /> : tab === 'home' ? <ClassHome classroom={classroom} user={user} onOpen={setTab} /> : (
          <>
            <div className={`module-page tone-${current?.icon}`}>
              <div className="module-path">
                <button type="button" className="link" onClick={() => setTab('home')}>← 班级首页</button>
                <span aria-hidden="true">/</span><span>{classroom.name}</span>
                {classroom.archived && <span className="badge archived">已归档</span>}
              </div>
              <header className="module-banner">
                <div><h1>{current?.title}</h1><p>{current?.detail}</p></div>
                <span aria-hidden="true" className="module-emblem">
                  <span className={`module-icon icon-${current?.icon}`}><i /><b /></span>
                </span>
              </header>
              <nav className="tabs module-tabs" aria-label="班级导航">
                {destinations.map(entry => <button type="button" key={entry.module}
                  aria-current={tab === entry.module ? 'page' : undefined}
                  className={tab === entry.module ? 'active' : ''} onClick={() => setTab(entry.module)}>{entry.title}</button>)}
              </nav>
              <div className="module-body">
            {tab === 'handouts' && <HandoutsPanel classID={classroom.id} handouts={detail.handouts} canEdit={canEdit} onChanged={async () => { await loadDetail(classroom.id); await loadClasses() }} />}
            {tab === 'knowledge' && <KnowledgePanel classID={classroom.id} canEdit={canEdit} />}
            {tab === 'quiz' && user.role !== 'student' && <QuizWorkbench key={classroom.id} classID={classroom.id} handouts={detail.handouts} canEdit={canEdit} />}
            {tab === 'practice' && <StudentPractice key={classroom.id} classID={classroom.id} archived={classroom.archived} />}
            {tab === 'members' && <section className="member-panel">
              <header className="member-head"><div><h2>班级名册</h2>
                <p className="meta">任课教师：{classroom.teacher}</p></div>
                {isOwner && !classroom.archived && <button type="button" className="danger" onClick={archive} disabled={busy}>归档班级</button>}
              </header>
              {isOwner && classroom.invite_code && <p className="invite-line">邀请码：<code>{classroom.invite_code}</code> <small>仅任课教师可见</small></p>}
              {detail.members.length === 0 ? <Empty>暂无学生成员。</Empty> : (
              <ul className="roster-grid" aria-label="班级成员">
                {detail.members.map(member => (
                  <li key={member.id}>
                    <div className="roster-identity">
                      <span className="roster-avatar" aria-hidden="true">{Array.from(member.name || member.username || '·')[0]}</span>
                      <div className="entry-copy"><strong>{member.name}</strong>
                        {member.username && <small>账号 · {member.username}</small>}
                      </div>
                    </div>
                    <div className="roster-footer">
                      <span className="roster-role">{member.role === 'student' ? '学生' : member.role === 'teacher' ? '教师' : '管理员'}</span>
                      {(isOwner || member.id === user.id) && !classroom.archived &&
                        <button type="button" className="roster-remove" onClick={() => void removeMember(member)} disabled={busy}>移除</button>}
                    </div>
                  </li>
                ))}
              </ul>
            )}</section>}
              </div>
            </div>
          </>
        )}
      </section>
    </div>
  )
}
