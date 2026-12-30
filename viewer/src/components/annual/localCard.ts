import { cast, number, portraitId, units, type AnnualReport } from './report'

type Context = CanvasRenderingContext2D
const sans = '"Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif'
const serif = 'Georgia, "Songti SC", "STSong", SimSun, serif'
const gold = '#ffe3ae'

export function stamp(c: Context, w: number, h: number) {
  c.save()
  c.font = `500 ${w < h ? 26 : 21}px ${sans}`
  c.fillStyle = '#fff6e2e0'
  c.textAlign = 'right'
  c.textBaseline = 'bottom'
  c.shadowColor = '#100926'
  c.shadowBlur = 7
  c.fillText('✦ 星海来信 · ccapis.xyz', w - 38, h - 26)
  c.restore()
}

// Only these fixed media keys may be loaded. Choosing artwork never filters usage.
export const cardRoles = [
  { id: 'host', name: '站娘', art: 'host', color: '#d5adff' },
  ...Array.from(cast, ([family, [id, color]]) => ({
    id, color, art: portraitId(id), name: id === 'gpt' ? 'ChatGPT' : id === 'hunyuan' ? '混元' : family
  }))
]
type CardRole = typeof cardRoles[number]
export function cardRows(r: AnnualReport) {
  return r.families.filter(f => f.requests > 0).sort((a, b) => b.tokens - a.tokens).slice(0, 5)
}
async function illustration(name: string) {
  const img = new Image()
  img.src = `/annual-2026/${name}.webp${name === 'ernie' ? '?v=4' : ''}`
  await img.decode()
  return img
}

