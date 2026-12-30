<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { portraitId, short } from './report'
import { useIllustration } from './illustrations'
import PaperBoat from './PaperBoat.vue'

const illustration = useIllustration()

interface Milestone {
  name: string
  firstDate?: string
  peakDate?: string
  lastDate?: string
}
interface Companion extends Milestone {
  tokens: number
  color: string
  models: Milestone[]
}
const props = defineProps<{
  families: Companion[]
  active: string
  filter: string
  picked?: Milestone
  start?: string
  end?: string
}>()
const emit = defineEmits<{ select: [name: string] }>()
const known = new Set(['GPT', 'Claude', 'Gemini', 'DeepSeek', 'GLM', 'Qwen', 'MiMo', 'Kimi', 'ERNIE', 'Hunyuan', 'MiniMax', 'Grok'])
const unavailable = ref(new Set<string>())
const cast = computed(() => {
  // Keep the same arrangement when the ranking metric changes. The most
  // frequently used version by Token is already first in each catalog entry.
  const items = [...props.families].sort((a, b) => b.tokens - a.tokens || a.name.localeCompare(b.name))
  if (items.length === 3) return [items[0], items[2], items[1]]
  if (items.length < 5) return items
  const near = items.slice(0, Math.ceil(items.length / 2))
  const far = items.slice(near.length)
  return near.flatMap((item, i) => far[i] ? [item, far[i]] : [item])
})
const many = computed(() => cast.value.length >= 5)
const subject = computed(() => props.picked || props.families.find(f => f.name === props.active))
const favorite = (entry: Companion) =>
  (entry.name === props.active ? props.picked?.name : '') || entry.models[0]?.name || ''
const caption = computed(() => {
  const item = props.families.find(f => f.name === props.active)
  return item ? favorite(item) : ''
})

const stream = ref<HTMLElement>()
const width = ref(1000)
let observer: ResizeObserver | undefined
onMounted(() => {
  if (!stream.value) return
  const measure = () => { width.value = stream.value?.clientWidth || 1000 }
  measure()
  observer = new ResizeObserver(measure)
  observer.observe(stream.value)
})
onBeforeUnmount(() => observer?.disconnect())

// Boat, ribbons and day markers share one curve in CSS pixels. Only resizing
// recomputes the paths. CSS moves the light and boat independently of Vue.
const tau = 2 * Math.PI
function level(u: number) {
  const depth = Math.min(16, width.value * .019)
  return 26 - depth * Math.cos(2 * tau * u + .18) + 3 * Math.sin(tau * u)
}
function course(offset: number) {
  const pts: string[] = []
  for (let i = 0; i <= 96; i++) {
    const u = i / 96
    const ripple = offset * (5 + 4 * Math.sin(tau * 2 * u + offset * 1.4))
    pts.push(`${i ? 'L' : 'M'}${(width.value * u).toFixed(1)},${(level(u) + ripple).toFixed(1)}`)
  }
  return pts.join('')
}
const mainPath = computed(() => course(0))
const ripples = computed(() => Array.from({ length: 11 }, (_, i) => course((i - 5) / 5)))
const glints = computed(() => Array.from({ length: 56 }, (_, i) => {
  const u = (i * .618) % 1
  return { x: width.value * u, y: level(u) + 12 * Math.cos(9.72 * i), size: .45 + .85 * (i % 4) / 3 }
}))
const dates = computed(() => {
  const first = subject.value?.firstDate
  const peak = subject.value?.peakDate
  const starts = props.families.flatMap(f => f.firstDate ? [f.firstDate] : []).sort()
  const ends = props.families.flatMap(f => f.lastDate ? [f.lastDate] : []).sort()
  const start = Date.parse(props.start || starts[0])
  const end = Date.parse(props.end || ends[ends.length - 1])
  const labels: { label: string; x: number; y: number; textX: number }[] = []
  function mark(date: string, text: string) {
    const time = Date.parse(date)
    if (!Number.isFinite(time) || time < start || time > end) return
    const u = end > start ? .025 + .95 * (time - start) / (end - start) : .5
    const x = u * width.value
    const margin = first === peak ? 80 : 57
    const textX = Math.max(margin, Math.min(x, width.value - margin))
    labels.push({ label: `${text} ${short(date)}`, x, y: level(u), textX })
  }
  if (first && first !== props.start) mark(first, first === peak ? '首次记录 · 峰值' : '首次记录')
  if (peak && (peak !== first || first === props.start)) mark(peak, '峰值')
  if (labels.length === 2 && labels[1].textX - labels[0].textX < 110) {
    const mid = Math.min(width.value - 107, Math.max(113, (labels[1].textX + labels[0].textX) / 2))
    labels[0].textX = mid - 55
    labels[1].textX = mid + 55
  }
  return labels
})
</script>

