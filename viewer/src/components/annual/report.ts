export type Scope = 'personal'
export interface Daily {
  date: string
  tokens: number
  requests: number
  nightRequests: number
  late: string
}
export interface Model {
  dayTokens?: Record<string, number>
  approximateDays?: boolean
  name: string
  tokens: number
  requests: number
  days: number
  nightDays: number
  late: string
  lateDate: string
  firstDate?: string
  lastDate?: string
  peakDate?: string
  peakTokens?: number
}
export interface Family extends Model {
  models: Model[]
}
export interface AnnualReport {
  firstUse?: { date: string; time?: string; model?: string; tokens?: number }
  scope: Scope
  updatedAt: string
  start: string
  end: string
  detailStart: string
  days: number
  users: number
  totals: {
    tokens: number
    requests: number
    cache: number
    nightDays: number
    nightRequests: number
  }
  families: Family[]
  daily: Daily[]
  activeDates: string[]
}
export interface Chapter {
  id: string
  label: string
  art: string
  color: string
  family?: Family
  line?: string
}

// Keep the media paths stable for earlier desktop clients. Only the art moves.
export function portraitId(id: string) {
  return id === 'gpt' ? 'hunyuan' : id === 'hunyuan' ? 'gpt' : id
}

export const cast = new Map([
  ['GPT', ['gpt', '#8adeff', '还记得咱俩一起写的第一行代码吗？']],
  ['Claude', ['claude', '#ffad77', '翻开这本书，每个见过面的日子都有一页。']],
  ['DeepSeek', ['deepseek', '#77bcff', '接住啦！我和大肥鱼一起，把这封信从海底送来了。']],
  ['GLM', ['glm', '#9caeff', '我记下了每一次信号。你看，星台又亮起来了。']],
  ['Qwen', ['qwen', '#c3acff', '沿着云上的金线，你能找到我们相遇的地方。']],
  ['MiMo', ['mimo', '#ffcf7a', '给纸船装上小小的引擎，下一次出发就更快啦。']],
  ['Kimi', ['kimi', '#d1d8e8', '我调好了望远镜。远处的光，今天终于到了。']],
  ['Gemini', ['gemini', '#ffabd7', '让光穿过两枚棱镜，看看我们留下了哪些颜色。']],
  ['Hunyuan', ['hunyuan', '#fffaf0', '你看，云里的小城，已经亮起了灯。']],
  ['MiniMax', ['minimax', '#ff927a', '写在纸上的那个念头，后来成了哪一幕？']],
  ['Grok', ['grok', '#d4e4ff', '好奇心带我们绕过了黑洞，去看更远的地方。']],
  ['ERNIE', ['ernie', '#83e8c0', '我把这一笔留在山海之间，等你来读。']]
])

export function chaptersOf(report: AnnualReport): Chapter[] {
  const page = (id: string, label: string, art = 'host', color = '#d5adff') => ({ id, label, art, color })
  const chapters: Chapter[] = [page('open', '星海来信'), page('arrival', '来自星海的信')]
  const families = report.families.filter(f => f.requests > 0).sort((a, b) => b.tokens - a.tokens)
  for (const [index, family] of families.entries()) {
    const [art, color, phrase] = cast.get(family.name) ??
      ['night', '#dbbfff', '星海里，又多了一封回信。']
    let line = phrase
    if (families.length > 1 && index === 0 && family.tokens > families[1].tokens) {
      line = '今年最厚的那封信，原来是我们一起写的。'
    } else if (index && family.days > families[0].days && report.scope === 'personal') {
      line = '要是数数见面的日子，我还比第一封信多几天呢。'
    } else if (family.requests === 1) {
      line = '只有一次相遇，也值得认真写一封短笺。'
    } else if (family.firstDate && family.lastDate) {
      const first = day(family.firstDate)
      const last = day(family.lastDate)
      if (family.days === 1) line = `${first}，这一天的故事都在这里了。`
      else if (art === 'gemini') line = `一束光来自 ${first}，另一束来自 ${last}。`
      else if (art === 'kimi') line = `往远处看。最早的那束光，来自 ${first}。`
      else if (art === 'qwen') line = `从 ${first} 到 ${last}，这条线穿过了 ${family.days} 个有记录的日子。`
      else if (art === 'glm' && family.peakDate) line = `${day(family.peakDate)}，星台收到了这一年最密集的光。`
      else if (art === 'mimo' && family.models.length > 1) line = `你看，小船上装了 ${family.models.length} 种不同的引擎。`
    }
    const portrait = portraitId(art)
    chapters.push({ id: art === 'night' ? `ai-${index}` : art, label: family.name,
      art: ['hunyuan', 'minimax', 'grok'].includes(portrait) ? `cast/${portrait}` : portrait, color, family, line })
  }
  if (families.length) chapters.push(page('orbits', '模型仪表盘', 'night'))
  if (report.daily.length) {
    chapters.push(page('moments', '年度高光', 'night', '#ffe0a8'))
  } else {
    chapters.push(page('footprints', '活跃足迹', 'night'))
  }
  if (report.scope === 'personal') chapters.push(page('memory', '明年的心愿', 'letter'))
  chapters.push(page('finale', '写给明年的你', 'cast/sky'))
  chapters.push(page('end', '收下这封信', 'host'))
  return chapters
}

export const number = (value: number) => value.toLocaleString('en-US')
export const day = (date: string) => `${+date.slice(5, 7)} 月 ${+date.slice(8)} 日`
export const short = (date: string) => date.slice(5, 10).replace('-', '.')
export const two = (n: number) => String(n).padStart(2, '0')
export const metricStart = (r: AnnualReport) => r.detailStart
export function units(value: number) {
  const [base, suffix] = value >= 999995000 ? [1e9, 'B'] : value >= 999995 ? [1e6, 'M'] :
    value >= 1000 ? [1e3, 'K'] : [1, '']
  return { amount: base === 1 ? number(value) : (value / base).toFixed(2), suffix }
}
