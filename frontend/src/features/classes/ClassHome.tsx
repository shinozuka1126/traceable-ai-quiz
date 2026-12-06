import type { Classroom, User } from '../../api/client'
import './class-home.css'

export type ClassModule = 'handouts' | 'knowledge' | 'quiz' | 'practice' | 'members'

export function moduleCards(classroom: Classroom, student: boolean): { module: ClassModule; title: string; detail: string; icon: string }[] {
  return [
    { module: 'handouts', title: '讲义', detail: `${classroom.handout_count} 份班级资料`, icon: 'book' },
    { module: 'knowledge', title: '知识库', detail: '检索讲义，查找原文出处', icon: 'index' },
    student ? { module: 'practice', title: '做题', detail: '查看已发布的试卷与交卷记录', icon: 'paper' }
      : { module: 'quiz', title: '组卷', detail: '创建试卷，查看组卷任务', icon: 'paper' },
    { module: 'members', title: '成员', detail: `${classroom.member_count} 名班级成员`, icon: 'people' },
  ]
}

export function ClassHome({ classroom, user, onOpen }: {
  classroom: Classroom; user: User; onOpen: (module: ClassModule) => void
}) {
  const student = user.role === 'student'
  const role = student ? '同学' : user.role === 'teacher' ? '老师' : '管理员'
  const className = classroom.name.endsWith('班') ? classroom.name : classroom.name + '班'
  const cards = moduleCards(classroom, student)
  return <div className="class-home">
    <header className="home-greeting">
      <h1>欢迎{className}的<wbr /><strong>{user.name || user.username}{role}</strong><span className="greeting-wave" aria-hidden="true">👋</span></h1>
      {classroom.archived && <span className="badge archived">已归档</span>}
      {classroom.description && <p>{classroom.description}</p>}
    </header>
    <nav className="home-cards" aria-label="班级功能">
      {cards.map(card => <button type="button" className={`home-card card-${card.icon}`} key={card.module}
        aria-label={card.title} onClick={() => onOpen(card.module)}>
        <span className={`module-icon icon-${card.icon}`} aria-hidden="true"><i /><b /></span>
        <span className="card-copy"><strong>{card.title}</strong><small>{card.detail}</small></span>
        <span className="card-arrow" aria-hidden="true">↗</span>
      </button>)}
    </nav>
  </div>
}