<template>
  <section class="river" :class="{ crowded: many }" :data-count="cast.length"
    :style="{ '--count': cast.length, '--rows': Math.ceil(cast.length / 3) }" aria-label="时间长河，点选同行者筛选系列">
    <div class="banks">
      <button v-for="(item, i) in cast" :key="item.name" type="button"
        :class="['companion', { chosen: active === item.name, recede: active && active !== item.name }]"
        :style="{ '--light': item.color, '--stagger': `${i * .065}s` }"
        :title="`${item.name} · ${favorite(item)}`"
        :aria-label="`${filter === item.name ? '取消筛选' : '筛选'} ${item.name}，${favorite(item)}`"
        :aria-pressed="filter === item.name" @click="emit('select', item.name)">
        <span class="silhouette">
          <img v-if="known.has(item.name) && !unavailable.has(item.name)" alt="" draggable="false"
            :src="illustration(`cast/${portraitId(item.name.toLowerCase())}`)" @error="unavailable.add(item.name)" />
          <span v-else aria-hidden="true" class="unknown">✧</span>
        </span>
        <span class="tag">
          <strong>{{ item.name === 'GPT' ? 'ChatGPT' : item.name }}<small v-if="item.name === 'GPT'"> · GPT</small></strong>
          <span v-if="!many" class="favorite">{{ favorite(item) }}</span>
        </span>
      </button>
    </div>

    <div ref="stream" class="water" :class="{ marked: dates.length }">
      <svg class="current" width="100%" height="76" aria-hidden="true" fill="none">
        <defs>
          <linearGradient id="annual-river" x1="0" x2="1" y1="0" y2="0">
            <stop stop-color="#a194ff" />
            <stop offset=".24" stop-color="#ffecd3" />
            <stop offset=".41" stop-color="#ffe2af" />
            <stop offset=".58" stop-color="#c9b5ff" />
            <stop offset=".8" stop-color="#f5a8be" />
            <stop offset="1" stop-color="#c9aafc" />
          </linearGradient>
        </defs>
        <g stroke="url(#annual-river)">
          <path :d="mainPath" stroke-width="17" opacity=".46" style="filter: blur(8px)" />
          <path :d="mainPath" stroke-width="5" opacity=".54" style="filter: blur(3px)" />
          <path v-for="(r, i) in ripples" :key="i" :d="r" stroke-width=".9" :opacity=".8 - .095 * Math.abs(5 - i)" />
        </g>
        <path class="spark-wave" :d="mainPath" stroke="#fffae6" stroke-dasharray="1 7 23 37 3 169" stroke-width="1.8" stroke-linecap="round" />
        <g class="spray" fill="#ffe6c0">
          <circle v-for="(star, i) in glints" :key="i" :cx="star.x" :cy="star.y" :r="star.size" />
        </g>
        <g v-for="mark in dates" :key="mark.label" class="date-pin">
          <path :d="`M${mark.x} ${mark.y} V48 L${mark.textX} 55`" stroke="#ffe5b2" opacity=".66" />
          <path :transform="`translate(${mark.x},${mark.y})`" d="M0 -11 Q1 -1 8 0 Q1 1 0 11 Q-1 1 -8 0 Q-1 -1 0 -11" fill="#fff6d4" />
        </g>
      </svg>
      <div class="skiff" :style="{ offsetPath: `path('${mainPath}')` }" aria-hidden="true">
        <svg class="ripples" viewBox="0 0 208 46" fill="none" stroke="#fff5ca" stroke-linecap="round">
          <path d="M3 24Q87 19 183 21 M39 38Q88 27 158 26 M76 11Q102 18 162 18" stroke-width="1.8" />
          <ellipse v-for="i in 3" :key="i" :style="{ animationDelay: `${-i * .64}s` }"
            cx="157" cy="22" rx="41" ry="5" stroke-width="1.4" />
          <path d="M108 8Q109 14 115 15Q109 16 108 22Q107 16 101 15Q107 14 108 8" fill="#fff8d7" />
        </svg>
        <PaperBoat class="hull" />
      </div>
      <span v-for="mark in dates" :key="mark.label" class="date-label"
        :style="{ left: `${mark.textX}px` }">{{ mark.label }}</span>
    </div>
    <p v-if="caption" aria-live="polite" class="picked-caption">{{ caption }}</p>
  </section>
