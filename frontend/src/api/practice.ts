import { request } from './client'

// 学生做题：已发布题卷列表、题面与交卷。
export interface PracticePaperSummary {
  id: string
  title: string
  version: number
  requested_count: number
  item_count: number
  submitted: boolean
  published_at?: string | null
}

export interface PracticeOption {
  id: string
  text: string
}

export interface PracticeItem {
  position: number
  type: 'single_choice' | 'true_false' | 'fill_blank'
  stem: string
  options: PracticeOption[]
}

export interface PracticePaper {
  id: string
  title: string
  version: number
  requested_count: number
  published_at?: string | null
  items: PracticeItem[]
}

export type PracticeAnswerValue = string | boolean

export interface PracticeReceipt {
  paper_id: string
  paper_version: number
  status: 'submitted'
  submitted_at: string
}

export async function listPracticePapers(classID: string): Promise<{ items: PracticePaperSummary[] }> {
  return request(`/classes/${classID}/practice/papers`)
}

export async function loadPracticePaper(classID: string, paperID: string): Promise<PracticePaper> {
  return request(`/classes/${classID}/practice/papers/${paperID}`)
}

export async function submitPractice(
  classID: string,
  paperID: string,
  paperVersion: number,
  answers: { position: number; value: PracticeAnswerValue }[],
): Promise<PracticeReceipt> {
  return request(`/classes/${classID}/practice/papers/${paperID}/my-submission`, {
    method: 'PUT',
    body: JSON.stringify({ paper_version: paperVersion, answers }),
  })
}
