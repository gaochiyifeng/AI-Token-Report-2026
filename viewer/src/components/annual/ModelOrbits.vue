<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { short, units } from './report'
import RiverCast from './RiverCast.vue'

interface Usage {
  approximateDays?: boolean
  name: string
  tokens: number
  requests: number
  days: number
  nightDays: number
  late: string
  firstDate?: string
  lastDate?: string
  peakDate?: string
  peakTokens?: number
}

interface Entry extends Usage {
  id: string
  family: string
  color: string
}

const props = defineProps<{
  families: (Usage & { models: Usage[] })[]
  scope: 'personal'
  offline?: boolean
  totalTokens?: number
  detailStart?: string
  end?: string
}>()
const emit = defineEmits<{ interact: [] }>()

const metrics = [
  { key: 'tokens', label: 'Token' },
  { key: 'requests', label: '请求数' }
] as const
type Metric = (typeof metrics)[number]['key']
type Side = 'family' | 'model'

const colors: Record<string, string> = {
  Hunyuan: '#fffaf0', MiniMax: '#ff927a', Grok: '#d4e4ff',
  GPT: '#8adeff', Claude: '#ff955e', DeepSeek: '#509dff',
  GLM: '#797aff', Qwen: '#be8aff', MiMo: '#ffcb66',
  Kimi: '#bdc9dc', Gemini: '#ff93bf', ERNIE: '#4fe2b5'
}
const metric = ref<Metric>('tokens')
const family = ref('')
const model = ref('')
const preview = ref({ family: '', model: '' })
const lists: Partial<Record<Side, HTMLDivElement>> = {}

function familyColor(name: string) {
  if (Object.prototype.hasOwnProperty.call(colors, name)) return colors[name]
  const hue = Array.from(name).reduce((v, c) => (v * 31 + c.charCodeAt(0)) % 360, 0)
  return `hsl(${hue} 78% 74%)`
}

// Keep a version's shade stable when changing the sort metric or filtering.
function versionColor(base: string, index: number) {
  if (!index) return base
  const shade = [75, 54, 87, 65, 44, 81, 59][(index - 1) % 7]
  return `color-mix(in srgb, ${base} ${shade}%, #261742)`
}

const catalog = computed(() => props.families.filter(item => item.requests > 0).map(item => {
  const color = familyColor(item.name)
  const versions = item.models.filter(m => m.requests > 0).sort((a, b) => b.tokens - a.tokens || a.name.localeCompare(b.name))
  return {
    ...item, id: item.name, family: item.name, color,
    models: versions.map((entry, i) => ({
      ...entry, id: JSON.stringify([item.name, entry.name]), family: item.name,
      color: versionColor(color, i)
    }))
  }
}))

function ranked(entries: Entry[]) {
  const key = metric.value
  return entries.slice().sort((a, b) => b[key] - a[key] || a.name.localeCompare(b.name))
}

const series = computed(() => ranked(catalog.value))
const versions = computed(() => ranked(catalog.value
  .filter(item => !family.value || item.name === family.value)
  .flatMap(item => item.models)))
const selected = computed(() => versions.value.find(item => item.id === model.value) ?? versions.value[0])
// The default details describe the leading model. Only a deliberate choice
// should dim the other companions or change the river's date markers.
const pickedModel = computed(() => selected.value?.id === model.value ? selected.value : undefined)
const highlighted = computed(() => pickedModel.value?.family || family.value)

watch(() => props.scope, () => {
  family.value = ''
  model.value = ''
  preview.value = { family: '', model: '' }
})
watch(catalog, entries => {
  if (!entries.some(entry => entry.id === family.value)) family.value = ''
})
watch([metric, family, () => props.scope], () => {
  preview.value = { family: '', model: '' }
  if (lists.model) lists.model.scrollTop = 0
}, { flush: 'post' })
watch([metric, () => props.scope], () => {
  if (lists.family) lists.family.scrollTop = 0
}, { flush: 'post' })

