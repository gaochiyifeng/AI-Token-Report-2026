<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import ModelOrbits from '@/components/annual/ModelOrbits.vue'
import FinaleCast from '@/components/annual/FinaleCast.vue'
import { soundtrack } from '@/components/annual/annualAudio'
import { provideIllustrations } from '@/components/annual/illustrations'
import { ensemble, timing, wishes, type Wish } from '@/components/annual/score'
import StarDust from '@/components/annual/StarDust.vue'
import AnnualMoments from '@/components/annual/AnnualMoments.vue'
import LetterStage from '@/components/annual/LetterStage.vue'
import { chaptersOf, day, number, short, two, units, type AnnualReport } from '@/components/annual/report'

const props = defineProps<{ localReport: AnnualReport; offline?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const preview = ref<HTMLDialogElement>()
const portrait = ref(false)
const report = shallowRef(props.localReport)
const totalTokens = computed(() => report.value.totals.tokens)
const totalRequests = computed(() => report.value.totals.requests)
const position = ref(0)
const viewer = ref<HTMLElement>()
const menu = ref<HTMLDialogElement>()
const panel = ref<'toc' | 'source'>('toc')
const playing = ref(false)
const continuous = ref(false)
const pageDone = ref(false)
const wish = ref<Wish>()
const launch = ref(0)
const muted = ref(false)
const voiceOnly = ref(false)
const elapsed = ref(0)
const film = ref<HTMLVideoElement>()
const filmReady = ref(false)
const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
const audio = soundtrack(undefined, props.offline)
const pages = computed(() => report.value ? chaptersOf(report.value) : [])
const ending = computed(() => report.value ? ensemble(report.value) : { actors: [], cues: [], length: 0 })
const art = provideIllustrations()
const castArt = computed(() => ['cast/sky', ...ending.value.actors.map(actor => `cast/${actor.id}`)])
const scene = computed(() => pages.value[position.value])
const track = computed(() => scene.value ? timing(scene.value, ending.value, wish.value) : { length: 0, cues: [] })
const fading = computed(() => continuous.value && playing.value && elapsed.value > track.value.length - .27 && !audio.speaking())
const id = computed(() => scene.value?.id ?? 'open')
const buffering = ref(false)
const paused = computed(() => buffering.value || (!playing.value && !pageDone.value && !['open', 'end'].includes(id.value)))
const playLabel = computed(() => playing.value ? '暂停播放' : pageDone.value ? '重播本页' :
  id.value === 'end' ? '从头播放' : id.value === 'open' ? '开始播放' : '继续播放')
const family = computed(() => scene.value?.family)
const chart = computed(() => pages.value.findIndex(p => p.id === 'orbits'))
const prefix = '本机'
const signature = computed(() => {
  const r = report.value
  if (!r) return ''
  if (!r.families.length && r.totals.requests) return `还记得 ${day(r.start)} 吗？那天，我们第一次相遇。`
  if (!r.families.length) return '有些数字已经散去，相遇的日子还在。'
  return `这一年，你与 ${r.families.length} 个模型系列相遇，留下了 ${number(r.totals.tokens)} Token。`
})
const side = computed(() => {
  if (['claude', 'glm', 'kimi', 'ernie'].includes(id.value)) return 'left'
  if (['deepseek', 'orbits', 'finale'].includes(id.value)) return 'center'
  return 'right'
})
const familyNote = computed(() => {
  const f = family.value
  if (!f) return ''
  const leader = f.models[0]?.name
  if (f.requests === 1 && f.firstDate && !f.late) return `${day(f.firstDate)} · ${leader || f.name}`
  if (f.late) return `${day(f.lateDate)} ${f.late}，还有一笔 ${f.name} 调用。`
  if (f.peakDate && f.peakTokens && f.days > 1) return `${day(f.peakDate)} 用量最高，当天有 ${number(f.peakTokens)} Token。`
  if (f.models.length > 1) return `${f.models.length} 个型号里，${leader} 的 Token 用量最高。`
  return leader ? `这封信由 ${leader} 寄出。` : ''
})
let clock = 0
let entering = false
let hold = 0
let lastSeek = -1
function openPanel(which: 'toc' | 'source') {
  pause()
  panel.value = which
  menu.value?.showModal()
}
function close() {
  pause()
  emit('close')
}
function move(at: number, autoplay = true) {
  if (!pages.value[at]) return
  cancelAnimationFrame(clock)
  film.value?.pause()
  filmReady.value = false
  buffering.value = false
  lastSeek = -1
  menu.value?.close()
  wish.value = undefined
  pageDone.value = false
  position.value = at
  entering = true
  elapsed.value = 0
  if (id.value === 'end') {
    playing.value = false
    audio.finish()
  } else if (autoplay && at > 0 && !document.hidden) play()
  else pause()
  void nextTick(() => {
    if (viewer.value) viewer.value.scrollTop = 0
    if (!continuous.value || !autoplay) viewer.value?.focus({ preventScroll: true })
  })
}
function syncFilm() {
  const video = film.value
  if (!video || id.value !== 'arrival' || reduce.matches || buffering.value) return
  if (video.readyState >= 2) {
    filmReady.value = true
    // A non-range origin can report a fully buffered file with a zero-length
    // seekable interval. Seeking there triggers an endless canplay/seek loop.
    const t = elapsed.value
    if (!video.seeking && t - lastSeek > .8 && Math.abs(video.currentTime - t) > .26 &&
        video.seekable.length && video.seekable.end(video.seekable.length - 1) >= t) {
      lastSeek = t
      video.currentTime = t
    }
  }
  if (playing.value && video.paused && !video.ended) void video.play().catch(() => { filmReady.value = false })
}
function tick() {
  if (!playing.value) return
  if (buffering.value) {
    const video = film.value
    const waiting = audio.voicePending(track.value.cues) ||
      (id.value === 'finale' && !art.ready(castArt.value)) ||
      (id.value === 'arrival' && video && !video.error && video.readyState < 2)
    if (performance.now() - hold < 3200 && waiting) {
      clock = requestAnimationFrame(tick)
      return
    }
    buffering.value = false
    startClock()
    return
  }
  const t = audio.time()
  // Wait for the actual last voice, including after pause/resume. Bound the
  // wait if a browser loses an ended event after the audio has been rendered.
  if (t >= track.value.length && (!audio.speaking() || t >= track.value.length + 1.5)) {
    if (continuous.value) move(position.value + 1, true)
    else {
      elapsed.value = track.value.length
      playing.value = false
      pageDone.value = true
      film.value?.pause()
      audio.rest()
    }
    return
  }
  if (t - elapsed.value >= .03) elapsed.value = t
  clock = requestAnimationFrame(tick)
}
function play() {
  cancelAnimationFrame(clock)
  pageDone.value = false
  playing.value = true
  audio.prepareVoice(track.value.cues)
  const waitForCast = !props.offline && id.value === 'finale' && !art.ready(castArt.value)
  const waitForIntro = !props.offline && id.value === 'arrival' && elapsed.value === 0
  buffering.value = waitForIntro || waitForCast || audio.voicePending(track.value.cues)
  if (buffering.value) {
    hold = performance.now()
    if (waitForIntro) audio.pause()
    else audio.rest()
    clock = requestAnimationFrame(tick)
  } else startClock()
}
function startClock() {
  audio.play(id.value, track.value.cues, elapsed.value, entering)
  entering = false
  void nextTick(syncFilm)
  clock = requestAnimationFrame(tick)
}
function pause() {
  cancelAnimationFrame(clock)
  buffering.value = false
  playing.value = false
  film.value?.pause()
  audio.pause()
}
function toggleMute() {
  muted.value = !muted.value
  if (!muted.value) audio.prepare()
  audio.mute(muted.value)
}
function toggleVoiceOnly() {
  voiceOnly.value = !voiceOnly.value
  audio.isolate(voiceOnly.value)
}
function readHere() {
  continuous.value = false
}
function togglePlay() {
  if (playing.value) return pause()
  if (id.value === 'end' || id.value === 'open') return move(1, true)
  if (pageDone.value) return move(position.value, true)
  play()
}
function toggleContinuous() {
  continuous.value = !continuous.value
  if (continuous.value && pageDone.value) move(position.value + 1)
}
function chooseWish(value: Wish) {
  if (id.value !== 'memory') return
  wish.value = value
  launch.value++
  entering = false
  elapsed.value = 0
  play()
}
watch(scene, chapter => {
  if (props.offline || !chapter || chapter.id === 'open') return
  const next = pages.value.slice(position.value + 1, position.value + 3)
  for (const page of next) {
    void art.preload(page.art)
    if (page.art === 'deepseek') {
      for (const layer of ['sea', 'rider', 'foam']) void art.preload(`whale-${layer}`)
    }
  }
  if (chapter.id === 'arrival' || next.some(p => p.id === 'orbits' || p.id === 'finale')) {
    for (const name of castArt.value) void art.preload(name)
  }
})
function visibility() {
  if (document.hidden) pause()
}
function keys(event: KeyboardEvent) {
  if (event.defaultPrevented || event.ctrlKey || event.altKey || event.metaKey || menu.value?.open ||
      document.querySelector('[aria-modal="true"], dialog[open]')) return
  if ((event.target as HTMLElement)?.closest('input,select,textarea,[contenteditable],.model-orbits')) return
  if (event.key === 'Escape') return close()
  if (!report.value) return
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
    event.preventDefault()
    move(position.value + (event.key === 'ArrowRight' ? 1 : -1))
  } else if (event.code === 'Space' && !(event.target as HTMLElement)?.closest('button,a')) {
    event.preventDefault()
    if (pageDone.value) move(position.value + 1)
    else togglePlay()
  }
}
let start: Touch | undefined
function touch(event: TouchEvent) {
  const ignore = (event.target as HTMLElement).closest('button,.letter,.model-orbits,.moments,select,input,textarea')
  start = !ignore && event.touches.length === 1 ? event.touches[0] : undefined
}
function swipe(event: TouchEvent) {
  if (!start || event.touches.length) return
  const dx = event.changedTouches[0].clientX - start.clientX
  const dy = event.changedTouches[0].clientY - start.clientY
  if (Math.abs(dx) > Math.max(65, 1.8 * Math.abs(dy))) move(position.value + (dx > 0 ? -1 : 1))
  start = undefined
}
onMounted(() => {
  window.addEventListener('keydown', keys)
  document.addEventListener('visibilitychange', visibility)
})
onBeforeUnmount(() => {
  pause()
  audio.dispose()
  window.removeEventListener('keydown', keys)
  document.removeEventListener('visibilitychange', visibility)
})
</script>

