import type { Sequence } from '../score'
import { portraitId } from '../report'
import landmarks from '../landmarks.json'
import speech from '../speech.json'

type Context = CanvasRenderingContext2D
// Index in the listening order, centre, top, height, name baseline. Paint back to front.
const seats = [
  [7, 395, 99, 276, 289], [6, 800, 94, 284, 289], [8, 1205, 99, 276, 289],
  [4, 151, 164, 343, 404], [2, 592, 169, 328, 397],
  [3, 1008, 169, 328, 397], [5, 1449, 164, 343, 404],
  [0, 343, 340, 418, 652], [1, 1257, 340, 418, 652], [9, 747, 352, 424, 652]
] as const
// Leave room for up to three additional portraits without moving the two
// most-used families or the host from the front row. The nameplates are
// staggered with the silhouettes in the row below them.
function layout(count: number): ReadonlyArray<ReadonlyArray<number>> {
  if (count === 10) return seats
  const back = Math.max(0, Math.floor((count - 3) / 2))
  const mid = Math.max(0, count - 3 - back)
  const row = (n: number, first: number, top: number, height: number, base: number) =>
    Array.from({ length: n }, (_, i) => [first + i, (i + .5) * 1600 / n, top, height, base])
  return [
    ...row(back, 2 + mid, 90, 227, 238), ...row(mid, 2, 257, 250, 428),
    [0, 325, 420, 340, 661], [1, 1275, 420, 340, 661], [count - 1, 760, 431, 343, 661]
  ]
}
const serif = 'Georgia, "Songti SC", "Noto Serif CJK SC", SimSun, serif'
const sans = '"Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif'
const hostFace = { left: [715, 375, 55], right: [826, 306, 92], mouth: [791, 434, 63] }
const paper = [
  ['#d07730', 'M2 20L52 32 73 2 97 32 148 20 119 70 74 76 31 70Z'],
  ['#9b4729', 'M2 20L73 43 148 20 73 55Z'], ['#ffeaa3', 'M73 2L40 48 74 51Z'],
  ['#f5a746', 'M73 2L74 51 111 49Z'], ['#fff1b0', 'M73 2L74 51 86 46Z'],
  ['#ffcc70', 'M2 20L74 47 31 70Z'], ['#f5a44d', 'M2 20L50 59 31 70Z'],
  ['#fff2ae', 'M148 20L74 47 119 70Z'], ['#ffcb6c', 'M148 20L99 60 119 70Z'],
  ['#ffe89e', 'M31 70L74 47 74 76Z'], ['#ed963e', 'M74 47L119 70 74 76Z']
]

function ease(n: number) {
  const x = Math.max(0, Math.min(1, n))
  return x * x * (3 - 2 * x)
}

// Only the two separated arm silhouettes from CastHands have a movable wrist.
const hands: Record<string, [string, string]> = {
  host: ['M0 355H242V460L224 464L182 483H0Z', 'M0 355H242V460L224 464L229 477L189 489H0Z'],
  gemini: ['M12 177H114L173 283L85 306L76 324H12Z', 'M12 177H114L173 283L85 306L76 335H12Z']
}
const portraits = new WeakMap<HTMLImageElement, HTMLCanvasElement>()
function body(img: HTMLImageElement, id: string) {
  const ready = portraits.get(img)
  if (ready) return ready
  const layer = document.createElement('canvas')
  const w = layer.width = img.naturalWidth
  const h = layer.height = img.naturalHeight
  const ctx = layer.getContext('2d')!
  ctx.drawImage(img, 0, 0)
  ctx.globalCompositeOperation = 'destination-in'
  const veil = ctx.createLinearGradient(0, h * .6, 0, h * .99)
  veil.addColorStop(0, '#000')
  veil.addColorStop(.45, '#000c')
  veil.addColorStop(1, '#0000')
  ctx.fillStyle = veil
  ctx.fillRect(0, 0, w, h)
  if (id === 'host') {
    const edge = ctx.createLinearGradient(w * .83, 0, w, 0)
    edge.addColorStop(0, '#000')
    edge.addColorStop(1, '#0000')
    ctx.fillStyle = edge
    ctx.fillRect(0, 0, w, h)
  }
  portraits.set(img, layer)
  return layer
}

function drawPortrait(c: Context, img: HTMLImageElement, id: string, lift: number) {
  const layer = body(img, id)
  const pair = hands[id]
  if (!pair || lift < .001) { c.drawImage(layer, 0, 0); return }
  const mask = new Path2D(pair[0])
  mask.rect(0, 0, layer.width, layer.height)
  c.save()
  c.clip(mask, 'evenodd')
  c.drawImage(layer, 0, 0)
  c.restore()
  c.save()
  if (id === 'host') {
    c.translate(209, 475)
    c.rotate(.084 * lift)
    c.translate(-209, -475)
  } else c.translate(0, -7 * lift)
  c.clip(new Path2D(pair[1]))
  c.drawImage(layer, 0, 0)
  c.restore()
}

