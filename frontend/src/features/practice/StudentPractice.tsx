import { useEffect, useMemo, useState } from 'react'
import { ApiError } from '../../api/client'
import {
  loadPracticePaper,
  listPracticePapers,
  submitPractice,
  type PracticeAnswerValue,
  type PracticeItem,
  type PracticePaper,
  type PracticePaperSummary,
  type PracticeReceipt,
} from '../../api/practice'
import { Empty, Failure, Loading } from '../../components/States'

type LoadState = 'loading' | 'ready' | 'error'

// 学生做题：列表 → 题面 → 交卷回执。只展示服务端给的字段，答案与解析不会下发。
export function StudentPractice({ classID, archived }: { classID: string; archived: boolean }) {
  const [state, setState] = useState<LoadState>('loading')
  const [error, setError] = useState('')
  const [papers, setPapers] = useState<PracticePaperSummary[]>([])
  const [paper, setPaper] = useState<PracticePaper | null>(null)
  const [answers, setAnswers] = useState<Record<number, PracticeAnswerValue>>({})
  const [busy, setBusy] = useState(false)
  const [submitError, setSubmitError] = useState('')
  const [receipt, setReceipt] = useState<PracticeReceipt | null>(null)

  const loadList = async () => {
    setState('loading')
    setError('')
    try {
      const data = await listPracticePapers(classID)
      setPapers(data.items ?? [])
      setState('ready')
    } catch (cause) {
      setError(cause instanceof ApiError ? cause.message : '读取可作答试卷失败')
      setState('error')
    }
  }

  useEffect(() => { void loadList() }, [classID])

  const openPaper = async (summary: PracticePaperSummary) => {
    setSubmitError('')
    setReceipt(null)
    setAnswers({})
    setBusy(true)
    try {
      const detail = await loadPracticePaper(classID, summary.id)
      setPaper(detail)
    } catch (cause) {
      setSubmitError(cause instanceof ApiError ? cause.message : '读取题面失败')
    } finally {
      setBusy(false)
    }
  }

  const missing = useMemo(() => {
    if (!paper) return []
    return paper.items.filter(item => answers[item.position] === undefined).map(item => item.position)
  }, [paper, answers])

  const setAnswer = (position: number, value: PracticeAnswerValue) => {
    setAnswers(previous => ({ ...previous, [position]: value }))
  }

  const submit = async () => {
    if (!paper || missing.length > 0) return
    setBusy(true)
    setSubmitError('')
    try {
      const payload = paper.items.map(item => ({ position: item.position, value: answers[item.position] }))
      const created = await submitPractice(classID, paper.id, paper.version, payload)
      setReceipt(created)
      setPapers(previous => previous.map(entry => entry.id === paper.id ? { ...entry, submitted: true } : entry))
    } catch (cause) {
      setSubmitError(cause instanceof ApiError ? cause.message : '交卷失败，请保留页面内容后重试')
    } finally {
      setBusy(false)
    }
  }

  if (state === 'loading') return <Loading label="正在加载可作答试卷…" />
  if (state === 'error') return <Failure message={error} onRetry={() => void loadList()} />

  if (paper) {
    return (
      <section className="practice" aria-label="做题">
        <header className="practice-head">
          <div>
            <h2>{paper.title}</h2>
            <p className="meta">共 {paper.items.length} 题 · 已发布版本 {paper.version} · 满分不计，仅记录完成情况</p>
          </div>
          <button type="button" onClick={() => { setPaper(null); setReceipt(null); setSubmitError('') }}>返回列表</button>
        </header>

        {receipt ? (
          <div className="practice-receipt" role="status">
            <strong>已交卷</strong>
            <p className="meta">提交时间 {new Date(receipt.submitted_at).toLocaleString()}；交卷后不能修改答案。</p>
          </div>
        ) : (
          <>
            {missing.length > 0 && <p className="meta">还有 {missing.length} 题未作答：第 {missing.join('、')} 题。</p>}
            <ol className="practice-items">
              {paper.items.map(item => (
                <li key={item.position} className="practice-item">
                  <div className="practice-stem">
                    <span className="position">第 {item.position} 题</span>
                    <span className="badge">{typeLabel(item.type)}</span>
                    <p>{item.stem}</p>
                  </div>
                  <PracticeAnswer item={item} value={answers[item.position]} onChange={value => setAnswer(item.position, value)} />
                </li>
              ))}
            </ol>
            {submitError && <Failure message={submitError} />}
            <div className="practice-actions">
              <button type="button" className="primary" onClick={() => void submit()} disabled={busy || archived || missing.length > 0}>
                {busy ? '正在交卷…' : '交卷'}
              </button>
              {archived && <span className="meta">班级已归档，不能交卷。</span>}
            </div>
          </>
        )}
      </section>
    )
  }

  return (
    <section className="practice" aria-label="做题">
      <header className="practice-head">
        <h2>已发布试卷</h2>
        <button type="button" onClick={() => void loadList()}>刷新</button>
      </header>
      {papers.length === 0 ? <Empty>老师还没有发布可作答的试卷。</Empty> : (
        <ul className="practice-list">
          {papers.map(entry => (
            <li key={entry.id}>
              <button type="button" onClick={() => void openPaper(entry)} disabled={busy}>
                <span className="practice-title">{entry.title}</span>
                <span className="meta">{entry.item_count} 题 · 版本 {entry.version}</span>
                <span className={entry.submitted ? 'badge done' : 'badge'}>{entry.submitted ? '已提交' : '未作答'}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {submitError && <Failure message={submitError} />}
    </section>
  )
}

function PracticeAnswer({ item, value, onChange }: {
  item: PracticeItem
  value: PracticeAnswerValue | undefined
  onChange: (value: PracticeAnswerValue) => void
}) {
  if (item.type === 'single_choice') {
    return (
      <div className="practice-options" role="radiogroup" aria-label={`第 ${item.position} 题选项`}>
        {item.options.map(option => (
          <label key={option.id} className={value === option.id ? 'chosen' : ''}>
            <input
              type="radio"
              name={`q-${item.position}`}
              checked={value === option.id}
              onChange={() => onChange(option.id)}
            />
            <span>{option.id}. {option.text}</span>
          </label>
        ))}
      </div>
    )
  }
  if (item.type === 'true_false') {
    return (
      <div className="practice-options" role="radiogroup" aria-label={`第 ${item.position} 题判断`}>
        {[{ label: '正确', bool: true }, { label: '错误', bool: false }].map(choice => (
          <label key={choice.label} className={value === choice.bool ? 'chosen' : ''}>
            <input
              type="radio"
              name={`q-${item.position}`}
              checked={value === choice.bool}
              onChange={() => onChange(choice.bool)}
            />
            <span>{choice.label}</span>
          </label>
        ))}
      </div>
    )
  }
  return (
    <label className="practice-blank">
      填空答案
      <input
        type="text"
        value={typeof value === 'string' ? value : ''}
        maxLength={500}
        onChange={event => onChange(event.target.value)}
        placeholder="请输入答案"
      />
    </label>
  )
}

function typeLabel(type: PracticeItem['type']): string {
  return type === 'single_choice' ? '单选' : type === 'true_false' ? '判断' : '填空'
}