<template>
  <main class="annual-view" :class="{ offline }" :data-scene="id" :data-side="side" :data-playing="playing" :data-paused="paused"
    :data-wish="wish" :data-rest="pageDone" :data-continuous="continuous"
    :style="{ '--accent': scene?.color ?? '#dfbcff' }" lang="zh-CN">
    <LetterStage v-if="!offline" :chapter="scene" :side="side" :paused="paused" :launch="launch" />
    <StarDust :scene="id" :color="scene?.color ?? '#dfbcff'" :paused="paused" />
    <video v-if="!offline && report && (id === 'open' || id === 'arrival') && !reduce.matches" ref="film" class="arrival-film"
      :class="{ shown: id === 'arrival' && filmReady }" preload="auto" muted playsinline disablepictureinpicture
      src="/annual-2026/arrival.mp4" aria-hidden="true" @canplay="syncFilm" @timeupdate="syncFilm" />
    <header class="bar">
      <div class="brand"><span aria-hidden="true">✦</span> 星海来信</div>
      <a class="guest-link" href="https://ccapis.xyz/" target="_blank" rel="noopener noreferrer">ccapis.xyz</a>
      <div class="spacer"></div>
      <template v-if="report">
        <button v-if="chart >= 0" class="quick" type="button" @click="move(chart)">仪表盘</button>
        <button type="button" class="continuous" aria-label="连续播放" :aria-pressed="continuous"
          :title="continuous ? '切换为逐页停留' : '开启连续播放'" @click="toggleContinuous">连播</button>
        <button v-if="!offline" type="button" :aria-label="muted ? '开启声音' : '静音'" :title="muted ? '开启声音' : '静音'" @click="toggleMute">
          <svg viewBox="0 0 24 24"><path d="M3 9h4l5-4v14l-5-4H3Z" />
            <path :d="muted ? 'm16 10 5 5m0-5-5 5' : 'M16 8q4 4 0 8m3-11q7 7 0 14'" /></svg>
        </button>
        <button type="button" aria-label="章节目录" title="章节目录" @click="openPanel('toc')">
          <svg viewBox="0 0 24 24"><path d="M4 6h1m4 0h11M4 12h1m4 0h11M4 18h1m4 0h8" /></svg>
          <span>目录</span>
        </button>
        <button type="button" :aria-label="playLabel" :title="playLabel" @click="togglePlay">
          <svg viewBox="0 0 24 24"><path :d="playing ? 'M8 5v14M16 5v14' : pageDone ? 'M3 11a9 9 0 1 1 2 7M3 4v7h7' : 'M7 4l13 8-13 8Z'" /></svg>
          <span>{{ playing ? '暂停' : playLabel }}</span>
        </button>
      </template>
      <button type="button" class="exit" title="关闭" aria-label="关闭" @click="close">
        <svg viewBox="0 0 24 24"><path d="m6 6 12 12M18 6 6 18" /></svg>
      </button>
    </header>

    <div ref="viewer" class="viewer" :class="{ fading }" tabindex="-1" @touchstart.passive="touch" @touchend.passive="swipe"
      @touchcancel="start = undefined">
      <article v-if="report && scene" :key="id" class="paper">
        <div v-if="id === 'open'" class="opening">
          <p class="salutation">致这一年的你</p>
          <h1><em>2026</em>年度 Token 报告</h1>
          <p class="line">{{ signature }}</p>
          <div class="actions">
            <button type="button" class="gold" aria-label="拆开来信" @click="move(1, true)">拆开来信 <span aria-hidden="true">⟶</span></button>
          </div>
          <p class="sound-note">{{ continuous ? '拆信后连续播放' : '每页讲完后，点下一页继续' }} · {{ offline ? '星空文字版' : '原创配乐与 AI 合成配音' }}</p>
        </div>
        <div v-else-if="id === 'arrival'" class="prologue" :class="{ captioned: filmReady }">
          <h1 v-if="buffering" key="load" class="preparing">正在拆信…</h1>
          <h1 v-else-if="elapsed < 3.15" key="hello">嗨，好久不见。</h1>
          <h1 v-else-if="elapsed < 6.88" key="gift">有一封来自星海的信，<br />送给你。</h1>
          <h1 v-else key="title">星海来信</h1>
          <button type="button" class="soft-btn" @click="move(2)">{{ pageDone ? '翻开第一封信' : '跳过片头' }}</button>
        </div>
        <div v-else-if="family" class="encounter">
          <div class="portrait-title">
            <p class="kicker">{{ prefix }} · 第 {{ two(position - 1) }} 封回信</p>
            <h1>{{ family.name === 'GPT' ? 'ChatGPT' : family.name }}</h1>
            <p class="voice">{{ track.cues[0]?.text || scene.line }}</p>
            <p v-if="family.firstDate && family.firstDate !== report.detailStart && family.days > 1 && id === 'claude'" class="folio">
              {{ short(family.firstDate) }} <span></span> {{ short(family.lastDate || family.firstDate) }}
            </p>
          </div>
          <div class="tally">
            <p class="quantity" :title="number(family.tokens) + ' Token'"><strong>{{ units(family.tokens).amount }}</strong> {{ units(family.tokens).suffix }} Token</p>
            <p v-if="family.tokens >= 1e3" class="precise">{{ number(family.tokens) }} Token</p>
            <p v-if="position === 2 && report.families.length > 1 && family.tokens > report.families[1].tokens" class="detail">{{ scene.line }}</p>
            <p v-if="family.approximateDays" class="story">至少 {{ family.days }} 个活跃日 · {{ number(family.requests) }} 次请求</p>
            <p v-else-if="id === 'claude'" class="story"><b>{{ family.days }}</b> 天，相遇了 <b>{{ number(family.requests) }}</b> 次。</p>
            <p v-else-if="id === 'gemini'" class="story">{{ family.days }} 天的相遇，连成了 <b>{{ number(family.requests) }}</b> 个光点。</p>
            <p v-else-if="id === 'qwen'" class="story"><b>{{ number(family.requests) }}</b> 次请求 · <b>{{ family.models.length }}</b> 个型号 <template v-if="!family.firstDate || family.days === 1">· {{ family.days }} 天</template></p>
            <p v-else-if="id === 'kimi' || id === 'ernie'" class="story"><b>{{ number(family.requests) }}</b> 次请求，落在了 <b>{{ family.days }}</b> 个日子里。</p>
            <p v-else class="story"><b>{{ family.days }}</b> 个活跃日 <i>✦</i> <b>{{ number(family.requests) }}</b> 次请求</p>
            <p v-if="family.late && family.peakDate && family.peakTokens && family.days > 1 && ['gpt','glm','mimo'].includes(id)" class="detail">
              {{ day(family.peakDate) }} 用量最高，达到 {{ number(family.peakTokens) }} Token。
            </p>
            <p class="detail">{{ familyNote }}</p>
            <p class="detail small">本机用量 · {{ ((family.tokens / report.totals.tokens) * 100).toFixed(2) }}%<template v-if="family.nightDays"> · 凌晨活跃 {{ family.nightDays }} 天</template></p>
          </div>
        </div>
        <div v-else-if="id === 'orbits'" class="orbits">
          <h1>{{ track.cues[0]?.text }}</h1>
          <p class="source">2026 年本机用量 · {{ number(report.totals.tokens) }} Token</p>
          <ModelOrbits :offline="offline" :families="report.families" :scope="report.scope"
            :total-tokens="report.totals.tokens" :detail-start="report.detailStart" :end="report.end" @interact="readHere" />
        </div>
        <div v-else-if="id === 'moments'" class="highlights">
          <p class="kicker">{{ prefix }} · 年度高光</p>
          <h1>{{ track.cues[0]?.text }}</h1>
          <AnnualMoments :report="report" @pointerdown="readHere" @keydown="readHere" />
        </div>
        <div v-else-if="id === 'memory'" class="memories">
          <p class="kicker">给 2027 的一封信</p>
          <h1>明年，想和我们<br /><span>一起做点什么？</span></h1>
          <div class="wishes" role="group" aria-label="选一个心愿">
            <button v-for="choice in wishes" :key="choice.id" type="button"
              :aria-pressed="wish === choice.id" @click="chooseWish(choice.id)">{{ choice.label }}</button>
          </div>
          <div class="reply" aria-live="polite">
            <p v-if="wish" :key="wish">{{ track.cues[0]?.text }}</p>
            <button type="button" @click="move(position + 1)">{{ wish ? '去看大家的回信' : '跳过，去看回信' }} <span aria-hidden="true">⟶</span></button>
          </div>
        </div>
        <div v-else-if="id === 'footprints'" class="footprints">
          <p class="kicker">从 {{ day(report.start) }} 开始</p>
          <h1>星海记得这 {{ report.days }} 天</h1>
          <p class="line">早期只保留了活跃日期，无法还原当时的用量、型号和费用。</p>
          <ul><li v-for="date in report.activeDates" :key="date">✦ {{ short(date) }}</li></ul>
        </div>
        <div v-else-if="id === 'finale' && buffering" class="prologue">
          <h1 class="preparing">星光正在汇聚…</h1>
        </div>
        <div v-else-if="offline && id === 'finale'" class="sky-wishes">
          <h1>写给明年的你</h1>
          <p v-for="(actor, i) in ending.actors" :key="actor.id" :style="{ '--light': actor.color }"
            :class="{ current: elapsed >= ending.cues[i].at && elapsed < ending.cues[i].at + ending.cues[i].duration }">
            <b>{{ actor.name }}</b> {{ ending.cues[i].text }}
          </p>
        </div>
        <FinaleCast v-else-if="id === 'finale'" :sequence="ending" :time="elapsed" :playing="!paused" />
        <div v-else class="closing">
          <p class="kicker">2026 · 本机篇 · 尾声</p>
          <h1>明年，星海再见。</h1>
          <p class="line">从 {{ day(report.start) }} 开始，星海记下了你来过的 {{ report.days }} 天。</p>
          <p class="total" :title="number(totalTokens) + ' Token'">{{ units(totalTokens).amount }}{{ units(totalTokens).suffix }} <small>Token</small></p>
          <p class="detail">{{ number(totalTokens) }} Token · {{ number(totalRequests) }} 次请求</p>
          <div class="actions">
            <button class="gold" type="button" @click="preview?.showModal()">预览年卡</button>
            <button class="soft-btn" type="button" @click="move(1, true)">重播</button>
            <button class="soft-btn" type="button" @click="move(position - 1, true)">再看合影</button>
          </div>
        </div>
      </article>
    </div>

    <footer v-if="report" class="foot">
      <div class="number" aria-live="polite">{{ two(position + 1) }} <small>/ {{ two(pages.length) }}</small><span>{{ scene?.label }}</span></div>
      <div class="steps">
        <button v-for="(page, i) in pages" :key="page.id" type="button" :aria-label="`第 ${i+1} 页，${page.label}`"
          :style="{ '--tint': page.color }" :class="{ done: i <= position, here: i === position }"
          :title="page.label" :aria-current="i === position ? 'step' : undefined" @click="move(i)"></button>
      </div>
      <button type="button" class="source-btn" aria-label="统计说明" @click="openPanel('source')">
        统计说明
      </button>
      <button type="button" class="arrow" :disabled="!position" aria-label="上一页" @click="move(position - 1)">
        <svg viewBox="0 0 24 24"><path d="M20 12H4m7-7-7 7 7 7" /></svg>
      </button>
      <button v-if="position < pages.length - 1" type="button" class="arrow next" aria-label="下一页" @click="move(position + 1)">
        <span v-if="pageDone">下一页</span>
        <svg viewBox="0 0 24 24"><path d="M4 12h16m-7-7 7 7-7 7" /></svg>
      </button>
      <button v-else type="button" class="soft-btn" @click="close">完成</button>
    </footer>

    <dialog ref="menu" class="sheet" :aria-label="panel === 'toc' ? '章节目录' : '统计说明'" @click.self="menu?.close()">
      <div v-if="report" class="inside">
        <header><h2>{{ panel === 'toc' ? '章节目录' : '统计说明' }}</h2>
          <button type="button" aria-label="关闭窗口" @click="menu?.close()">×</button>
        </header>
        <template v-if="panel === 'toc'">
          <button v-if="!offline" type="button" class="sound-setting" aria-label="只听人声" :aria-pressed="voiceOnly" @click="toggleVoiceOnly">
            只听人声 <span>{{ voiceOnly ? '已开启' : '关闭配乐与音效' }}</span>
          </button>
          <button v-for="(p, i) in pages" :key="p.id" type="button" class="jump" :style="{ '--tint': p.color }"
            :aria-current="i === position ? 'page' : undefined" @click="move(i)">
            <small>{{ two(i+1) }}</small>{{ p.label }}<span>{{ i === position ? '正在阅读' : '↗' }}</span>
          </button>
        </template>
        <section v-else class="explain">
          <p>本机篇 · {{ day(report.start) }} 至 {{ day(report.end) }}，共 {{ report.days }} 个活跃日。</p>
          <p>所选记录共 {{ number(report.totals.requests) }} 次请求、{{ number(report.totals.tokens) }} Token，含输入、输出和缓存。用量只在本机汇总。</p>
          <p>按北京时间统计。凌晨为 00:00 至 05:00 前，只有具体时刻的请求才计入凌晨活动。日归档可能缺少逐次明细。</p>
          <p>仪表盘显示全部系列和型号，年卡预览展示用量最高的五个系列及常用型号。片尾为全员合影，配音由 AI 合成。</p>
        </section>
      </div>
    </dialog>
    <dialog v-if="report" ref="preview" class="guest-preview" aria-label="本机年卡预览" @click.self="preview?.close()">
      <div class="guest-tools">
        <button type="button" :aria-pressed="!portrait" @click="portrait = false">横版</button>
        <button type="button" :aria-pressed="portrait" @click="portrait = true">竖版</button>
        <button type="button" @click="preview?.close()">关闭预览</button>
      </div>
      <section :class="['guest-card', { portrait }]">
        <small>✦ 星 海 来 信  / 2 0 2 6</small>
        <h2>{{ units(totalTokens).amount }}{{ units(totalTokens).suffix }} <small>Token</small></h2>
        <p>{{ number(totalTokens) }} Token · {{ number(totalRequests) }} 次请求 · {{ report.days }} 天</p>
        <div v-for="row in report.families.slice(0, 5)" :key="row.name" class="guest-row">
          <b>{{ row.name }}</b><span>{{ row.models[0]?.name }}</span><em>{{ (100 * row.tokens / totalTokens).toFixed(2) }}%</em>
        </div>
        <small>本机篇 · ccapis.xyz</small>
      </section>
    </dialog>
  </main>