function drawFace(c: Context, id: string, index: number, t: number, volume: number) {
  const face = id === 'host' ? hostFace : landmarks[id as keyof typeof landmarks]
  if (!face) return
  // Stagger the cast so nobody blinks in unison or during the final portrait.
  const slot = index * 7 % 10
  const phase = (t + .45 * slot + .34) % (4.69 + slot * .009) - 1.1
  const blink = Math.max(0, 1 - Math.abs(phase) / (phase < 0 ? .095 : .17))
  if (!blink && volume <= .05) return
  const tilt = Math.atan2(face.right[1] - face.left[1], face.right[0] - face.left[0])
  function place(point: number[]) {
    c.save()
    const k = id === 'host' ? 768 / 1254 : 1
    c.translate(point[0] * k, point[1] * k)
    c.rotate(tilt)
    c.scale(point[2] * k / 100, point[2] * k / 100)
  }
  if (blink) for (const eye of [face.left, face.right]) {
    place(eye)
    c.globalAlpha *= ease((blink - .12) / .48)
    c.fillStyle = id === 'host' ? '#e6a3ba' : '#f3c6b8'
    c.beginPath()
    c.ellipse(0, 0, 50, 29, 0, 0, 2 * Math.PI)
    c.fill()
    c.fillStyle = '#3e2031'
    c.beginPath()
    c.moveTo(-52, 0)
    c.quadraticCurveTo(-2, -43 + 78 * blink, 52, -1)
    c.quadraticCurveTo(-1, -27 + 82 * blink, -52, 0)
    c.fill()
    c.restore()
  }
  if (volume <= .05) return
  place(face.mouth)
  c.globalAlpha *= Math.min(1, volume * 2.8)
  const smile = ['deepseek', 'mimo', 'gemini'].includes(id)
  c.scale(1, smile ? .72 + volume * .42 : .2 + volume * .7)
  c.fillStyle = '#791e38'
  c.fill(new Path2D('M-47 -6Q-6 -15 47 -7C25 48 -29 49 -47 -6'))
  c.fillStyle = '#e67c89'
  c.fill(new Path2D('M-28 18Q-3 -2 29 16Q2 47 -28 18'))
  c.fillStyle = '#fff3e8'
  c.fill(new Path2D('M-42 -6Q-6 -14 44 -7Q3 7 -42 -6'))
  c.restore()
}

function boat(c: Context, t: number, lift: number) {
  c.save()
  c.translate(126, 311 + 6 * Math.sin(1.72 * t) - 9 * lift)
  c.rotate(.063 * Math.sin(1.72 * t + .9))
  c.translate(-75, -39)
  c.shadowColor = '#ffc562'
  c.shadowBlur = 15
  for (const [color, path] of paper) {
    c.fillStyle = color
    c.fill(new Path2D(path))
    c.shadowBlur = 0
  }
  c.strokeStyle = '#fff9da'
  c.lineWidth = 2.2
  c.stroke(new Path2D(paper[0][1] + ' M2 20L74 47 148 20 M31 70L74 47 119 70 M73 2L74 76'))
  c.restore()
}

function label(c: Context, name: string, x: number, y: number, size: number, color: string, glow: number) {
  c.save()
  c.font = `500 ${size}px ${sans}`
  const width = c.measureText(name).width / 2 + 38
  const band = c.createLinearGradient(x - width, y, x + width, y)
  for (const [offset, alpha] of [[0, '00'], [.2, 'd2'], [.5, 'f4'], [.8, 'd2'], [1, '00']] as const) {
    band.addColorStop(offset, '#150c2b' + alpha)
  }
  c.fillStyle = band
  c.fillRect(x - width, y - size - 5, width * 2, size + 16)
  const rule = c.createLinearGradient(x - width, y, x + width, y)
  rule.addColorStop(0, color + '00')
  rule.addColorStop(.5, color)
  rule.addColorStop(1, color + '00')
  c.fillStyle = rule
  c.fillRect(x - width, y + 11, width * 2, 1.4 + glow)
  c.fillStyle = '#f8f3ff'
  c.fillText(name, x, y)
  c.globalAlpha *= glow
  c.fillStyle = color
  c.shadowColor = color
  c.shadowBlur = 10
  c.fillText(name, x, y)
  c.font = `19px ${sans}`
  c.fillText('✦', x - width + 21, y - 1)
  c.restore()
}

