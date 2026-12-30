import { day, type AnnualReport, type Family } from './report'

function dateOK(value?: string): value is string {
  if (!value || !/^2026-\d{2}-\d{2}$/.test(value)) return false
  const date = new Date(`${value}T00:00:00Z`)
  return Number.isFinite(+date) && date.toISOString().slice(0, 10) === value
}

// Prefer measured Token days. Families can also carry request-only days, and
// the first active day of a site is not necessarily its first measured day.
export function firstToken(report: AnnualReport): string {
  const daily = new Map(report.daily.filter(d => dateOK(d.date)).map(d => [d.date, d]))
  const usage = new Map<string, Set<Family>>()
  for (const f of report.families) {
    if (!(f.tokens > 0 && f.requests > 0)) continue
    const dates = Object.entries(f.dayTokens ?? {}).filter(([d, n]) => dateOK(d) && n > 0).map(([d]) => d)
    if (dateOK(f.firstDate) && (f.dayTokens?.[f.firstDate] ?? 1) > 0) dates.push(f.firstDate)
    for (const d of dates) {
      if (daily.has(d) && !(daily.get(d)!.tokens > 0)) continue
      if (!usage.has(d)) usage.set(d, new Set())
      usage.get(d)!.add(f)
    }
  }
  const first = report.firstUse
  const dates = [...usage.keys(), ...[...daily.values()].filter(d => d.tokens > 0).map(d => d.date)]
  if (first && dateOK(first.date) && (first.tokens ?? 1) > 0 && (daily.get(first.date)?.tokens ?? 1) > 0) {
    dates.push(first.date)
  }
  const date = dates.sort()[0]
  if (!date) {
    const request = [...daily.values()].filter(d => d.requests > 0).map(d => d.date).sort()[0]
    return request ? `✦ ${day(request)}，这一年第一次相遇。` : ''
  }
  const event = first?.date === date && (first.tokens ?? 1) > 0 ? first : undefined
  const time = event?.time && /^(?:[01]\d|2[0-3]):[0-5]\d(?::[0-5]\d)?$/.test(event.time) ? ` ${event.time}` : ''
  const families = [...(usage.get(date) ?? [])]
  // The local helper identifies the first model only when the ordering is known.
  const model = event?.model?.trim()
  const known = (s?: string) => s && !/(?:^unknown$|未识别|未公开|自定义|^其他$)/i.test(s) ? s : ''
  const actor = known(model) || (families.length === 1 ? known(families[0].name) : '')
  const name = actor === 'GPT' ? 'ChatGPT' : actor
  return `✦ ${day(date)}${time}，${name ? `${name} 点亮了` : '点亮了'}这一年的第一颗 Token。`
}
