import { day, number, short, two, units, portraitId } from '../report'
import { wishes, type Cue, type Sequence } from '../score'
import { drawEnsemble } from './ensemble'
import { drawCharts } from './charts'
import { arms } from './pose'
import { whale } from './whale'
import type { FilmPage } from './types'

type Ctx = CanvasRenderingContext2D
type Art = Map<string, HTMLImageElement>
const serif = 'Georgia,"Songti SC","STSong",SimSun,serif'
const sans = '"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif'
const gold = '#ffe0a7', ink = '#fff9ef', lilac = '#e3d9f8'
const ease = (v: number) => { const u = Math.max(0, Math.min(1, v)); return u * u * (3 - u * 2) }
const tau = Math.PI * 2

// Use the player’s rigid wrist contours. Both the plate and the sleeve seam stay fixed.
function cutouts(img: HTMLImageElement, key: string) {
  return (arms[key] || []).map(arm => {
    const [x, y, w, h] = arm.rect
    const sheet = document.createElement('canvas')
    sheet.width = w; sheet.height = h
    const s = sheet.getContext('2d')!
    const path = new Path2D(arm.path)
    const [x0, y0, x1, y1, ...stops] = arm.backdrop
    const wash = s.createLinearGradient(x0, y0, x1, y1)
    for (const [offset, color] of stops) wash.addColorStop(offset, color)
    const mask = s.createLinearGradient(...arm.fade)
    mask.addColorStop(0, '#000'); mask.addColorStop(1, '#0000')
    return (c: Ctx, time: number) => {
      const phase = time / arm.seconds % 1
      const k = arm.poses.findIndex(p => p[0] > phase)
      const a = arm.poses[k - 1], b = arm.poses[k]
      const blend = ease((phase - a[0]) / (b[0] - a[0]))
      const at = (n: number) => a[n] + blend * (b[n] - a[n])
      const [px, py] = arm.pivot
      s.clearRect(0, 0, w, h); s.save(); s.translate(-x,-y)
      s.fillStyle = wash; s.fill(path, 'evenodd')
      s.save(); s.translate(px + at(1), py + at(2)); s.rotate(at(3) * Math.PI / 180); s.translate(-px, -py)
      s.clip(path, 'evenodd'); s.drawImage(img, 0, 0); s.restore()
      s.globalCompositeOperation = 'destination-in'; s.fillStyle = mask; s.fillRect(x, y, w, h); s.restore()
      c.drawImage(sheet, x, y)
    }
  })
}
export async function loadScene(p: FilmPage, seq: Sequence, signal: AbortSignal) {
  const { id, art } = p.page
  const names = id === 'arrival' ? [] : id === 'deepseek' ? ['whale-sea','whale-foam','whale-rider'] :
    id === 'finale' ? [art, ...seq.actors.map(a => `cast/${portraitId(a.id)}`)] : [art]
  const images: Art = new Map()
  await Promise.all(names.map(async name => {
    const res = await fetch(`/annual-2026/${name}.webp${name === 'ernie' ? '?v=4' : ''}`, { signal })
    if (!res.ok) throw Error('Unavailable illustration')
    const object = URL.createObjectURL(await res.blob())
    try {
      const img = new Image()
      img.src = object
      await img.decode()
      images.set(name, img)
    } finally { URL.revokeObjectURL(object) }
  }))
  const image = images.get(art)
  const motions = image && image.naturalWidth === 1672 ? cutouts(image, art) : []
  return { images, motions }
}
function type(c: Ctx, value: string, x: number, y: number, px: number, color = ink, width = 655,
  font = sans, align: CanvasTextAlign = 'left') {
  c.fillStyle = color; c.textAlign = align; c.textBaseline = 'middle'
  c.font = `400 ${px}px ${font}`
  c.fillText(value, x, y, width)
}
function entry(c: Ctx, t: number, draw: () => void) {
  const f = ease(t / .54)
  c.save(); c.globalAlpha *= f; c.translate(0, 16 * (1 - f)); draw(); c.restore()
}
function glint(c: Ctx, x: number, y: number, r: number, color: string) {
  c.save(); c.translate(x,y); c.fillStyle = color; c.beginPath(); c.moveTo(0,-r)
  for (let i = 0; i < 4; i++) { c.quadraticCurveTo(r * .1, -r * .1, r * .84, 0); c.rotate(Math.PI/2) }
  c.fill(); c.restore()
}
const points: Record<string, [number, number]> = {
  host:[214,111],gpt:[211,132],claude:[247,139],gemini:[230,137],glm:[221,135],
  kimi:[175,43],qwen:[235,93],mimo:[245,142],ernie:[236,87],letter:[277,201]
}
function highlights(c: Ctx, key: string, t: number) {
  if (!points[key]) return
  c.save(); c.scale(1600/432,900/243); c.globalCompositeOperation = 'screen'
  const [x,y] = points[key]
  const light = c.createRadialGradient(x,y,1,x,y,38)
  light.addColorStop(0,'#ffde87a9'); light.addColorStop(.38,'#eea64446'); light.addColorStop(1,'#ff8d2c00')
  c.fillStyle=light; c.globalAlpha=.47+.34*Math.sin(t*1.95); c.fillRect(x-40,y-40,80,80)
  for(let i=0;i<16;i++) {
    const a=(i*.357+t/3.9)%1
    c.globalAlpha=.88*Math.sin(a*Math.PI)
    glint(c,x+Math.cos(4*i)*a*(4+i*1.1),y-a*(18+i*2.4),i%4===0 ? 1.8 : .82,'#ffe8a9')
  }
  c.lineCap='round'
  if (key==='gemini' || key==='ernie' || key==='kimi') {
    const rays = key==='gemini' ? ['M196 83L230 137','M282 85L230 137'] : key==='ernie' ? ['M191 112 C156 95 194 95 230 93'] : ['M176 43Q209 50 233 65']
    rays.forEach((line,i)=>{
      c.globalAlpha=.72; c.lineWidth=1.12; c.setLineDash([14,138]); c.lineDashOffset=17-((t+i*.2)%3.3)*39
      c.strokeStyle=i===1 ? '#a5f6ff' : key==='gemini' ? '#ffaadf' : '#ffe39e'; c.stroke(new Path2D(line))
    })
  } else if (key==='gpt') {
    for (const [i,line] of ['M249 182l20 -9','M231 197l28 -8','M212 210l31 -6','M185 223l42 -5'].entries()) {
      c.globalAlpha=.59*Math.pow(Math.max(0,Math.cos(t*3.1-i*1.4)),4); c.lineWidth=2.3; c.strokeStyle='#ffeba9'; c.stroke(new Path2D(line))
    }
  } else if (key==='host'||key==='qwen'||key==='glm'||key==='claude') {
    for (let i=0;i<3;i++) {
      const z=(t*.31+i*.32)%1
      c.globalAlpha=.6*Math.sin(z*Math.PI); c.strokeStyle='#ffebc2'; c.lineWidth=.4
      c.setLineDash([13,230]); c.lineDashOffset=18-225*z
      c.beginPath(); c.moveTo(x,y); c.quadraticCurveTo(x-35+i*20,y-38-i*12,x-60+i*58,y-142); c.stroke()
    }
  }
  c.restore()
}
function background(c: Ctx, p: FilmPage, res: Awaited<ReturnType<typeof loadScene>>, t: number) {
  const { id, art } = p.page, { images, motions } = res
  const left = ['claude','glm','kimi','ernie','minimax'].includes(id)
  c.save()
  if (left) { c.translate(1600, 0); c.scale(-1,1) }
  if (id === 'deepseek') {
    c.drawImage(images.get('whale-sea')!, 0,0,1600,900)
    whale(c, images.get('whale-rider')!, images.get('whale-foam')!, t)
  } else if (p.page.family && art.startsWith('cast/')) {
    const image = images.get(art)!
    const glow = c.createRadialGradient(1150, 390, 10, 1150, 390, 880)
    glow.addColorStop(0, p.page.color + 'd0')
    glow.addColorStop(.54, '#312354')
    glow.addColorStop(1, '#130c30')
    c.fillStyle = '#190f32'; c.fillRect(0, 0, 1600, 900)
    c.fillStyle = glow; c.fillRect(0, 0, 1600, 900)
    for (const dir of [-1, 1]) {
      c.save(); c.translate(1170, 470); c.rotate(dir * .36)
      c.strokeStyle = p.page.color + '7e'; c.lineWidth = 1.6
      c.setLineDash([6, 12, 60, 15]); c.lineDashOffset = dir * 17 * t
      c.beginPath(); c.ellipse(0, 0, 586, 238, 0, 0, tau); c.stroke(); c.restore()
    }
    const height = Math.min(930, 1050 * image.naturalHeight / image.naturalWidth)
    const width = height * image.naturalWidth / image.naturalHeight
    c.drawImage(image, 1175 - width / 2, 923 - height + 5 * Math.sin(t * 1.54), width, height)
  } else {
    const image = images.get(art)!
    c.save(); c.scale(1600 / 1672, 900 / 941)
    c.drawImage(image, 0,0,1672,941)
    for (const move of motions) move(c,t)
    c.restore()
    highlights(c,art,t)
  }
  const shade = c.createLinearGradient(0, 0, 1600, 0)
  if (id === 'deepseek') {
    shade.addColorStop(0,'#011639c6'); shade.addColorStop(.37,'#01133100'); shade.addColorStop(.61,'#01133100'); shade.addColorStop(.76,'#0214359e'); shade.addColorStop(1,'#021433cd')
  } else {
    shade.addColorStop(0,'#08051ed5'); shade.addColorStop(.36,'#0f082887'); shade.addColorStop(.65,'#0a041700')
  }
  c.fillStyle = id === 'finale' ? '#14082e4d' : ['orbits','moments'].includes(id) ? '#0e062a9a' : shade
  c.fillRect(0,0,1600,900); c.restore()
  const edge = c.createLinearGradient(0,0,0,900)
  edge.addColorStop(0,'#08041eb6'); edge.addColorStop(.17,'#08041e00'); edge.addColorStop(.76,'#08041e00'); edge.addColorStop(1,'#07041f8c')
  c.fillStyle = edge; c.fillRect(0,0,1600,900)
  c.save()
  for (let i=0; i<100; i++) {
    const x = (i*435.81 + Math.cos(i*1.71+t*.42)*11 + 1608) % 1620
    const y = (i*i*7.198 + 1870 - t*(5+i%7)) % 940 - 15
    c.globalAlpha = .32 + .26*Math.sin(i*7.9+t*(.7+i%3*.35))
    if (i%9 === 0) glint(c,x,y,5+i%5,gold)
    else { c.fillStyle = i%3 ? '#ffe5bc' : '#efe8ff'; c.beginPath(); c.arc(x,y,.8+i%3*.55,0,tau); c.fill() }
  }
  c.restore()
}
function family(c: Ctx, p: FilmPage, cues: Cue[], t: number) {
  const { id, color, line } = p.page
  const f = p.page.family!
  const fish = id === 'deepseek'
  const left = ['claude','ernie','glm','kimi','minimax'].includes(id)
  const right = id === 'kimi'
  const x = right ? 1496 : left ? 942 : 101
  const align = right ? 'right' : 'left'
  const w = fish ? 440 : left ? 564 : 640
  const y = fish ? 216 : id === 'gemini' ? 237 : id === 'qwen' ? 156 : 184
  const num = units(f.tokens)
  const face = id === 'glm' ? 'Consolas,monospace' : serif
  entry(c,t + .2, () => {
    type(c, `本机   /   第 ${two(p.index-1)} 封回信`, x,y,24,color,w,sans,align)
    type(c, f.name === 'GPT' ? 'ChatGPT' : f.name, x,y+89,fish ? 83 : 98,ink,w,face,align)
  })
  entry(c,t+.03, () => type(c,cues[0]?.text || line || '',x,y+177,34,ink,w,serif,align))
  const start = fish ? 1504 : x
  const bottom = fish ? 564 : y+300
  const anchor = fish || right ? 'right' : 'left'
  entry(c,t-.42, () => {
    type(c,`${num.amount}${num.suffix} Token`,start,bottom,fish ? 55 : 70,fish ? '#dbf4ff' : color,w,face,anchor)
    if (f.tokens >= 1000) type(c, `${number(f.tokens)} Token`,start,bottom+61,24,lilac,w,sans,anchor)
    const yy = bottom+103
    const d = right || fish ? -1 : 1
    c.fillStyle = color+'80'; c.fillRect(start, yy, d * w * .78, 1.3)
    glint(c, start + d*w*.79, yy, 7, color)
  })
  entry(c,t-.7, () => {
    const top = bottom + 148
    type(c,`${f.approximateDays ? '至少 ' : ''}${f.days} 个活跃日   ·   ${number(f.requests)} 次请求`,start,top,29,ink,w,sans,anchor)
    const note = f.late ? `${day(f.lateDate)} ${f.late}，还有一次调用。` :
      f.peakTokens && f.peakDate && f.days>1 ? `${day(f.peakDate)} 用量最高，达到 ${number(f.peakTokens)} Token。` : f.models[0]?.name || ''
    type(c,note,start,top+49,24,ink,w,sans,anchor)
    const more = [f.models.length > 1 ? `${f.models.length} 个型号` : '','本机用量',f.nightDays ? `凌晨活跃 ${f.nightDays} 天` : ''].filter(Boolean)
    type(c,more.join('   ·   '),start,top+93,22,lilac,w,sans,anchor)
  })
}
export function paint(c: Ctx, p: FilmPage, seq: Sequence, cues: Cue[], res: Awaited<ReturnType<typeof loadScene>>,
  t: number, length: number, frame?: CanvasImageSource) {
  const { id } = p.page, r = p.report
  if (id === 'arrival' && frame) {
    c.drawImage(frame,0,0,1600,900)
    // The opening plate already has the timed titles burned in.
    return
  }
  background(c,p,res,t)
  c.save(); c.shadowColor='#05031caf'; c.shadowBlur=9
  glint(c,85,58,14,gold)
  type(c,'星 海 来 信    /    2 0 2 6',112,59,23,gold,600,serif)
  type(c,`本机篇     ·     ${two(p.index+1)}   /   ${two(p.count)}`,1522,59,21,ink,450,sans,'right')
  c.restore()
  if (id === 'finale') return drawEnsemble(c,seq,t,res.images)
  if (['orbits','moments'].includes(id)) return drawCharts(c,id,r,t,length,p.sourceLabel)
  c.shadowColor = '#080415ab'; c.shadowBlur = 12; c.shadowOffsetY = 2
  if (p.page.family) return family(c,p,cues,t)
  const title = (s: string, y: number, size=73, color=ink) => type(c,s,105,y,size,color,758,serif)
  const line = (s: string, y: number, color = lilac, px=28) => type(c,s,108,y,px,color,728)
  if (id === 'open') {
    entry(c,t+.18, () => line(p.greeting,234,gold,30))
    entry(c,t-.04, () => { title('2026',365,141,gold); title('年度 Token 报告',498,76) })
    entry(c,t-.5, () => {
      const split = p.signature.indexOf('，留下了')
      if (split < 0) line(p.signature,638,ink)
      else { line(p.signature.slice(0,split+1),638,ink); line(p.signature.slice(split+1),692,ink) }
    })
    if (p.firstLight) entry(c,t-.84, () => line(p.firstLight,766,gold,26))
  } else if (id === 'memory') {
    entry(c,t+.18, () => { line('给 2027 的一封信',232,gold); title('明年，想和我们',352); title('一起做点什么？',456) })
    const answer = wishes.find(w => w.id===p.wish)
    entry(c,t-(answer ? 2.62 : .12), () => line(answer?.label ?? wishes.map(w => w.label).join('    ·    '),603,gold,30))
    if (answer) entry(c,t-(cues[1]?.at ?? .3)+.18, () => line((cues[1] ?? cues[0]).text,684,ink,35))
  } else if (id === 'footprints') {
    entry(c,t+.1, () => { line(`从 ${day(r.start)} 开始`,258,gold); title(`星海记得这 ${r.days} 天`,376) })
    const dates = r.activeDates
    const groups = Math.ceil(dates.length / 30)
    const start = Math.min(Math.floor(t/length * groups),groups - 1) * 30
    for (let i = 0; i < 5; i++) line(dates.slice(start+i*6,start+i*6+6).map(short).join('    '),506 + 56*i,ink,27)
  } else {
    const quantity = units(p.totalTokens)
    entry(c,t+.2, () => { line('2 0 2 6    /    尾声',188,gold); title('明年，星海再见。',292) })
    entry(c,t-.12, () => line(`从 ${day(r.start)} 开始，星海记下了你来过的 ${r.days} 天。`,390,ink))
    entry(c,t-.38, () => {
      if (!p.totalRequests && !p.totalTokens) return title(`${r.days} 个活跃日`,540,86,gold)
      title(`${quantity.amount}${quantity.suffix} Token`,537,83,gold)
      line(`${number(p.totalTokens)} Token   ·   ${number(p.totalRequests)} 次请求`,638,ink)
      line('本机用量',700)
    })
  }
}
