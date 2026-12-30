<script setup lang="ts">
import { computed, ref } from 'vue'
import { day, metricStart, number, short, units, type AnnualReport, type Daily } from './report'
const props = defineProps<{ report: AnnualReport }>()
const tokenDays = computed(() => props.report.daily)
const peaks = computed(() => {
  const days = props.report.daily
  const best = (key: 'tokens' | 'requests' | 'late', source = days) =>
    source.reduce((a, b) => b[key] > a[key] ? b : a)
  const latest = best('late')
  const rows = [] as { label: string; item: Daily; value: string; suffix: string }[]
  if (latest.late) rows.push({ label: '凌晨最晚调用', item: latest, value: latest.late, suffix: '' })
  if (tokenDays.value.length) {
    const token = best('tokens', tokenDays.value)
    const { amount, suffix } = units(token.tokens)
    rows.push({ label: '单日用量最高', item: token, value: amount, suffix: `${suffix} Token` })
  }
  const requests = best('requests')
  rows.push({ label: '单日请求最多', item: requests, value: number(requests.requests), suffix: '次' })
  return rows
})
const selected = ref(peaks.value[0].item.date)
const selectedDay = computed(() => props.report.daily.find(d => d.date === selected.value) ?? peaks.value[0].item)
const span = computed(() => {
  const first = Date.parse(metricStart(props.report))
  const dates = new Map(props.report.daily.map(row => [row.date, row]))
  const metric = 'tokens'
  const top = Math.max(...props.report.daily.map(row => row[metric]), 1)
  return Array.from({ length: Math.round((Date.parse(props.report.end) - first) / 86400000) + 1 }, (_, i) => {
    const date = new Date(first + i * 86400000).toISOString().slice(0, 10)
    const item = dates.get(date)
    return { date, item, height: item ? Math.max(4, 100 * item[metric] / top) : 0 }
  })
})
const index = computed(() => span.value.findIndex(row => row.date === selectedDay.value.date))
function select(event: Event) {
  const control = event.target as HTMLInputElement
  const next = +control.value
  const direction = next < index.value ? -1 : 1
  for (let i = next; span.value[i]; i += direction) {
    if (span.value[i].item) {
      selected.value = span.value[i].date
      break
    }
  }
  control.value = String(index.value)
}
</script>

<template>
  <div class="moments">
    <div class="peaks">
      <button v-for="row in peaks" :key="row.label" :aria-pressed="selected === row.item.date"
        type="button" @click="selected = row.item.date">
        <small>{{ row.label }}</small><strong>{{ row.value }} <span>{{ row.suffix }}</span></strong>
        <small>{{ day(row.item.date) }}</small>
      </button>
    </div>
    <div class="timeline">
      <div class="axis">
        <span>每日 Token</span>
        <span>{{ short(metricStart(report)) }} — {{ short(report.end) }}</span>
      </div>
      <div class="bars">
        <i v-for="bar in span" :key="bar.date" :style="{ height: bar.height + '%' }"
          :class="{ marked: bar.date === selectedDay.date }"></i>
        <input type="range" min="0" :max="span.length - 1" :value="index" @input="select"
          aria-label="滑动查看每日记录" :aria-valuetext="day(selectedDay.date)" />
      </div>
      <label aria-live="polite">
        <select v-model="selected" aria-label="选择活跃日期">
          <option v-for="row in report.daily" :key="row.date" :value="row.date">{{ day(row.date) }}</option>
        </select>
        <span>
          {{ number(selectedDay.tokens) }} Token · {{ number(selectedDay.requests) }} 次请求
        </span>
      </label>
      <p>{{ selectedDay.nightRequests ? `当天凌晨有 ${number(selectedDay.nightRequests)} 次请求` : '当天没有可确认的凌晨记录' }}{{ selectedDay.late ? `，最晚一笔在 ${selectedDay.late}` : '' }}。</p>
    </div>
    <p class="method">北京时间 · 仅统计所选本机记录</p>
  </div>
</template>

<style scoped>
.moments { max-width: 770px; color: #fff8ea; font-variant-numeric: tabular-nums; }
.peaks { display: flex; gap: 10px; margin-block: 28px 18px; }
.peaks button { flex: 1; text-align: left; padding: 12px 8px; border-top: 1px solid #fff2; border-bottom: 1px solid #fff2; }
.peaks button[aria-pressed=true], .peaks button:hover { border-color: #ffd189b3; background: linear-gradient(0deg,#e6b4ff18, transparent); }
.peaks strong { display: block; color: #ffdfa8; margin: 4px 0; font: 400 clamp(23px,2.25vw,38px)/1.3 Georgia,serif; }
.peaks span, .peaks small, .axis { font-size: 13px; color: #e3d8f3; }
.timeline { padding: 18px 22px; border-radius: 18px; border: 1px solid #e5ccff33; background: #130b3296; backdrop-filter: blur(14px); }
.axis, label { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.bars { display: flex; gap: 1px; height: clamp(52px,11dvh,120px); margin: 12px 0 16px; align-items: end; position: relative; border-bottom: 1px solid #d7b4f94d; }
.bars i { flex: 1; min-width: 0; background: linear-gradient(#ccadff,#8d6cca55); border-radius: 4px 4px 0 0; }
.bars i.request-only { position: relative; }
.request-only:not(.marked)::after { content: ''; position: absolute; width: 5px; height: 5px; bottom: 1px; left: 50%; transform: translateX(-50%); border: 1px solid #d6beff; border-radius: 50%; }
.bars i.marked { background: #ffde9c; box-shadow: 0 0 12px #ffc171; position: relative; }
.marked::before { position: absolute; width: 6px; height: 6px; content: ''; left: 50%; top: -6px; transform: translateX(-50%) rotate(45deg); background: #ffde9c; }
.bars input { position: absolute; width: 100%; height: 100%; inset: 0; opacity: 0; cursor: ew-resize; }
.bars:focus-within { outline: 2px solid #ffde9c; }
label { font-size: 15px; }
select { background: #271945; color: #ffdfa8; font-size: 14px; border: 1px solid #ffdaaa50; padding: 6px; border-radius: 8px; }
p { font-size: 14px; margin-top: 10px; line-height: 1.65; color: #e6defc; }
.method { font-size: 12px; color: #d2c5ed; }
@media(max-width:1100px) {
  .peaks { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin-block: 16px; }
  .peaks button { padding: 6px; }
}
@media(max-width:540px) {
  .timeline { padding: 14px; }
  .peaks strong { font-size: 22px; }
  .peaks small, .peaks span { font-size: 12px; }
  label { font-size: 13px; }
}
</style>
