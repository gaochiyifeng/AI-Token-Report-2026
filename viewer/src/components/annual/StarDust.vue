<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ scene: string; color: string; paused: boolean }>()
const canvas = ref<HTMLCanvasElement>()
type Star = { x: number; y: number; size: number; phase: number; rate: number; kind: number }
type Point = [number, number]

let ctx: CanvasRenderingContext2D
let width = 0
let height = 0
let stars: Star[] = []
let resizeObserver: ResizeObserver | undefined
let visibilityObserver: IntersectionObserver | undefined
let motion: MediaQueryList | undefined
let inView = true
let frame = 0
let lastFrame = 0
let time = 0
let nextMeteor = 8 + Math.random() * 6
let meteorX = .85
let meteorY = .1
const gold = '#ffdda0'
const tau = Math.PI * 2
const economical = navigator.hardwareConcurrency <= 4
const pixelBudget = economical ? 680000 : 1150000
const interval = economical ? 64 : 48

function resize() {
  const el = canvas.value
  if (!el) return
  const w = el.clientWidth
  const h = el.clientHeight
  if (!w || !h) {
    width = height = 0
    return restart()
  }

  // Only particles use this canvas. Keep text and illustrations at native resolution.
  const scale = Math.min(window.devicePixelRatio || 1, 1.5, Math.sqrt(pixelBudget / (w * h)))
  const pixelsX = Math.max(1, Math.round(w * scale))
  const pixelsY = Math.max(1, Math.round(h * scale))
  if (w === width && h === height && el.width === pixelsX && el.height === pixelsY) return
  width = w
  height = h
  el.width = pixelsX
  el.height = pixelsY
  ctx.setTransform(el.width / width, 0, 0, el.height / height, 0, 0)

  // A repeatable sky keeps the same constellations when mobile browser bars resize.
  let seed = 537
  const random = () => {
    seed = (seed * 16807) % 2147483647
    return seed / 2147483647
  }
  const count = Math.min(195, Math.max(36, Math.round(width * height / 7800)))
  stars = Array.from({ length: count }, () => ({
    x: random(), y: random(), size: .36 + random() ** 3 * .94,
    phase: random() * tau, rate: .32 + random() * .75, kind: random()
  }))
  restart()
}

function glow(x: number, y: number, radius: number, opacity: number) {
  const halo = ctx.createRadialGradient(x, y, 0, x, y, radius)
  halo.addColorStop(0, '#ffe2ab')
  halo.addColorStop(1, 'rgba(255, 190, 94, 0)')
  ctx.globalAlpha = opacity
  ctx.fillStyle = halo
  ctx.fillRect(x - radius, y - radius, radius * 2, radius * 2)
}

function sparkle(x: number, y: number, r: number, opacity: number) {
  glow(x, y, r * 2.4, opacity * .29)
  ctx.fillStyle = '#fff0ce'
  ctx.globalAlpha = opacity
  ctx.beginPath()
  ctx.moveTo(x, y - r)
  ctx.quadraticCurveTo(x, y, x + r * .76, y)
  ctx.quadraticCurveTo(x, y, x, y + r)
  ctx.quadraticCurveTo(x, y, x - r * .76, y)
  ctx.quadraticCurveTo(x, y, x, y - r)
  ctx.fill()
}

function drawSky() {
  for (const s of stars) {
    const phase = time * s.rate + s.phase
    const x = s.x * width + Math.sin(phase * .26) * 3
    const y = s.y * height + Math.cos(phase * .23) * 4
    const edge = Math.max(Math.abs(s.x - .5), Math.abs(s.y - .5))
    const intensity = (.43 + .25 * Math.sin(phase)) * (.45 + edge)
    if (s.kind > .94) {
      sparkle(x, y, 1.8 + s.size * 1.8, intensity)
    } else {
      ctx.globalAlpha = intensity
      ctx.fillStyle = s.kind < .25 ? props.color : s.kind < .52 ? gold : '#f4f1ff'
      ctx.fillRect(x, y, s.size, s.size)
    }
  }
}