// Render once. The same canvas is shown at reduced size and saved at full size.
export async function renderCard(r: AnnualReport, portrait: boolean, role?: CardRole) {
  const canvas = document.createElement('canvas')
  const w = canvas.width = portrait ? 1080 : 1600
  const h = canvas.height = portrait ? 1600 : 900
  const c = canvas.getContext('2d', { alpha: false })
  if (!c) throw Error('Canvas unavailable')
  const wash = c.createRadialGradient(w * .69, h * .16, 0, w * .69, h * .16, h * 1.15)
  wash.addColorStop(0, '#6b4393')
  wash.addColorStop(.54, '#30235c')
  wash.addColorStop(1, '#110b2b')
  c.fillStyle = wash
  c.fillRect(0, 0, w, h)
  if (role) {
    const key = role.art
    const cutout = ['hunyuan', 'grok', 'minimax'].includes(key)
    const [art, sky] = await Promise.all([illustration(cutout ? `cast/${key}` : key),
      cutout ? illustration('cast/sky') : undefined])
    const height = portrait ? 994 : h
    if (sky) {
      const bgWidth = height * sky.naturalWidth / sky.naturalHeight
      c.drawImage(sky, w - bgWidth, 0, bgWidth, height)
      const cx = portrait ? 667 : 1190, cy = portrait ? 355 : 384
      const tint = c.createRadialGradient(cx, cy, 8, cx, cy, 920)
      tint.addColorStop(0, role.color + 'f5')
      tint.addColorStop(.5, role.color + '5a')
      tint.addColorStop(1, '#120f30ba')
      c.fillStyle = tint
      c.fillRect(0, 0, w, height)
      c.save()
      c.translate(cx, cy + 48)
      for (const angle of [-.43, -.38, .28]) {
        c.beginPath()
        c.strokeStyle = role.color + '9c'
        c.lineWidth = 1.6
        if (angle === .28) c.setLineDash([4, 8, 42, 8])
        c.ellipse(0, 0, 591, 241, angle, 0, 2 * Math.PI)
        c.stroke()
      }
      c.restore()
      const width = height * art.naturalWidth / art.naturalHeight
      c.drawImage(art, cx - width / 2, 0, width, height)
    } else {
      const width = height * art.naturalWidth / art.naturalHeight
      const focus = key === 'deepseek' ? .67 : .94
      c.drawImage(art, (w - width) * focus, 0, width, height)
    }
  }
  const shadow = c.createLinearGradient(0, 0, portrait ? 0 : w, portrait ? h : 0)
  if (portrait) {
    shadow.addColorStop(0, '#14093352')
    shadow.addColorStop(.27, '#12092d00')
    shadow.addColorStop(.47, '#160b31c7')
    shadow.addColorStop(.61, '#160c33')
    shadow.addColorStop(1, '#0f0926')
  } else {
    shadow.addColorStop(0, '#100625f0')
    shadow.addColorStop(.38, '#170b31cd')
    shadow.addColorStop(.75, '#170b310c')
  }
  c.fillStyle = shadow
  c.fillRect(0, 0, w, h)
  c.save()
  for (let i = 1; i <= (role ? 67 : 260); i++) {
    const x = (i * 452.301) % w, y = (i * i * 3.17) % h
    c.fillStyle = i % 3 ? '#fff2cda6' : '#eadfff98'
    c.beginPath(); c.arc(x, y, .6 + i % 4 * .43, 0, Math.PI * 2); c.fill()
    if (i % 11 === 0) {
      c.fillRect(x - 6, y - .5, 12, 1)
      c.fillRect(x - .5, y - 8, 1, 16)
    }
  }
  c.restore()
  function text(label: string, x: number, y: number, size: number, color: string, limit: number, face = sans, right = false) {
    c!.font = `400 ${size}px ${face}`
    c!.fillStyle = color
    c!.textAlign = right ? 'right' : 'left'
    c!.textBaseline = 'middle'
    c!.fillText(label, x, y, limit)
  }
  const x = portrait ? 78 : 92
  const width = portrait ? w - 2 * x : 735
  const top = portrait ? (role ? 724 : 534) : 226
  const n = units(r.totals.tokens)
  c.save()
  c.shadowColor = '#09041e'
  c.shadowBlur = 10
  text('✦  星 海 来 信    /    2 0 2 6', x, 88, 33, gold, width, serif)
  if (role) {
    text(`同行  ·  ${role.name}`, x, portrait ? 148 : 140, portrait ? 32 : 27, role.color, 350)
  }
  c.restore()
  text(`${n.amount}${n.suffix} Token`, x, top, portrait ? 132 : 115, gold, width, serif)
  text(`${number(r.totals.tokens)} Token  ·  ${number(r.totals.requests)} 次请求  ·  ${r.days} 个活跃日`, x, top + 103, portrait ? 36 : 29, '#fff6ff', width)
  const list = cardRows(r)
  const step = portrait ? 108 : 82
  for (const [i, f] of list.entries()) {
    const y = top + (portrait ? 225 : 207) + i * step
    const color = cast.get(f.name)?.[1] || '#e0c4ff'
    const fraction = r.totals.tokens ? f.tokens / r.totals.tokens : 0
    text(f.name, x, y, portrait ? 39 : 32, color, width * .26)
    text(f.models[0]?.name || '', x + width * .29, y, portrait ? 31 : 25, '#e1d2f6', width * .51)
    text(`${(100 * fraction).toFixed(2)}%`, x + width, y, portrait ? 35 : 27, gold, width * .18, sans, true)
    c.fillStyle = '#f7eaff30'
    c.fillRect(x, y + step * .43, width, 2)
    c.fillStyle = color
    c.fillRect(x, y + step * .43 - 1, width * Math.min(1, fraction), 4)
  }
  stamp(c, w, h)
  return canvas
}

export async function downloadCard(canvas: HTMLCanvasElement, name: string) {
  const file = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/png'))
  if (!file) throw Error('PNG unavailable')
  const link = document.createElement('a')
  link.href = URL.createObjectURL(file)
  link.download = `星海来信-2026-本机篇-${name}-${canvas.height > canvas.width ? '竖版' : '横版'}.png`
  document.body.appendChild(link)
  try { link.click() } finally {
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(link.href), 30000)
  }
}