function choose(side: Side, id: string, fromDial = false) {
  if (side === 'family') {
    family.value = family.value === id ? '' : id
    model.value = ''
  } else {
    model.value = id
  }
  if (fromDial) {
    const list = lists[side]
    const index = (side === 'family' ? series : versions).value.findIndex(item => item.id === id)
    const row = list?.children[index] as HTMLElement | undefined
    if (list && row) {
      const top = row.offsetTop
      if (top < list.scrollTop) list.scrollTop = top
      else if (top + row.offsetHeight > list.scrollTop + list.clientHeight) {
        list.scrollTop = top + row.offsetHeight - list.clientHeight
      }
    }
  }
}

function clearFilter(event: KeyboardEvent) {
  if (!family.value && !model.value) return
  event.stopPropagation()
  choose('family', '')
}

function navigate(event: KeyboardEvent) {
  const button = event.target as HTMLElement
  const list = event.currentTarget as HTMLElement
  const rows = Array.from(list.querySelectorAll('button'))
  const i = rows.indexOf(button as HTMLButtonElement)
  const moves: Record<string, number> = {
    ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: rows.length - 1
  }
  if (i < 0 || !Object.prototype.hasOwnProperty.call(moves, event.key)) return
  event.preventDefault()
  event.stopPropagation()
  rows[(moves[event.key] + rows.length) % rows.length].focus()
}

const count = new Intl.NumberFormat('en-US')
function exact(n: number, _key: Metric) {
  return count.format(n)
}
function compact(n: number) {
  const { amount, suffix } = units(n)
  return amount + suffix
}
function share(ratio: number) {
  if (!ratio) return '0%'
  if (ratio < 0.0001) return '<0.01%'
  if (ratio > 0.9999 && ratio < 1) return '>99.99%'
  return `${Number((ratio * 100).toFixed(ratio < 0.01 || ratio > 0.99 ? 2 : 1))}%`
}

// SVG angles run clockwise from twelve o'clock. The true share is preserved
// even when an arc is smaller than one display pixel.
const turn = Math.PI * 2
function point(angle: number, radius: number) {
  return `${Math.sin(angle) * radius} ${-Math.cos(angle) * radius}`
}
function arc(start: number, end: number, radius: number) {
  const span = end - start
  if (span < turn - 0.000001) {
    return `M${point(start, radius)} A${radius} ${radius} 0 ${span > Math.PI ? 1 : 0} 1 ${point(end, radius)}`
  }
  // A full revolution needs two arcs because its endpoints coincide.
  const mid = (start + end) / 2
  return `M${point(start, radius)} A${radius} ${radius} 0 0 1 ${point(mid, radius)} A${radius} ${radius} 0 0 1 ${point(end, radius)}`
}
const ticks = Array.from({ length: 120 }, (_, i) => {
  const angle = turn * i / 120
  return `M${point(angle, 135)} L${point(angle, i % 10 === 0 ? 145 : i % 5 === 0 ? 142 : 138)}`
}).join(' ')

function buildDial(side: Side, entries: Entry[]) {
  const key = metric.value
  const known = entries.reduce((sum, entry) => sum + entry[key], 0)
  const scopeTotal = side === 'model' && family.value
    ? catalog.value.find(entry => entry.id === family.value)?.tokens
    : props.totalTokens
  const total = key === 'tokens' ? Math.max(known, scopeTotal ?? 0) : known
  const activeId = side === 'family' ? family.value : selected.value?.id
  let cursor = 0
  const rows = entries.map(entry => {
    const ratio = total > 0 ? entry[key] / total : 0
    const start = cursor
    cursor += turn * ratio
    const gap = ratio === 1 ? 0 : Math.min(0.008, ratio * 0.23)
    const from = start + gap
    const to = cursor - gap
    return {
      ...entry, ratio, percent: share(ratio),
      ring: arc(from, to, 108), glint: arc(from, to, 122),
      indicator: arc(from, to, 130), marker: point((from + to) / 2, 130)
    }
  })
  const active = rows.find(row => row.id === preview.value[side]) ??
    rows.find(row => row.id === (side === 'family' ? highlighted.value : pickedModel.value?.id))
  return {
    side, rows, active, activeId, total,
    caption: side === 'family' ? '模型系列' : '具体型号',
    center: side === 'family' ? (key === 'tokens' ? '本机合计' : '明细合计') : '具体型号'
  }
}
const familyDial = computed(() => buildDial('family', series.value))
const modelDial = computed(() => buildDial('model', versions.value))
const dials = computed(() => [familyDial.value, modelDial.value])
const details = computed(() => {
  const item = selected.value
  if (!item) return []
  return [
    ['Token', exact(item.tokens, 'tokens')],
    ['请求数', exact(item.requests, 'requests')],
    ['活跃天数', `${item.approximateDays ? '至少 ' : ''}${item.days} 天`],
    ['凌晨活跃', !item.nightDays ? '—' : `${item.nightDays} 天`],
    ['凌晨最晚', item.late || '—']
  ]
})
</script>

