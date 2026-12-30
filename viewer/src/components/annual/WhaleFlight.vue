<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useIllustration } from './illustrations'

const props = defineProps<{ paused: boolean }>()
const illustration = useIllustration()
watch(() => props.paused, restart)

const canvas = ref<HTMLCanvasElement>()
const ready = ref(false)
let ctx: CanvasRenderingContext2D
let rider: HTMLImageElement
let foam: HTMLImageElement
let reduced: MediaQueryList
let compact: MediaQueryList
let resize: ResizeObserver | undefined
let visibility: IntersectionObserver | undefined
let visible = true
let economical = false
let width = 0
let height = 0
let frame = 0
let last = 0
let elapsed = 0

// Units are whale widths and seconds. The illustrated ring crosses the
// surface at 3/4 of its height, with a near lip at 82% hiding the waterline.
const period = 8.8
const flight = 2.4
const lift = .18
const gravity = 8 * lift / (flight * flight)
const tau = Math.PI * 2

function pose(t: number) {
  const speed = gravity * flight / 2
  const after = t - flight
  const before = period - t
  const pitch = after < 0
    ? Math.cos(Math.PI * t / flight)
    : -Math.cos(Math.PI * after / (period - flight))
  // Ballistic arc between thrust and re-entry. Match the vertical speed
  // at both boundaries with a damped buoyant return and a short wind-up.
  let y = .122
  if (after < 0) y -= gravity * t * (flight - t) / 2
  else if (before < .6) y += speed * before * (1 - before / .6) ** 2
  else y += speed / 5 * Math.sin(5 * after) * Math.exp(-1.05 * after)
  return { x: .029 * pitch, y, tilt: pitch * (after < 0 ? .099 : .025 + .074 * Math.exp(-after * 2)) }
}

function ripples(age: number, x: number) {
  for (let i = 0; i < 4; i++) {
    const life = (age - i * .21) / 3.2
    if (life < 0 || life > 1) continue
    const r = .28 + .68 * life
    ctx.globalAlpha = .52 * Math.min(life * 9, 1) * (1 - life) ** 2
    ctx.strokeStyle = i % 2 ? '#69b4ff' : '#e2faff'
    ctx.lineWidth = (1 - life) * .003
    ctx.beginPath()
    ctx.ellipse(x, .003 * i, r, r * .115, 0, 0, tau)
    ctx.stroke()
  }
}

// Fixed samples keep the spray continuous across resizes and tab changes.
const drops = Array.from({ length: 156 }, (_, i) => {
  const side = i % 2 ? -1 : 1
  const depth = Math.sin(i * 8.3)
  return {
    delay: (i * .619 % 1) * .29,
    x: side * (.31 + (i * .431 % 1) * .09) * (1 - .18 * depth ** 2),
    z: .046 * depth,
    vx: side * (.04 + (i * .753 % 1) * .28),
    vy: .12 + (i * .379 % 1) ** 1.5 * .59,
    radius: (.0009 + (i * .219 % 1) ** 3 * .0031) * (1 + depth * .42)
  }
})

function spray(age: number, origin: number, front: boolean) {
  if (age < 0 || age > 2.2) return
  const count = economical ? 64 : drops.length
  const g = .82
  for (let i = 0; i < count; i++) {
    const d = drops[i]
    const t = age - d.delay
    if ((d.z > 0) !== front || t < 0 || t > 2 * d.vy / g) continue
    const x = origin + d.x + d.vx * t
    const y = d.z - d.vy * t + .5 * g * t * t
    const speed = g * t - d.vy
    const r = d.radius
    ctx.globalAlpha = Math.min(1, t * 12, (2 * d.vy / g - t) * 12) * (front ? .94 : .71)
    ctx.fillStyle = i % 3 ? '#d3f6ff' : '#79baff'
    ctx.beginPath()
    ctx.ellipse(x, y, r * (1 + 2 * Math.abs(speed)), r, Math.atan2(speed, d.vx), 0, tau)
    ctx.fill()
  }
}