export function drawEnsemble(c: CanvasRenderingContext2D, seq: Sequence, t: number,
  images: Map<string, HTMLImageElement>): void {
  const { cues, actors } = seq
  if (!cues.length) return
  let i = 0
  while (i + 1 < cues.length && cues[i + 1].at <= t) i++
  const cue = cues[i]
  const speaker = actors[i]
  const elapsed = t - cue.at
  const j = Math.round((cue.start + elapsed) * 30)
  const amp = elapsed < 0 || elapsed > cue.duration ? 0 :
    ((speech[j - 1] || 0) + 2 * (speech[j] || 0) + (speech[j + 1] || 0)) / 396
  const together = ease((t - cues[cues.length - 1].at + .28) / .74)
  c.save()
  c.beginPath()
  c.rect(0, 90, 1600, 790)
  c.clip()
  c.textAlign = 'center'
  c.textBaseline = 'alphabetic'
  c.save()
  c.translate(800, 412)
  c.lineWidth = 1.25
  for (const direction of [-1, 1]) {
    c.setLineDash(direction > 0 ? [2, 6] : [160, 9, 1, 8])
    c.lineDashOffset = direction * t * 8
    c.strokeStyle = direction > 0 ? '#ffdfaf64' : '#ffe6bf41'
    c.beginPath()
    c.ellipse(0, 0, 879, 268, direction * .191, 0, Math.PI * 2)
    c.stroke()
  }
  c.restore()
  for (const [index, x, y, h, baseline] of layout(actors.length)) {
    const actor = actors[index]
    if (!actor) continue
    const { color } = actor
    const id = portraitId(actor.id)
    const img = images.get('cast/' + id)
    if (!img?.naturalWidth) throw new Error(`缺少群像素材 ${actor.name}`)
    const local = t - cues[index].at
    const glow = ease((local + .23) / .39) * ease((cues[index].duration + .34 - local) / .37)
    const focus = Math.max(glow, together * .78)
    const a = ease((t + .18 - .017 * index) / .55)
    const lift = Math.sin(Math.PI * ease(local / Math.min(cues[index].duration, id === 'host' ? 2.5 : .97)))
    const dy = (1 - a) * 9 + 2.3 * Math.sin(1.59 * t + 1.81 * index) - glow * 4
    const mirrored = x < 720
    c.save()
    c.globalAlpha *= .68 + .32 * a
    c.save()
    c.translate(x, y + dy)
    const radius = h * (h < 300 ? .39 : .58)
    const light = c.createRadialGradient(0, h * .41, 0, 0, h * .41, radius)
    light.addColorStop(0, color)
    light.addColorStop(1, color + '00')
    c.save()
    c.globalAlpha *= .17 + .56 * focus
    c.fillStyle = light
    c.fillRect(-radius, h * .41 - radius, radius * 2, radius * 2)
    c.restore()
    const scale = h / img.naturalHeight
    c.scale(mirrored ? -scale : scale, scale)
    c.translate(-img.naturalWidth / 2, 0)
    c.globalAlpha *= .98 + .02 * focus
    drawPortrait(c, img, id, lift)
    if (t < seq.length - .9) drawFace(c, id, index, t, index === i ? amp : 0)
    if (id === 'host') boat(c, t, lift)
    c.restore()
    label(c, actor.name, id === 'host' ? 800 : x, baseline, h > 410 ? 26 : h > 300 ? 23 : 21, color, focus)
    c.restore()
  }
  const tide = c.createLinearGradient(0, 660, 0, 882)
  tide.addColorStop(0, '#10072700')
  tide.addColorStop(.45, '#100727e6')
  tide.addColorStop(1, '#10072700')
  c.fillStyle = tide
  c.fillRect(0, 660, 1600, 222)
  // Transition only in the unvoiced gap, retaining a full subtitle through the last word.
  const enter = ease((elapsed + (i === 0 ? .19 : .055)) / .15)
  const leave = i + 1 < cues.length ? ease((cues[i + 1].at - t) / .16) : 1
  c.globalAlpha *= enter * leave
  c.translate(800, 761 + 5 * (1 - enter))
  c.fillStyle = speaker.color
  c.font = `500 25px ${sans}`
  c.fillText(speaker.name, 0, 0)
  const gap = c.measureText(speaker.name).width / 2 + 20
  for (const dir of [-1, 1]) {
    const line = c.createLinearGradient(dir * gap, 0, dir * (gap + 124), 0)
    line.addColorStop(0, speaker.color)
    line.addColorStop(1, speaker.color + '00')
    c.fillStyle = line
    c.fillRect(dir * gap, -9, dir * 124, 1.25)
  }
  c.fillStyle = '#fff5df'
  c.shadowColor = '#fac78870'
  c.shadowBlur = 15
  c.font = `500 51px ${serif}`
  c.fillText(cue.text, 0, 73, 1410)
  c.restore()
}
