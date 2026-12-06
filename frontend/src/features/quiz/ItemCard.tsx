import { checkStateLabel, reviewStateLabel, type ItemDetail } from '../../api/quiz'

// 代码到中文的映射，避免界面直接暴露枚举值。
const codeLabels: Record<string, string> = {
  SCHEMA_INVALID: '结构不符合契约',
  OPTIONS_INVALID: '选项不合法',
  ANSWER_NOT_IN_SOURCE: '答案缺少原文支持',
  QUOTE_MISMATCH: '引用与原文不一致',
  SOURCE_INVALID: '来源已失效',
  SOURCE_OUT_OF_SCOPE: '引用超出材料范围',
  DUPLICATE: '与已有题目重复',
  LOW_QUALITY: '质量偏低',
  DIFFICULTY_MISMATCH: '难度不符',
  AMBIGUOUS: '题干或选项有歧义',
  ANSWER_UNSUPPORTED: '答案不被原文支持',
  JUDGE_INCONCLUSIVE: '语义判定无法确定',
  GATEWAY_TIMEOUT: '网关超时',
  GATEWAY_ERROR: '网关返回错误',
}

// locatorLabel 在缺少原生定位时回退到序号，保证不依赖 PDF 阅读器。
function locatorLabel(source: ItemDetail['sources'][number]): string {
  const label = source.locator?.label
  if (label && label.trim()) return label
  return `第 ${source.ordinal} 段`
}

export function ItemCard({ item, onPick, tags, targets, onReplace }: {
  item: ItemDetail; onPick?: (item: ItemDetail) => void; tags?: string[]; targets?: string[]; onReplace: (point: string) => void
}) {
  const answer = item.answer
  return (
    <article className="item-card">
      <header className="item-head">
        <span className="item-index">第 {item.position ?? '—'} 题</span>
        <span className={`badge ${item.check_state === 'pass' ? 'ready' : item.check_state === 'pending' ? 'queued' : 'failed'}`}>
          {checkStateLabel[item.check_state]}
        </span>
        <span className={`badge ${item.review_state === 'approved' ? 'ready' : item.review_state === 'rejected' ? 'failed' : ''}`}>
          {reviewStateLabel[item.review_state]}
        </span>
        <span className="meta">修订 {item.revision}</span>
        {onPick && <button type="button" className="link" onClick={() => onPick(item)}>编辑</button>}
      </header>

      {Boolean(tags?.length) && <div className="focus-tags" aria-label="命中的重点">{tags?.map(tag => <span key={tag}>{tag}</span>)}</div>}
      {Boolean(targets?.length) && <label className="replace-select">按重点换题
        <select value="" onChange={e => onReplace(e.target.value)}>
          <option value="" disabled>选择目标重点</option>
          {targets?.map(point => <option key={point} value={point}>换成 {point}</option>)}
        </select>
      </label>}
      <p className="item-stem">{item.stem}</p>

      {item.type === 'single_choice' && (
        <ul className="options">
          {item.options.map(option => (
            <li key={option.id} className={option.id === answer ? 'correct' : ''}>
              <span className="option-id">{option.id}</span>
              <span>{option.text}</span>
            </li>
          ))}
        </ul>
      )}
      {item.type === 'true_false' && <p className="answer-line">答案：{answer === true ? '正确' : '错误'}</p>}
      {item.type === 'fill_blank' && <p className="answer-line">答案：{String(answer)}</p>}

      {item.explanation && <p className="meta">解析：{item.explanation}</p>}

      {item.check && item.check.codes.length > 0 && (
        <ul className="check-codes">
          {item.check.codes.map(code => (
            <li key={code}>
              <span className="code">{code}</span>
              <span>{codeLabels[code] ?? '未归类检查项'}</span>
            </li>
          ))}
        </ul>
      )}

      <div className="sources">
        {item.sources.length === 0 && <p className="meta">该题没有来源引用。</p>}
        {item.sources.map(source => (
          <blockquote key={source.id} className={source.validity === 'valid' ? '' : 'invalid'}>
            <mark>{source.quote ?? '（未记录引用原文）'}</mark>
            <cite>
              {locatorLabel(source)} · 字符 {source.char_start}–{source.char_end}
              {source.validity !== 'valid' && ' · 来源已失效'}
            </cite>
          </blockquote>
        ))}
      </div>
    </article>
  )
}
