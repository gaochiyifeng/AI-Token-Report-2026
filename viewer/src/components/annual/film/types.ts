import type { AnnualReport, Chapter } from '../report'
import type { Wish } from '../score'

// Freeze the active chapter and totals for the duration of the local render.
export interface FilmPage {
  report: AnnualReport
  page: Chapter
  index: number
  count: number
  greeting: string
  signature: string
  firstLight: string
  totalTokens: number
  totalRequests: number
  sourceLabel: string
  wish?: Wish
}