function course(t: number, lane: number): Point {
  if (lane === 1) return [width * (1.09 - .42 * t), height * (.56 - .62 * t + .24 * t ** 2)]
  return [width * (.37 * t - .04), height * (.3 - .48 * t + .16 * t ** 2)]
}

function trail(t: number, lane: number, length: number, alpha: number) {
  const segments = 16
  let [x, y] = course(t, lane)
  ctx.strokeStyle = gold
  ctx.lineWidth = .65
  for (let i = 1; i <= segments; i++) {
    const [px, py] = course(t - length * i / segments, lane)
    ctx.globalAlpha = alpha * (1 - (i - 1) / segments) ** 2
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineTo(px, py)
    ctx.stroke()
    x = px
    y = py
  }
}

function drawTracks() {
  for (const lane of [1, 2]) {
    const t = (time / (lane === 1 ? 28 : 35) + lane * .32) % 1
    const a = Math.sin(t * Math.PI)
    trail(t, lane, .32, a * .32)
    const [x, y] = course(t, lane)
    sparkle(x, y, 2.6, a * .65)
  }
}

function drawMeteor() {
  const t = (time - nextMeteor) / 1.16
  if (t < 0) return
  if (t > 1) {
    nextMeteor = time + 14 + Math.random() * 12
    meteorX = .52 + Math.random() * .45
    meteorY = .04 + Math.random() * .18
    return
  }
  const length = Math.min(width * .38, height * .56)
  const x = width * meteorX - length * t
  const y = height * meteorY + length * .52 * t
  const a = Math.sin(Math.PI * t) ** 2
  const tail = ctx.createLinearGradient(x, y, x + length * .32, y - length * .1664)
  tail.addColorStop(0, '#ffedc4')
  tail.addColorStop(1, 'rgba(255,217,148,0)')
  ctx.globalAlpha = a * .54
  ctx.strokeStyle = tail
  ctx.lineWidth = 1
  ctx.beginPath()
  ctx.moveTo(x, y)
  ctx.lineTo(x + length * .32, y - length * .1664)
  ctx.stroke()
  sparkle(x, y, 3.4, a * .84)
}

function paint() {
  ctx.clearRect(0, 0, width, height)
  drawSky()
  if (motion?.matches) return
  drawTracks()
  if (props.scene !== 'arrival') drawMeteor()
}

function tick(now: number) {
  if (now - lastFrame >= interval) {
    time += Math.min((now - lastFrame) / 1000, .1)
    lastFrame = now
    paint()
    // A frame can observe the new preference before the change event fires.
    if (motion?.matches) return
  }
  frame = requestAnimationFrame(tick)
}

function restart() {
  cancelAnimationFrame(frame)
  if (!ctx || !width || !height || !inView || document.hidden) return
  paint()
  lastFrame = performance.now()
  if (!motion?.matches && !props.paused) frame = requestAnimationFrame(tick)
}

watch(() => props.paused, paused => {
  if (paused) cancelAnimationFrame(frame)
  else restart()
})
watch(() => props.color, () => {
  if (motion?.matches || props.paused) restart()
})

onMounted(() => {
  const el = canvas.value
  const context = el?.getContext('2d')
  if (!el || !context) return
  ctx = context
  motion = window.matchMedia('(prefers-reduced-motion: reduce)')
  motion.addEventListener('change', restart)
  document.addEventListener('visibilitychange', restart)
  resizeObserver = new ResizeObserver(resize)
  resizeObserver.observe(el)
  visibilityObserver = new IntersectionObserver(([entry]) => {
    if (inView === entry.isIntersecting) return
    inView = entry.isIntersecting
    restart()
  })
  visibilityObserver.observe(el)
  resize()
})

onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  resizeObserver?.disconnect()
  visibilityObserver?.disconnect()
  motion?.removeEventListener('change', restart)
  document.removeEventListener('visibilitychange', restart)
})
</script>

<template>
  <canvas ref="canvas" aria-hidden="true" class="star-dust" />
</template>

<style scoped>
.star-dust {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
  pointer-events: none;
  user-select: none;
}
</style>