</template>

<style scoped>
.river {
  --bank: clamp(123px, min(21cqi, 22dvh), 263px);
  position: relative;
  overflow: clip;
  isolation: isolate;
  margin: 0 auto 4px;
}
.banks {
  display: grid;
  grid-template-columns: repeat(var(--count), minmax(0, 1fr));
  height: var(--bank);
  max-width: 100%;
  margin-inline: auto;
}
.river[data-count="1"] .banks { max-width: 43%; }
.river[data-count="2"] .banks { max-width: 88%; }
.river .companion {
  position: relative;
  display: flex;
  isolation: isolate;
  align-items: center;
  justify-content: center;
  gap: 0;
  min-width: 0;
  min-height: 0;
  text-align: left;
  animation: approach .8s var(--stagger) both;
}
.river .companion:nth-child(even), .river[data-count="3"] .companion:last-child {
  flex-direction: row-reverse;
  text-align: right;
}
.silhouette {
  flex: none;
  display: grid;
  place-items: center;
  position: relative;
  height: 100%;
  width: min(47%, calc(var(--bank) * .96));
  mask-image: linear-gradient(#000 69%, transparent 100%);
  transition: opacity .4s;
}
.silhouette::before {
  content: '';
  position: absolute;
  inset: 0;
  background: radial-gradient(ellipse, color-mix(in srgb, var(--light) 32%, transparent), transparent 68%);
  opacity: .82;
}
.silhouette img {
  position: absolute;
  height: 110%;
  width: 114%;
  max-width: none;
  object-fit: contain;
  object-position: top center;
  inset: 0 -7% auto;
}
.companion:first-child .silhouette img { scale: -1 1; }
.unknown { color: var(--light); font-size: 48px; }
.tag {
  position: relative;
  z-index: 1;
  min-width: 0;
  max-width: 52%;
  padding-bottom: 7%;
  color: color-mix(in srgb, var(--light) 67%, white);
  text-shadow: 0 1px 5px #0d071e, 0 2px 16px #120720;
}
.tag strong { display: block; font: 500 clamp(18px, 2cqi, 34px)/1.2 var(--serif); overflow-wrap: anywhere; }
.tag small { font-size: .55em; }
.tag .favorite {
  display: block;
  color: #f2e7ff;
  font: 400 clamp(12px, 1.1cqi, 16px)/1.35 Georgia, serif;
  margin-top: 4px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.river[data-count="3"] .companion:nth-child(2) .tag { align-self: flex-start; margin-top: 7%; }
.river .companion:nth-child(even) .silhouette { height: 92%; align-self: flex-start; }
.river .companion.recede .silhouette { opacity: .58; }
.river .companion:is(.chosen, :hover, :focus-visible) .silhouette { opacity: 1; }
.river .companion.chosen .tag { text-shadow: 0 0 9px var(--light), 0 2px 6px #090419; }
.river .companion.chosen .tag::before { content: '✦'; color: #ffe8b9; position: absolute; right: 100%; padding-right: 5px; }
.river.crowded .companion { display: block; }
.crowded .banks { height: calc(var(--bank) - 14px); }
.crowded .silhouette { width: 100%; height: 92%; }
.crowded .companion:nth-child(even) .silhouette { height: 77%; }
.crowded .tag {
  position: absolute;
  inset: auto 0 15%;
  max-width: none;
  padding: 5px 0;
  text-align: center;
  background: radial-gradient(ellipse, #150b30db, transparent 72%);
}
.crowded .tag strong { font-size: clamp(14px, 1.44cqi, 23px); }
.crowded .companion:nth-child(even) .tag { bottom: 27%; }
.crowded .tag small, .crowded .companion.chosen .tag::before { display: none; }
.crowded .water { margin-top: -12px; }
.water {
  pointer-events: none;
  position: relative;
  margin-top: -33px;
  height: 56px;
}
.water.marked { height: 76px; }
.water:not(.marked) .current { mask-image: linear-gradient(90deg, transparent, black 2.4% 97.6%, transparent); }
.current { position: absolute; inset: 0; overflow: visible; }
.spark-wave { animation: drift 5s linear infinite; }
.spray circle:nth-child(3n) { animation: shimmer 2.6s ease-in-out alternate infinite; }
.spray circle:nth-child(3n + 1) { animation: shimmer 1.9s -1s ease-in-out alternate infinite; }
.skiff {
  width: clamp(36px, 4.4cqi, 62px);
  position: absolute;
  inset: 0 auto auto 0;
  offset-distance: 47%;
  offset-anchor: 50% 88%;
  animation: sail 8.5s linear infinite;
  filter: drop-shadow(0 0 6px #ffb654) drop-shadow(0 0 12px #ffb85799);
}
.hull { display: block; width: 100%; animation: afloat 2.75s ease-in-out alternate infinite; }
.ripples { width: 194%; position: absolute; right: 0; bottom: -31%; overflow: visible; opacity: .84; }
.ripples ellipse { transform-origin: 157px 22px; animation: spread 1.92s ease-out infinite; }
.crowded .skiff { width: clamp(34px, 3.6cqi, 48px); }
.date-pin { filter: drop-shadow(0 0 4px #ffbb54); }
.date-label { position: absolute; top: 56px; transform: translateX(-50%); color: #ffe9be; font-size: 12px; white-space: nowrap; }
.picked-caption { display: none; margin: 0 0 5px; font-size: 12px; color: #fff2d9; overflow-wrap: anywhere; text-align: center; }
.crowded .picked-caption { display: block; }
@keyframes approach { from { opacity: 0; } to { opacity: 1; } }
@keyframes afloat { from { transform: rotate(1.5deg); } to { transform: translateY(-6%) rotate(-2deg); } }
@keyframes spread {
  from { transform: scale(.66); opacity: .9; }
  to { transform: translateX(-35%) scale(1.7,2); opacity: 0; }
}
:global(.annual-view[data-paused="true"] .river *) { animation-play-state: paused !important; }
@keyframes sail {
  from { offset-distance: 0%; opacity: 0; }
  5%, 95% { opacity: 1; }
  to { offset-distance: 100%; opacity: 0; }
}
@keyframes drift { to { stroke-dashoffset: -480; } }
@keyframes shimmer { from { opacity: .15; } to { opacity: 1; } }
@container orbit-panel (max-width: 890px) {
  .river:not(.crowded) .tag small, .river:not(.crowded) .tag::before { display: none; }
  .crowded .banks { grid-template-columns: repeat(3, minmax(0, 1fr)); height: calc(var(--rows) * 104px); }
  .crowded .silhouette { height: 100%; }
  .crowded .companion:nth-child(even) .silhouette { height: 100%; }
  .crowded .companion:nth-child(n) .tag { bottom: 0; }
  .crowded .water { margin-top: -2px; }
}
@container orbit-panel (max-width: 590px) {
  .river { --bank: clamp(110px, 37cqi, 175px); }
  .river[data-count="1"] .banks, .river[data-count="2"] .banks { max-width: 100%; }
  .river[data-count="1"] .banks { max-width: 62%; }
  .river .companion { display: block; }
  .river .silhouette, .river .companion:nth-child(even) .silhouette { width: 100%; height: 100%; }
  .river .companion:nth-child(n) .tag {
    position: absolute;
    inset: auto 0 0;
    max-width: none;
    padding: 3px 0;
    margin: 0;
    text-align: center;
    background: radial-gradient(ellipse, #150b30e6, transparent 75%);
  }
  .river .tag strong { font-size: clamp(14px, 4.1cqi, 19px); }
  .river .tag .favorite { font-size: 11px; margin-top: 2px; }
  .river .companion.chosen .tag::before { display: none; }
  .river .water { margin-top: 0; height: 45px; }
  .river .water.marked { height: 74px; }
  .river .picked-caption { display: block; }
  .river.crowded .banks, .river[data-count="4"] .banks {
    height: calc(var(--rows) * clamp(74px, 10dvh, 105px));
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .river[data-count="4"] .banks { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .river[data-count="4"] .favorite { display: none; }
}
@media (max-height: 700px) {
  @container orbit-panel (max-width: 590px) {
    .river.crowded .banks { height: calc(var(--rows) * 9.5dvh); }
    .river .water { height: 41px; }
    .river .water.marked { height: 74px; }
  }
}
@media (prefers-reduced-motion: reduce) {
  .river .companion, .river .hull, .river .ripples ellipse, .river .skiff, .river .spark-wave, .river .spray circle:nth-child(n) { animation: none; }
  .ripples { display: none; }
  .silhouette { transition: none; }
}
</style>
