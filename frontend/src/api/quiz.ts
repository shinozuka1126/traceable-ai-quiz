// 组卷与评测的 API 客户端。与 client.ts 共用 request，浏览器只访问 /api。
import { request } from './client'

export type RunStatus = 'queued' | 'running' | 'succeeded' | 'partial' | 'failed' | 'cancelled'

export type RunSummary = {
  id: string
  title: string
  paper_id: string | null
  status: RunStatus
  requested_count: number
  settled_slots: number
  accepted_count: number
  rejected_attempts: number
  created_at: string
}

export type RunList = { items: RunSummary[]; next_cursor: string | null }

// RunDetail 是任务详情：冻结参数、计数、提示词/模型版本与时间线。
export type RunDetail = {
  id: string
  class_id: string
  paper_id: string | null
  mode: 'production' | 'evaluation'
  status: RunStatus
  parameters: GenerationRequest
  requested_count: number
  settled_slots: number
  accepted_count: number
  rejected_attempts: number
  prompt_version: string
  model_config_version: string
  error_code: string | null
  created_at: string
  started_at: string | null
  finished_at: string | null
}

// SourceSummary 是可选材讲义：只包含已发布且有活动代次的讲义。
export type SourceSummary = {
  handout_id: string
  title: string
  generation_id: string
  locator_types: string[]
  max_ordinal: number
  updated_at: string
}

export type SourceList = { items: SourceSummary[]; next_cursor: string | null }

export type TypeCounts = { single_choice: number; true_false: number; fill_blank: number }
export type DifficultyCounts = { easy: number; medium: number; hard: number }

export type GenerationRequest = {
  title: string
  sources: { handout_id: string; scope: { kind: 'all' | 'page' | 'char'; start?: number; end?: number } }[]
  question_count: number
  type_counts: TypeCounts
  difficulty_counts: DifficultyCounts
  focus_points?: string[]
  include_explanation?: boolean
}

export type PaperStatus = 'draft' | 'published'
export type ReviewState = 'draft' | 'approved' | 'rejected'
export type CheckState = 'pending' | 'pass' | 'fail' | 'inconclusive'

export type PaperItemRef = {
  item_id: string
  position: number
  revision: number
  type: 'single_choice' | 'true_false' | 'fill_blank'
  check_state: CheckState
  review_state: ReviewState
  source_validity: 'valid' | 'invalid'
}

export type PaperDetail = {
  focus_points?: string[]
  coverage?: { point: string; item_ids: string[]; covered: boolean }[]
  id: string
  class_id: string
  title: string
  status: PaperStatus
  version: number
  requested_count: number
  effective_validity: 'valid' | 'invalid'
  items: PaperItemRef[]
  published_at: string | null
  created_at: string
}

export type ItemSource = {
  id: string
  handout_id: string
  ordinal: number
  locator: { type: string; start: number; end: number; label?: string }
  char_start: number
  char_end: number
  quote: string | null
  validity: 'valid' | 'invalid'
}

export type ItemDetail = {
  id: string
  class_id: string
  paper_id?: string | null
  position?: number | null
  revision: number
  type: 'single_choice' | 'true_false' | 'fill_blank'
  stem: string
  options: { id: string; text: string }[]
  answer: string | boolean
  explanation: string | null
  difficulty: 'easy' | 'medium' | 'hard'
  knowledge_points: string[]
  review_state: ReviewState
  check_state: CheckState
  source_validity: 'valid' | 'invalid'
  check?: { overall: CheckState; rule_version: string; judge_version: string | null; codes: string[]; updated_at: string }
  review?: { decision: 'approve' | 'reject'; revision: number; comment: string | null; actor_id: string; created_at: string }
  sources: ItemSource[]
  updated_at: string
}

export type ReplacementPreview = {
  preview_id: string
  old: ItemDetail
  new: Pick<ItemDetail, 'stem' | 'type' | 'options' | 'answer' | 'explanation' | 'knowledge_points'>
  sources: { Quote: string; Locator?: { label?: string }; Ordinal: number; CharStart: number; CharEnd: number }[]
  expires_at: string
}

function replacementPath(classID: string, paperID: string, itemID: string) {
  return `/classes/${encodeURIComponent(classID)}/quiz/papers/${encodeURIComponent(paperID)}/items/${encodeURIComponent(itemID)}`
}