function paint() {
  const t = reduced.matches ? flight / 2 : elapsed % period
  const { x, y, tilt } = pose(t)
  const mobile = compact.matches
  const size = Math.min(width * (mobile ? .94 : .43), height * (mobile ? .73 : .755))
  const water = height * .73
  // The belly crosses the surface before the end of the arc.
  const impact = (t + period - (flight - .51)) % period
  const pulse = (age: number) => Math.sin(Math.PI * Math.min(1, age / 1.85)) ** 2
  const surge = pulse(t) + pulse(impact)
  const span = 1.03 + surge * .18 + Math.sin(t * tau * 3 / period) * .023
  const ringHeight = span * foam.height / foam.width
  const ringY = -.818 * ringHeight
  const split = Math.round(foam.height * .75)

  ctx.clearRect(0, 0, width, height)
  ctx.save()
  ctx.translate(width * .5, water)
  ctx.scale(size, size)
  ripples(t, .03)
  ripples(impact, -.03)
  spray(t, .03, false)
  spray(impact, -.03, false)
  ctx.globalAlpha = .84 + .16 * surge
  ctx.drawImage(foam, 0, 0, foam.width, split, x - span / 2, ringY, span, ringHeight * split / foam.height)

  ctx.save()
  ctx.globalAlpha = 1
  ctx.beginPath()
  ctx.rect(-1, -1.1, 2, 1.108)
  ctx.clip()
  const h = rider.height / rider.width
  ctx.translate(x, y - h * .35)
  ctx.rotate(tilt)
  ctx.drawImage(rider, -.48, -.65 * h, 1, h)
  ctx.restore()

  // Draw the near half last so the belly disappears beneath the crest.
  ctx.globalAlpha = 1
  ctx.drawImage(foam, 0, split, foam.width, foam.height - split,
    x - span / 2, ringY + ringHeight * split / foam.height, span, ringHeight * (1 - split / foam.height))
  spray(t, .03, true)
  spray(impact, -.03, true)
  ctx.restore()
}

function animate(now: number) {
  const delta = now - last
  if (delta >= (economical ? 40 : 15)) {
    elapsed += Math.min(delta, 100) / 1000
    last = now
    paint()
  }
  frame = requestAnimationFrame(animate)
}

function restart() {
  cancelAnimationFrame(frame)
  if (!width || !height || !visible || document.hidden) return
  paint()
  last = performance.now()
  if (!reduced.matches && !props.paused) frame = requestAnimationFrame(animate)
}

function fit() {
  const el = canvas.value
  if (!el) return
  width = el.clientWidth
  height = el.clientHeight
  if (!width || !height) return restart()
  const budget = economical ? 900000 : 2200000
  const dpr = Math.min(window.devicePixelRatio || 1, 2, Math.sqrt(budget / (width * height)))
  el.width = Math.round(width * dpr)
  el.height = Math.round(height * dpr)
  ctx.setTransform(el.width / width, 0, 0, el.height / height, 0, 0)
  if (!economical && dpr < 1.5) ctx.imageSmoothingQuality = 'medium'
  restart()
}

onMounted(async () => {
  const el = canvas.value
  const context = el?.getContext('2d')
  if (!el || !context) return
  ctx = context
  const layers = ['rider', 'foam', 'sea'].map(name => {
    const img = new Image()
    img.src = illustration(`whale-${name}`)
    return img
  })
  try {
    await Promise.all(layers.map(img => img.decode()))
  } catch {
    return // Leave the original DeepSeek illustration in place.
  }
  if (canvas.value !== el) return
  rider = layers[0]
  foam = layers[1]
  economical = navigator.hardwareConcurrency <= 4
  reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  compact = window.matchMedia('(max-width:800px), (max-aspect-ratio:1/1)')
  reduced.addEventListener('change', restart)
  compact.addEventListener('change', restart)
  document.addEventListener('visibilitychange', restart)
  resize = new ResizeObserver(fit)
  resize.observe(el)
  visibility = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting
    restart()
  })
  visibility.observe(el)
  fit()
  ready.value = true
})

onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  resize?.disconnect()
  visibility?.disconnect()
  reduced?.removeEventListener('change', restart)
  compact?.removeEventListener('change', restart)
  document.removeEventListener('visibilitychange', restart)
})
</script>

<template>
  <div class="whale-flight" aria-hidden="true" :style="{ backgroundImage: `url(${illustration('deepseek')})` }">
    <canvas ref="canvas" :class="{ ready }" :style="{ backgroundImage: `url(${illustration('whale-sea')})` }" />
  </div>
</template>

<style scoped>
.whale-flight, canvas {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.whale-flight { background: #051034 72% center / cover; }
canvas {
  opacity: 0;
  background: #071738 18.8% 65% / cover;
  transition: opacity .45s ease;
}
canvas.ready { opacity: 1; }
@media (max-width: 800px), (max-aspect-ratio: 1/1) {
  canvas { background-position-x: max(100%, calc(18.8% - 9vw)); }
}
@media (prefers-reduced-motion: reduce) {
  canvas { transition: none; }
}
</style>