</template>

<style scoped src="./annual-report.css"></style>
<style scoped>
.annual-view.offline,.offline .guest-card,.offline .guest-card.portrait { background:radial-gradient(ellipse at 76% 27%,#503579 0%,transparent 48%),radial-gradient(ellipse at 20% 94%,#23386b,transparent 50%),#0f0923 }
.offline .guest-card.portrait { justify-content:center }
.offline .paper .sky-wishes { width:min(92%,580px); padding:12px; overflow:auto; max-height:100% }
.sky-wishes h1 { font-size:clamp(24px,4vh,42px); margin-bottom:14px }
.sky-wishes p { display:flex; gap:12px; color:#ebddfe; padding:clamp(4px,1vh,10px); border-bottom:1px solid #f8e7ff20; font-size:clamp(13px,2vh,17px); transition:background .3s }
.sky-wishes b { color:var(--light); min-width:5.4em; font-weight:500 }
.sky-wishes p.current { background:#e4ccff21 }
.annual-view.offline[data-side] .paper { align-items:center; justify-content:center; padding-inline:5vw }
@media(max-width:680px) { .annual-view.offline[data-side] .paper { padding-block:calc(var(--top) + 12px) 16px } }
.guest-link { color:#ded1eb; text-decoration:none; font-size:12px; opacity:.8 }
.guest-link:hover { color:var(--gold) }
.guest-preview { background:#100923; color:#faf2ff; padding:12px; border:1px solid #eedfff55; border-radius:20px; margin:auto; max-width:98vw; max-height:95dvh; overflow:auto }
.guest-preview::backdrop { background:#050217dd; backdrop-filter:blur(10px) }
.guest-tools { display:flex; gap:16px; margin:4px 8px 15px; font-size:14px }
.guest-tools [aria-pressed=true],.guest-row em { color:var(--gold) }
.guest-tools button:last-child { margin-left:auto }
.guest-card { padding:clamp(16px,4vw,38px); width:min(740px,89vw); min-height:380px; border-radius:14px; background:linear-gradient(90deg,#120931f7,#1c1133b8 61%,#39174330),url('/annual-2026/host.webp') center/cover; font-variant-numeric:tabular-nums; font-size:14px; display:flex; flex-direction:column; justify-content:center; gap:10px }
.guest-card.portrait { width:min(400px,89vw); min-height:570px; justify-content:flex-end; background:linear-gradient(0deg,#0c0325,#1a0d32 30%,#211138cd 50%,transparent 82%),url('/annual-2026/host.webp') 91% top/auto 72% no-repeat }
.guest-card h2 { color:#ffe5b6; font:400 clamp(38px,6vw,60px)/1.12 var(--serif) }
.guest-card h2 small { font-size:.45em }
.guest-card p { font-size:13px; margin-bottom:8px }
.guest-row { display:flex; align-items:center; gap:10px; max-width:385px; border-bottom:1px solid #ede0fd33; padding-bottom:5px }
.guest-row span { flex:1; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; font-size:12px; color:#e4cfee }
.guest-row em { font-style:normal }
.guest-card>small { font-size:12px; color:#f1deff; letter-spacing:.12em }
.guest-card>small:last-child { margin-top:12px; align-self:flex-end }
@media(max-width:680px) { .guest-link { position:absolute; top:calc(var(--top) + 1px); left:var(--margin); font-size:11px } }

.sound-setting { display:flex; align-items:center; justify-content:space-between; margin:0 0 12px; width:100%; background:#50377280; border-radius:14px; padding:10px 14px }
.sound-setting span { font-size:13px; color:#eadcff }
.sound-setting[aria-pressed=true],.sound-setting[aria-pressed=true] span { background:#ffdda0; color:#24142a }
</style>