export const quiz = {
  previewReplacement: (classID: string, paperID: string, itemID: string, point: string, signal: AbortSignal) =>
    request<ReplacementPreview>(replacementPath(classID, paperID, itemID) + '/replacement-previews', {
      method: 'POST', body: JSON.stringify({ focus_point: point }), signal,
    }),
  applyReplacement: (classID: string, paperID: string, itemID: string,
    body: { preview_id: string; expected_version: number; expected_revision: number; reason: string }) =>
    request<ItemDetail>(replacementPath(classID, paperID, itemID) + '/replacement', {
      method: 'POST', body: JSON.stringify(body),
    }),
  runs: (classID: string) => request<RunList>(`/classes/${encodeURIComponent(classID)}/quiz/runs`),
  run: (classID: string, runID: string) =>
    request<RunDetail>(`/classes/${encodeURIComponent(classID)}/quiz/runs/${encodeURIComponent(runID)}`),
  cancelRun: (classID: string, runID: string) =>
    request<RunDetail>(`/classes/${encodeURIComponent(classID)}/quiz/runs/${encodeURIComponent(runID)}/cancel`, { method: 'POST' }),
  sources: (classID: string) =>
    request<SourceList>(`/classes/${encodeURIComponent(classID)}/quiz/sources`),
  regeneratePaper: (classID: string, paperID: string,
    body: { expected_version: number; reason?: string }, idempotencyKey: string) =>
    request<{ run_id: string; paper_id: string; status: RunStatus }>(
      `/classes/${encodeURIComponent(classID)}/quiz/papers/${encodeURIComponent(paperID)}/regenerate`,
      { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(body) },
    ),
  submitRun: (classID: string, body: GenerationRequest, idempotencyKey: string) =>
    request<{ run_id: string; paper_id: string; status: RunStatus }>(`/classes/${encodeURIComponent(classID)}/quiz/runs`, {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: JSON.stringify(body),
    }),
  item: (classID: string, itemID: string) =>
    request<ItemDetail>(`/classes/${encodeURIComponent(classID)}/quiz/items/${encodeURIComponent(itemID)}`),
  patchItem: (classID: string, itemID: string, body: Record<string, unknown>) =>
    request<ItemDetail>(`/classes/${encodeURIComponent(classID)}/quiz/items/${encodeURIComponent(itemID)}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  reviewItem: (classID: string, itemID: string, body: { expected_revision: number; decision: 'approve' | 'reject'; comment?: string | null }) =>
    request<ItemDetail>(`/classes/${encodeURIComponent(classID)}/quiz/items/${encodeURIComponent(itemID)}/review`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  recheckItem: (classID: string, itemID: string) =>
    request<ItemDetail>(`/classes/${encodeURIComponent(classID)}/quiz/items/${encodeURIComponent(itemID)}/recheck`, { method: 'POST' }),
  regenerateItem: (classID: string, paperID: string, itemID: string, body: { expected_version: number; expected_revision: number; reason: string }) =>
    request<ItemDetail>(
      `/classes/${encodeURIComponent(classID)}/quiz/papers/${encodeURIComponent(paperID)}/items/${encodeURIComponent(itemID)}/regenerate`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  paper: (classID: string, paperID: string) =>
    request<PaperDetail>(`/classes/${encodeURIComponent(classID)}/quiz/papers/${encodeURIComponent(paperID)}`),
  publish: (classID: string, paperID: string, body: { expected_version: number; confirm_actual_count: number }) =>
    request<PaperDetail>(`/classes/${encodeURIComponent(classID)}/quiz/papers/${encodeURIComponent(paperID)}/publish`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  exportURL: (classID: string, paperID: string, format: 'json' | 'markdown', variant: 'student' | 'teacher') =>
    `/api/classes/${encodeURIComponent(classID)}/quiz/papers/${encodeURIComponent(paperID)}/export?format=${format}&variant=${variant}`,
}

export const runStatusLabel: Record<RunStatus, string> = {
  queued: '排队中',
  running: '生成中',
  succeeded: '已完成',
  partial: '部分完成',
  failed: '失败',
  cancelled: '已取消',
}

export const checkStateLabel: Record<CheckState, string> = {
  pending: '待自检',
  pass: '自检通过',
  fail: '自检未通过',
  inconclusive: '自检待定',
}

export const reviewStateLabel: Record<ReviewState, string> = {
  draft: '待审核',
  approved: '已批准',
  rejected: '已驳回',
}