<template>
  <div class="model-orbits" @keydown.esc="clearFilter" @click="emit('interact')" @keydown="emit('interact')">
    <RiverCast v-if="!offline && catalog.length" :families="catalog" :active="highlighted"
      :filter="family" :picked="pickedModel" :start="detailStart" :end="end"
      @select="choose('family', $event, true)" />
    <div class="orbit-tools">
      <span class="orbit-rule" aria-hidden="true"></span>
      <div class="orbit-metrics" role="group" aria-label="切换统计指标">
        <button v-for="option in metrics" :key="option.key" type="button"
          :aria-pressed="metric === option.key" @click="metric = option.key">
          {{ option.label }}
        </button>
      </div>
      <span class="orbit-rule" aria-hidden="true"></span>
    </div>

    <div v-if="!series.length" class="orbit-empty">这段时间还没有模型调用记录</div>
    <template v-else>
      <div class="orbit-charts">
        <section v-for="dial in dials" :key="dial.side" class="orbit-chart"
          :class="`orbit-${dial.side}`" :aria-label="dial.caption">
          <div class="orbit-heading">
            <span>{{ dial.caption }} <small>{{ dial.rows.length }}</small></span>
            <button v-if="dial.side === 'model' && family" type="button" class="orbit-reset"
              aria-label="清除系列筛选，查看全部型号" @click="choose('family', '')">
              全部系列 <span aria-hidden="true">×</span>
            </button>
            <span v-else class="orbit-help">
              {{ dial.side === 'family' ? (family ? '再选一次查看全部' : '点击系列筛选') : '点击型号查看详情' }}
            </span>
          </div>
          <div class="orbit-body">
            <div class="orbit-dial" :style="{ '--accent': dial.active?.color || '#ffdfaa' }">
              <svg viewBox="-155 -155 310 310" aria-hidden="true" @mouseleave="preview[dial.side] = ''">
                <g class="orbit-brass" fill="none">
                  <circle r="148" stroke-width=".6" opacity=".55" />
                  <circle r="144" stroke-width=".85" stroke-dasharray="1 8.425" opacity=".6" />
                  <path :d="ticks" stroke-width="1" opacity=".8" />
                  <circle r="132.5" stroke-width=".65" />
                  <circle r="128.5" stroke-width=".45" opacity=".7" />
                  <circle r="108" stroke="rgba(196,174,255,.09)" stroke-width="31" />
                  <circle r="87" stroke-width=".7" />
                  <circle r="82.5" stroke-width=".9" stroke-dasharray="1 4.4" opacity=".7" />
                  <path v-for="rotation in [0, 90, 180, 270]" :key="rotation"
                    :transform="`rotate(${rotation})`" d="M0 -155Q1 -148 7 -148Q1 -147 0 -141Q-1 -147 -7 -148Q-1 -148 0 -155Z"
                    fill="currentColor" stroke="none" />
                </g>
                <g v-for="row in dial.rows" :key="row.id" fill="none" :stroke="row.color"
                  :class="['orbit-wedge', { 'is-lit': dial.active?.id === row.id }]"
                  @mouseenter="preview[dial.side] = row.id" @mouseleave="preview[dial.side] = ''"
                  @click="choose(dial.side, row.id, true)">
                  <template v-if="row.ratio">
                    <path :d="row.ring" class="orbit-band" stroke-width="31" />
                    <path :d="row.glint" stroke="#fff" stroke-opacity=".48" stroke-width="1.5" />
                    <path :d="row.ring" stroke="transparent" stroke-width="43" />
                  </template>
                </g>
                <g v-if="dial.active?.ratio" class="orbit-indicator" :stroke="dial.active.color" fill="none">
                  <path :d="dial.active.indicator" stroke-width="2" />
                  <path d="M0 -5L4 0L0 5L-4 0Z" :transform="`translate(${dial.active.marker})`"
                    :fill="dial.active.color" stroke="#fff" stroke-width=".7" />
                </g>
              </svg>
              <div class="orbit-core" aria-hidden="true">
                <div class="orbit-core-name" :class="{ 'long-name': (dial.active?.name.length ?? 0) > 11 }">
                  {{ dial.active?.name || dial.center }}
                </div>
                <strong>{{ dial.active ? compact(dial.active[metric]) : dial.side === 'family' ? compact(dial.total) : dial.rows.length }}</strong>
                <span>{{ dial.active?.percent || (dial.side === 'family' ? metrics.find(m => m.key === metric)?.label : family || '全部系列') }}</span>
              </div>
              <button v-if="dial.side === 'family' && highlighted" class="orbit-clear" type="button"
                aria-label="返回全部系列" title="返回全部系列" @click="choose('family', '')" />
            </div>
            <div :ref="el => { lists[dial.side] = el as HTMLDivElement }"
              class="orbit-list" role="group" :aria-label="`${dial.caption}排名，按上下方向键浏览`"
              @keydown="navigate" @mouseleave="preview[dial.side] = ''" @focusout="preview[dial.side] = ''">
              <button v-for="(row, index) in dial.rows" :key="row.id"
                :style="{ '--swatch': row.color }" type="button"
                :class="['orbit-row', { 'is-lit': dial.active?.id === row.id }]"
                :aria-pressed="row.id === dial.activeId"
                :tabindex="dial.activeId ? (row.id === dial.activeId ? 0 : -1) : (index === 0 ? 0 : -1)"
                :title="`${row.name} · ${exact(row[metric], metric)} · ${row.percent}`"
                @mouseenter="preview[dial.side] = row.id"
                @focus="preview[dial.side] = row.id"
                @click="choose(dial.side, row.id)">
                <span class="orbit-dot" aria-hidden="true"></span>
                <span class="orbit-name">{{ row.name }}</span>
                <span class="orbit-amount">{{ compact(row[metric]) }}</span>
                <span class="orbit-share">{{ row.percent }}</span>
              </button>
              <span v-if="!dial.rows.length" class="orbit-help">暂无型号记录</span>
            </div>
          </div>
        </section>
      </div>

      <div v-if="selected" class="orbit-summary" aria-live="polite" aria-atomic="true"
        :style="{ '--accent': familyColor(selected.family) }">
        <div class="orbit-identity">
          <span>{{ selected.family }}</span>
          <strong>{{ selected.name }}</strong>
        </div>
        <dl v-for="[label, value] in details" :key="label"
          :title="label.startsWith('凌晨') ? '凌晨时段为 00:00（含）至 05:00（不含）' : undefined">
          <dt>{{ label }}</dt>
          <dd>{{ value }}</dd>
        </dl>
      </div>
      <p v-if="selected?.firstDate && selected.lastDate && selected.peakDate && selected.peakTokens != null"
        class="orbit-history">
        <span v-if="selected.firstDate !== detailStart">明细首末记录 {{ short(selected.firstDate) }} — {{ short(selected.lastDate) }}</span>
        <span v-else-if="selected.lastDate !== detailStart">最近记录 {{ short(selected.lastDate) }}</span>
        <span>峰值 {{ short(selected.peakDate) }} · {{ exact(selected.peakTokens, 'tokens') }} Token</span>
      </p>
    </template>
  </div>
