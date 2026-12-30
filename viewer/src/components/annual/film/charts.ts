import { cast, day, metricStart, number, short, two, units, type AnnualReport, type Daily } from '../report'
import lines from '../lines.json'
import solos from '../solos.json'

type Ctx = CanvasRenderingContext2D
type Slice = { name: string; tokens: number; color: string }
const gold = '#ffe2ab', ink = '#fff9f4', lilac = '#d6c9eb', orchid = '#d6b3ff'
const serif = 'Georgia,"Songti SC","STSong","SimSun",serif'
const sans = '"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif'
const tau = 2 * Math.PI
const clamp = (v: number) => Math.max(0, Math.min(1, v))
const ease = (v: number) => 1 - Math.pow(1 - clamp(v), 3)
const compact = (n: number) => { const { amount, suffix } = units(n); return amount + suffix }
const colors = new Map(Object.entries({
  Claude: '#ff955e', DeepSeek: '#509dff', GLM: '#8687ff',
  Qwen: '#be8aff', MiMo: '#ffcb66', Kimi: '#bdc9dc', Gemini: '#ff93bf', ERNIE: '#4fe2b5'
}))
function colorFor(name: string, version = 0) {
  const hue = Array.from(name).reduce((v, ch) => (v * 31 + ch.charCodeAt(0)) % 360, 0)
  const base = colors.get(name) ?? cast.get(name)?.[1]
  if (!base) return `hsl(${hue},76%,${74 - version % 4 * 7}%)`
  if (!version) return base
  const w = [.75, .54, .87, .65, .44, .81, .59][(version - 1) % 7]
  const channels = [38, 23, 66].map((v, i) => Math.round(v + w * (parseInt(base.slice(1 + i * 2, 3 + i * 2), 16) - v)))
  return `rgb(${channels.join(',')})`
}
function percentage(r: number) {
  if (r <= 0) return '0%'
  if (r < .0001) return '<0.01%'
  if (r > .9999 && r < 1) return '>99.99%'
  return `${Number((100 * r).toFixed(2))}%`
}
function text(c: Ctx, s: string, x: number, y: number, size: number, color = ink, align: CanvasTextAlign = 'center',
  max = 1370, face = sans) {
  c.textAlign = align
  c.textBaseline = 'middle'
  c.font = `400 ${size}px ${face}`
  c.fillStyle = color
  c.fillText(s, x, y, max)
}
function rule(c: Ctx, x1: number, y1: number, x2: number, y2: number, color = '#e3caff38') {
  c.beginPath(); c.moveTo(x1, y1); c.lineTo(x2, y2); c.strokeStyle = color; c.lineWidth = 1; c.stroke()
}
function panel(c: Ctx, x: number, y: number, w: number, h: number, accent = '#e8d4ff45') {
  const fill = c.createLinearGradient(x, y, x + w, y + h)
  fill.addColorStop(0, '#31224cda'); fill.addColorStop(.64, '#110b2fdf'); fill.addColorStop(1, '#24143be6')
  c.beginPath(); c.roundRect(x, y, w, h, 28); c.fillStyle = fill; c.fill()
  c.lineWidth = 1.4; c.strokeStyle = accent; c.stroke()
}
function star(c: Ctx, x: number, y: number, r: number, color: string) {
  c.save(); c.translate(x, y); c.fillStyle = color; c.shadowColor = color; c.shadowBlur = r * 1.8
  c.beginPath(); c.moveTo(0, -r)
  for (let i = 0; i < 4; i++) {
    c.quadraticCurveTo(r * .1, -r * .1, r, 0); c.rotate(Math.PI / 2)
  }
  c.fill(); c.restore()
}
function heading(c: Ctx, title: string, note: string, t: number) {
  const p = ease(t / .64)
  c.save(); c.globalAlpha *= .18 + .82 * p; c.translate(0, (1 - p) * 13)
  text(c, title, 800, 139, 49, ink, 'center', 1120, serif)
  text(c, note, 800, 204, 23, lilac, 'center', 990)
  for (const d of [-1, 1]) {
    rule(c, 800 + d * 495, 202, 800 + d * (495 + 140 * p), 202, '#ffdf9959')
    star(c, 800 + d * 483, 202, 6 + Math.sin(t * 2.5), gold)
  }
  c.restore()
}
// Keep each page stationary long enough to read it, then dissolve to the next.
function sheet(t: number, length: number, count: number, size: number) {
  const n = Math.max(1, Math.ceil(count / size))
  const step = clamp((t - .55) / Math.max(.1, length - .85)) * n
  const i = Math.min(Math.floor(step), n - 1)
  const start = i * size, end = Math.min(count, start + size)
  const alpha = Math.min(i ? ease((step - i) * 7) : 1, i < n - 1 ? ease((i + 1 - step) * 7) : 1)
  return { i, n, start, end, alpha }
}
function ring(c: Ctx, cx: number, cy: number, rows: Slice[], total: number, t: number, caption: string) {
  c.save(); c.translate(cx, cy)
  const arc = (r: number, a: number, b: number, width: number, color: string) => {
    if (a >= b) return
    c.beginPath(); c.arc(0, 0, r, a - Math.PI / 2, b - Math.PI / 2)
    c.lineWidth = width; c.strokeStyle = color; c.stroke()
  }
  arc(152, 0, tau, 1, '#ebc5ff66'); arc(116, 0, tau, 24, '#79649645'); arc(95, 0, tau, 1, '#ffe1b24f')
  for (let n = 0; n < 120; n++) {
    const a = n * tau / 120, l = n % 10 === 0 ? 148 : n % 5 === 0 ? 144 : 140
    rule(c, 137 * Math.sin(a), -137 * Math.cos(a), l * Math.sin(a), -l * Math.cos(a), '#ffe6bdd0')
  }
  const progress = ease(t / 1.45)
  let from = 0
  for (const row of rows) {
    const ratio = total ? row.tokens / total : 0
    const to = from + tau * ratio, gap = ratio === 1 ? 0 : Math.min(.008, ratio * .23)
    const right = Math.min(tau * progress, to - gap)
    arc(116, from + gap, right, 24, row.color)
    arc(132, from + gap, right, 2, row.color)
    from = to
  }
  const a = t * .39
  star(c, 152 * Math.sin(a), -152 * Math.cos(a), 9, gold)
  star(c, -152 * Math.sin(a), 152 * Math.cos(a), 5, orchid)
  text(c, String(rows.length), 0, -17, 62, gold, 'center', 145, serif)
  text(c, caption, 0, 36, 19, lilac)
  c.restore()
}
function dial(c: Ctx, x: number, rows: Slice[], amount: number, t: number, length: number, name: string) {
  const total = Math.max(amount, rows.reduce((sum, row) => sum + row.tokens, 0))
  const { n, start, end, alpha } = sheet(t, length, rows.length, 10)
  c.save(); c.globalAlpha *= ease((t + .08) / .67); c.translate(x, 250 + 12 * (1 - ease(t / .68)))
  panel(c, 0, 0, 718, 492)
  text(c, name, 36, 46, 27, gold, 'left')
  text(c, n > 1 ? `${start + 1} – ${end}  /  ${rows.length}    ·    Token 占比` : 'Token 占比', 680, 46, 19, lilac, 'right')
  rule(c, 35, 82, 682, 82)
  ring(c, 187, 284, rows, total, t, name)
  const space = Math.min(53, 364 / Math.max(1, Math.min(rows.length, 10)))
  const top = 284 - space * (Math.min(rows.length, 10) - 1) / 2
  if (!rows.length) text(c, '暂无型号明细', 520, 284, 22, lilac)
  for (let j = start; j < end; j++) {
    const y = top + (j - start) * space, row = rows[j]
    c.save(); c.globalAlpha *= alpha * ease((t - .14 - (j - start) * .04) / .52)
    c.fillStyle = row.color; c.beginPath(); c.arc(370, y, 5, 0, tau); c.fill()
    text(c, row.name, 386, y, 20, ink, 'left', 202)
    text(c, percentage(total ? row.tokens / total : 0), 685, y, 20, j === 0 ? gold : lilac, 'right', 90)
    c.restore()
  }
  c.restore()
}
function orbits(c: Ctx, report: AnnualReport, t: number, length: number, source: string) {
  const rank = (a: Omit<Slice, 'color'>, b: Omit<Slice, 'color'>) => b.tokens - a.tokens || a.name.localeCompare(b.name)
  const families: Slice[] = [], models: Slice[] = []
  for (const f of report.families.filter(row => row.requests > 0)) {
    families.push({ name: f.name, tokens: f.tokens, color: colorFor(f.name) })
    const sorted = f.models.filter(row => row.requests > 0).sort(rank)
    sorted.forEach((m, i) => models.push({ name: m.name, tokens: m.tokens, color: colorFor(f.name, i) }))
  }
  families.sort(rank); models.sort(rank)
  const total = report.totals.tokens
  heading(c, lines.orbits.text,
    `2026 年${source}用量    ·    ${number(total)} Token`, t)
  dial(c, 66, families, total, t, length, '模型系列')
  dial(c, 816, models, total, t - .07, length, '具体型号')
  const lead = models[0]
  const caption = lead && lead.tokens > 0 ? `用量最高的型号    ${lead.name}    ·    ${number(lead.tokens)} Token` : `${number(report.totals.requests)} 次请求`
  c.save(); c.globalAlpha *= ease((t - .63) / .6)
  text(c, caption, 800, 804, 25, gold, 'center', 1280)
  c.restore()
}

