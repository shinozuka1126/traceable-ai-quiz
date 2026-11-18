import { useEffect, useState } from 'react'
import { api, ApiError, type Classroom, type Handout, type User } from '../../api/client'
import { Empty, Failure, Loading } from '../../components/States'
import { HandoutsPanel } from '../handouts/HandoutsPanel'
import { KnowledgePanel } from '../knowledge/KnowledgePanel'

type Detail = { classroom: Classroom; members: User[]; handouts: Handout[] }

export function ClassesPage({ user }: { user: User }) {
  const [classes, setClasses] = useState<Classroom[] | null>(null)
  const [listError, setListError] = useState<{ message: string; requestID: string } | null>(null)
  const [selected, setSelected] = useState<string | null>(null)
  const [detail, setDetail] = useState<Detail | null>(null)
  const [detailError, setDetailError] = useState<{ message: string; requestID: string } | null>(null)
  const [tab, setTab] = useState<'handouts' | 'knowledge' | 'members'>('handouts')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [inviteCode, setInviteCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState<{ message: string; requestID: string } | null>(null)

  const loadClasses = async () => {
    try {
      setClasses(await api.classes())
      setListError(null)
    } catch (cause) {
      setClasses(null)
      setListError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    }
  }

  const loadDetail = async (id: string) => {
    try {
      setDetail(await api.classDetail(id))
      setDetailError(null)
    } catch (cause) {
      setDetail(null)
      setDetailError(cause instanceof ApiError ? { message: cause.message, requestID: cause.requestID } : { message: '网络不可达，请重试', requestID: '' })
    }
  }

  useEffect(() => { void loadClasses() }, [])
  useEffect(() => { if (selected) void loadDetail(selected) }, [selected])

  const create = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!name.trim()) { setActionError({ message: '请输入班级名称', requestID: '' }); return }
    setBusy(true); setActionError(null)
    try {
      const created = await api.createClass(name.trim(), description.trim())
      setName(''); setDescription('')
      await loadClasses()
      setSelected(created.id)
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
      setSelected(joined.id)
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

  return (
    <div className="layout">
      <aside className="sidebar">
        <h2>我的班级</h2>
        {listError && <Failure message={listError.message} requestID={listError.requestID} onRetry={() => void loadClasses()} />}
        {classes === null && !listError ? <Loading label="正在加载班级…" /> : classes && classes.length === 0 ? <Empty>尚无班级。{user.role === 'teacher' ? '创建第一个班级。' : '用邀请码加入班级。'}</Empty> : classes && (
          <ul className="class-list">
            {classes.map(item => (
              <li key={item.id}>
                <button type="button" className={selected === item.id ? 'active' : ''} onClick={() => { setSelected(item.id); setTab('handouts') }}>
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
      </aside>

      <section className="content">
        {!selected ? <Empty>从左侧选择班级，查看讲义、知识库与成员。</Empty> : detailError ? <Failure message={detailError.message} requestID={detailError.requestID} onRetry={() => void loadDetail(selected)} /> : (!classroom || !detail) ? <Loading label="正在加载班级详情…" /> : (
          <>
            <header className="class-head">
              <div>
                <h1>{classroom.name}{classroom.archived && <span className="badge archived">已归档</span>}</h1>
                <p className="meta">任课教师：{classroom.teacher} · {classroom.member_count} 名成员 · {classroom.handout_count} 份讲义</p>
                {classroom.description && <p>{classroom.description}</p>}
                {isOwner && classroom.invite_code && <p className="meta">邀请码：<code>{classroom.invite_code}</code>（仅任课教师可见）</p>}
              </div>
              {isOwner && !classroom.archived && <button type="button" className="danger" onClick={archive} disabled={busy}>归档班级</button>}
            </header>
            <nav className="tabs">
              <button type="button" className={tab === 'handouts' ? 'active' : ''} onClick={() => setTab('handouts')}>讲义</button>
              <button type="button" className={tab === 'knowledge' ? 'active' : ''} onClick={() => setTab('knowledge')}>知识库</button>
              <button type="button" className={tab === 'members' ? 'active' : ''} onClick={() => setTab('members')}>成员</button>
            </nav>
            {tab === 'handouts' && <HandoutsPanel classID={classroom.id} handouts={detail.handouts} canEdit={canEdit} onChanged={async () => { await loadDetail(classroom.id); await loadClasses() }} />}
            {tab === 'knowledge' && <KnowledgePanel classID={classroom.id} canEdit={canEdit} />}
            {tab === 'members' && (detail.members.length === 0 ? <Empty>暂无学生成员。</Empty> : (
              <table>
                <thead><tr><th>姓名</th><th>账号</th><th>角色</th><th>操作</th></tr></thead>
                <tbody>
                  {detail.members.map(member => (
                    <tr key={member.id}>
                      <td>{member.name}</td>
                      <td>{member.username || '—'}</td>
                      <td>{member.role === 'student' ? '学生' : member.role === 'teacher' ? '教师' : '管理员'}</td>
                      <td>{(isOwner || member.id === user.id) && !classroom.archived && <button type="button" className="danger" onClick={() => void removeMember(member)} disabled={busy}>移除</button>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            ))}
          </>
        )}
      </section>
    </div>
  )
}