</template>

<style scoped>
.model-orbits {
  --gold: #ffdfa6;
  --ink: #fff9f0;
  --quiet: #c5badb;
  --hairline: rgb(244 207 157 / 23%);
  width: 100%;
  min-width: 0;
  container: orbit-panel / inline-size;
  color: var(--ink);
  font-variant-numeric: tabular-nums;
  line-height: 1.35;
  text-align: left;
  letter-spacing: normal;
}
.model-orbits *, .model-orbits *::before, .model-orbits *::after { box-sizing: border-box; }
.model-orbits button {
  margin: 0;
  padding: 0;
  background: none;
  border: 0;
  color: inherit;
  font: inherit;
  cursor: pointer;
  touch-action: manipulation;
  transition: color .2s, background-color .2s, box-shadow .2s;
}
.model-orbits button:focus-visible { outline: 2px solid var(--gold); outline-offset: -2px; }
.orbit-tools, .orbit-metrics, .orbit-heading, .orbit-body { display: flex; align-items: center; }
.orbit-tools { justify-content: center; gap: 20px; }
.orbit-rule {
  height: 1px;
  width: min(22cqi, 255px);
  background: linear-gradient(90deg, transparent, var(--hairline) 35%, var(--gold));
}
.orbit-rule:last-child { transform: rotate(180deg); }
.orbit-rule::after, .orbit-summary::before {
  content: '';
  display: block;
  width: 6px;
  height: 6px;
  background: var(--gold);
  box-shadow: 0 0 10px #ffc8758c;
  transform: rotate(45deg);
  margin: -2.5px -2px 0 auto;
}
.orbit-metrics {
  flex-shrink: 0;
  padding: 3px;
  border: 1px solid rgb(246 211 166 / 38%);
  border-radius: 99px;
  background: rgb(22 14 44 / 60%);
  box-shadow: inset 0 0 18px rgb(132 94 198 / 15%);
}
.orbit-metrics button {
  border-radius: 99px;
  min-width: clamp(78px, 7.8cqi, 112px);
  padding: 5px 12px;
  color: var(--quiet);
  font-size: 13px;
  font-weight: 500;
}
.orbit-metrics button[aria-pressed=true] {
  color: #301e38;
  background: linear-gradient(105deg, #e6c394, #fff2d6 56%, #edcd9e);
  box-shadow: 0 0 14px #ffd79430;
}
.orbit-charts {
  --diameter: min(23cqi, clamp(158px, calc(46dvh - 178px), 360px));
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4cqi;
  position: relative;
  margin: 4px 0 clamp(6px, 1.2dvh, 16px);
}
.orbit-charts::before {
  content: '';
  position: absolute;
  inset: 3% auto 0 50%;
  width: 1px;
  background: linear-gradient(transparent, var(--hairline) 30% 70%, transparent);
}
.orbit-chart { min-width: 0; }
.orbit-heading {
  justify-content: space-between;
  gap: 8px;
  min-height: 26px;
  margin-bottom: 2px;
  font-size: clamp(14px, 1.25cqi, 17px);
  font-weight: 500;
  letter-spacing: .1em;
}
.orbit-heading small { margin-left: 5px; color: var(--gold); font-size: .84em; letter-spacing: .03em; }
.orbit-help, .orbit-heading .orbit-reset {
  font-size: 12px;
  font-weight: 400;
  letter-spacing: .03em;
  color: var(--quiet);
}
.orbit-heading .orbit-reset {
  color: var(--gold);
  border: 1px solid var(--hairline);
  border-radius: 99px;
  padding: 2px 11px;
  overflow-wrap: anywhere;
  max-width: 56%;
}
.orbit-reset span { margin-left: 4px; font-size: 16px; vertical-align: -1px; }
.orbit-body { justify-content: space-between; gap: 1.4cqi; }
.orbit-dial {
  position: relative;
  width: var(--diameter);
  aspect-ratio: 1;
  flex: none;
  container-type: inline-size;
  isolation: isolate;
  background: radial-gradient(circle, #1c1534e6 12%, #2b1b47b3 42%, transparent 68%);
}
.orbit-dial::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  border-radius: 50%;
  background: radial-gradient(circle, transparent 34%, var(--accent) 52%, transparent 69%);
  opacity: .17;
}
.orbit-dial svg { display: block; width: 100%; height: 100%; overflow: visible; }
.orbit-brass { color: var(--gold); stroke: currentColor; opacity: .88; }
.orbit-wedge { cursor: pointer; }
.orbit-band { transition: stroke-width .2s, opacity .2s; opacity: .91; }
.orbit-wedge.is-lit .orbit-band { stroke-width: 36; opacity: 1; }
.orbit-indicator { pointer-events: none; filter: drop-shadow(0 0 4px var(--accent)); }
.orbit-dial .orbit-clear { position: absolute; inset: 24%; border-radius: 50%; }
.orbit-clear:hover { box-shadow: inset 0 0 15px #ffdfa636; }
.orbit-core {
  pointer-events: none;
  position: absolute;
  inset: 25%;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  text-align: center;
  gap: 1.5cqi;
  text-shadow: 0 2px 10px #0e092b;
}
.orbit-core-name {
  color: var(--accent);
  font-size: clamp(11px, 5cqi, 18px);
  font-weight: 500;
  max-width: 85%;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.orbit-core-name.long-name {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  font-size: clamp(9px, 4.2cqi, 15px);
  white-space: normal;
  overflow-wrap: anywhere;
  line-height: 1.12;
}
.orbit-core strong {
  font-family: Georgia, 'Songti SC', 'SimSun', serif;
  font-weight: 400;
  font-size: 8.4cqi;
  letter-spacing: -.04em;
  line-height: 1.18;
  white-space: nowrap;
}
.orbit-core span { color: var(--gold); font-size: clamp(10px, 4.8cqi, 18px); }
.orbit-list {
  position: relative;
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: safe center;
  max-height: var(--diameter);
  min-width: 0;
  overflow: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: #cdb2a66b transparent;
  padding-right: 4px;
  container: orbit-legend / inline-size;
}
.orbit-list .orbit-row {
  display: grid;
  align-items: center;
  grid-template-columns: 9px minmax(0, 1fr) auto;
  flex: none;
  gap: 2px 9px;
  padding: 8px 9px;
  border-radius: 6px;
  font-size: clamp(12px, 5.8cqi, 15px);
  text-align: left;
}
.orbit-row + .orbit-row { border-top: 1px solid #d9c5ff10; }
.orbit-row.is-lit, .orbit-list .orbit-row:focus-visible {
  background-color: rgb(218 194 255 / 8%);
  background-image: linear-gradient(90deg, color-mix(in srgb, var(--swatch) 14%, transparent), transparent);
}
.orbit-row[aria-pressed=true] { box-shadow: inset 2px 0 0 var(--swatch); }
.orbit-dot {
  width: 7px;
  height: 7px;
  border-radius: 2px;
  background: var(--swatch);
  transform: rotate(45deg);
  box-shadow: 0 0 9px color-mix(in srgb, var(--swatch) 42%, transparent);
}
.orbit-name { overflow-wrap: anywhere; }
.orbit-share { color: var(--gold); font-size: .95em; justify-self: end; }
.orbit-amount { display: none; }
.orbit-model .orbit-name { grid-column: 2 / -1; }
.orbit-model .orbit-amount {
  display: block;
  grid-column: 2;
  font-size: .88em;
  color: var(--quiet);
}
.orbit-summary {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) 1.15fr 1.05fr .86fr .8fr .8fr .85fr;
  align-items: center;
  text-align: center;
  position: relative;
  padding: clamp(7px, 1.1dvh, 16px) 0 2px;
  background: linear-gradient(90deg, transparent, var(--hairline) 10%, #f5cf9eab 50%, var(--hairline) 90%, transparent) top / 100% 1px no-repeat;
}
.orbit-summary::before { position: absolute; top: 0; left: calc(50% - 3px); }
.orbit-identity, .orbit-summary dl { min-width: 0; margin: 0; padding: 0 6px; }
.orbit-summary dl { border-left: 1px solid var(--hairline); }
.orbit-identity { text-align: left; }
.orbit-identity span, .orbit-summary dt { font-size: 12px; color: var(--quiet); letter-spacing: .05em; }
.orbit-identity span { color: var(--accent); }
.orbit-identity strong, .orbit-summary dd {
  display: block;
  margin: 5px 0 0;
  font-size: clamp(13px, 1.26cqi, 18px);
  font-weight: 500;
  overflow-wrap: anywhere;
}
.orbit-empty { text-align: center; padding: 12dvh 12px; color: var(--quiet); }
.orbit-history { display: flex; justify-content: center; flex-wrap: wrap; gap: 4px 24px; margin: 5px 0 0; color: #e6d3fe; font-size: 13px; }
@container orbit-legend (min-width: 310px) {
  .orbit-list .orbit-row { grid-template-columns: 9px minmax(0, 1fr) auto 65px; }
  .orbit-list .orbit-amount { display: block; color: var(--quiet); font-size: .9em; grid-column: 3; }
  .orbit-list .orbit-name { grid-column: 2; }
}
@container orbit-panel (min-width: 891px) {
  .orbit-family .orbit-row { min-height: 32px; padding-block: 6px; }
}
@container orbit-panel (max-width: 1050px) {
  .orbit-summary { grid-template-columns: 1.45fr 1.2fr 1.15fr .9fr .8fr .8fr .88fr; }
  .orbit-identity, .orbit-summary dl { padding-inline: 3px; }
}
@container orbit-panel (max-width: 890px) {
  .orbit-charts { --diameter: min(37cqi, 23dvh, 235px); gap: 5cqi; }
  .orbit-body { flex-direction: column; gap: 8px; }
  .orbit-list { width: 100%; max-height: clamp(115px, 16dvh, 200px); }
  .orbit-summary { grid-template-columns: repeat(3, minmax(0, 1fr)); row-gap: 14px; }
  .orbit-identity { grid-column: 1 / -1; text-align: center; }
  .orbit-identity strong { display: inline; margin-left: 8px; }
  .orbit-summary dl:nth-of-type(3n + 1) { border-left: none; }
}
@container orbit-panel (max-width: 590px) {
  .orbit-tools { gap: 10px; }
  .orbit-metrics button { padding: 7px; min-width: 70px; }
  .orbit-charts { --diameter: min(45cqi, 24dvh, 207px); gap: 4cqi; }
  .orbit-heading { min-height: 32px; font-size: 13px; justify-content: center; letter-spacing: .03em; gap: 4px; }
  .orbit-heading .orbit-help { display: none; }
  .orbit-heading .orbit-reset { font-size: 10px; padding: 1px 5px; border: 0; }
  .orbit-reset span { font-size: 12px; margin-left: 0; }
  .orbit-body { gap: 3px; }
  .orbit-list { max-height: clamp(111px, 16dvh, 168px); padding-right: 0; }
  .orbit-list .orbit-row { min-height: 38px; padding: 5px 3px; column-gap: 5px; }
  .orbit-model .orbit-name { word-break: break-word; }
  .orbit-dot { width: 6px; height: 6px; }
  .orbit-summary { row-gap: 12px; }
  .orbit-summary dt { font-size: 11px; }
  .orbit-summary dd { font-size: clamp(11px, 3.3cqi, 14px); }
}
@container orbit-panel (max-width: 325px) {
  .orbit-summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .orbit-summary dl:nth-of-type(n) { border-left: 1px solid var(--hairline); }
  .orbit-summary dl:nth-of-type(odd) { border-left: none; }
}
@media (prefers-reduced-motion: reduce) {
  .model-orbits button, .orbit-band { transition: none; }
}
</style>