function moments(c: Ctx, report: AnnualReport, t: number, length: number, source: string) {
  const days = report.daily
  heading(c, solos.moments.text,
    `${source}年度高光    ·    ${number(report.days)} 个活跃日    ·    ${number(report.totals.requests)} 次请求`, t)
  if (!days.length) return
  const metered = days
  const best = (k: 'tokens' | 'requests' | 'late', data = days) => data.reduce((a, b) => b[k] > a[k] ? b : a)
  const peaks: { title: string; item: Daily; value: string }[] = []
  const night = best('late'), requests = best('requests')
  if (night.late) peaks.push({ title: '凌晨最晚调用', item: night, value: night.late })
  if (metered.length) {
    const top = best('tokens', metered)
    peaks.push({ title: '单日用量最高', item: top, value: `${compact(top.tokens)} Token` })
  }
  peaks.push({ title: '单日请求最多', item: requests, value: `${number(requests.requests)} 次` })
  const selected = sheet(t, length, peaks.length, 1).start, item = peaks[selected].item
  const w = Math.min(565, 1400 / peaks.length)
  peaks.forEach((p, i) => {
    const x = 800 + (i - (peaks.length - 1) / 2) * w
    const progress = ease((t - .08 - .08 * i) / .58), active = i === selected
    c.save(); c.globalAlpha *= progress; c.translate(x, 254 + (1 - progress) * 18)
    panel(c, 10 - w / 2, 0, w - 20, 187, active ? '#ffd588d4' : '#eadbff44')
    if (active) star(c, w / 2 - 44, 33, 10 + 1.5 * Math.sin(t * 4), gold)
    text(c, p.title, 0, 39, 21, active ? gold : lilac)
    text(c, p.value, 0, 95, 42, active ? gold : ink, 'center', w - 70, serif)
    text(c, day(p.item.date), 0, 148, 21, lilac)
    c.restore()
  })
  const first = metricStart(report), origin = Date.parse(first)
  const index = (date: string) => Math.round((Date.parse(date) - origin) / 86400000)
  const metric = metered.length ? 'tokens' : 'requests'
  const peak = Math.max(1, best(metric, metered.length ? metered : days)[metric])
  const span = Math.max(1, index(report.end) + 1), step = 1280 / span
  const gradient = c.createLinearGradient(0, 553, 0, 690)
  gradient.addColorStop(0, '#f2dfff'); gradient.addColorStop(1, '#9063de')
  c.save(); c.globalAlpha *= ease((t - .23) / .6)
  panel(c, 110, 470, 1380, 304)
  text(c, metered.length ? '每日 Token' : '每日请求', 160, 516, 22, lilac, 'left')
  text(c, `${short(first)}   —   ${short(report.end)}`, 1440, 516, 21, lilac, 'right')
  for (const y of [555, 622, 690]) rule(c, 160, y, 1440, y, y === 690 ? '#cdb3ff80' : '#eadcff1c')
  for (const row of days) {
    const i = index(row.date)
    if (i < 0 || i >= span) continue
    const p = ease((t - .34 - .42 * i / span) / .6), x = 160 + (i + .5) * step
    const width = Math.min(50, step * .74), focus = item.date === row.date
    const bar = Math.max(4, 134 * row[metric] / peak) * p
    c.fillStyle = focus ? gold : gradient; c.fillRect(x - width / 2, 690 - bar, width, bar)
    if (focus) star(c, x, 675 - bar, 8 + Math.sin(t * 4), gold)
  }
  const details = [day(item.date)]
  details.push(`${number(item.tokens)} Token`)
  details.push(`${number(item.requests)} 次请求`)
  if (item.nightRequests) details.push(`凌晨 ${number(item.nightRequests)} 次`)
  text(c, details.join('   ·   '), 800, 732, 22, gold, 'center', 1290)
  text(c, `北京时间    ·    ${number(report.totals.nightDays)} 天有凌晨调用记录`, 800, 821, 21, lilac)
  c.restore()
}
/** Draw in the shared 1600 × 900 scene. All motion is tied to the export clock. */
export function drawCharts(c: CanvasRenderingContext2D, id: string, report: AnnualReport, t: number, length: number,
  sourceLabel: string): void {
  c.save()
  c.shadowBlur = 0
  if (id === 'orbits') orbits(c, report, t, length, sourceLabel)
  if (id === 'moments') moments(c, report, t, length, sourceLabel)
  c.restore()
}
