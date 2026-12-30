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
import { portraitId, chaptersOf, day, number, short, two, units, type AnnualReport } from '@/components/annual/report'

import PageVideo from '@/components/annual/PageVideo.vue'
import { firstToken } from '@/components/annual/firstToken'
import { cardRoles, cardRows, downloadCard, renderCard } from '@/components/annual/localCard'
import type { FilmPage } from '@/components/annual/film/types'
const props = defineProps<{ localReport: AnnualReport; offline?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const preview = ref<HTMLDialogElement>()
const portrait = ref(false)
const report = shallowRef(props.localReport)
const totalTokens = computed(() => report.value.totals.tokens)
const totalRequests = computed(() => report.value.totals.requests)
const position = ref(0)
const savedWish = ref<Wish>()
const saving = ref(false)
const saveError = ref('')
const cardRole = shallowRef(cardRoles[0])
const cardCanvas = ref<HTMLCanvasElement>()
const cardActive = ref(false)
const readyRole = ref('')
const cardName = computed(() => props.offline ? '星空' : cardRole.value.name)
let cardRevision = 0
function openCard() {
  preview.value?.showModal()
  cardActive.value = true
}
async function refreshCard() {
  const version = ++cardRevision
  readyRole.value = ''
  saveError.value = ''
  const canvas = cardCanvas.value
  if (!cardActive.value || !report.value || !canvas) return
  const role = props.offline ? undefined : cardRole.value
  try {
    const rendered = await renderCard(report.value, portrait.value, role)
    if (version !== cardRevision || !preview.value?.open) return
    canvas.width = rendered.width
    canvas.height = rendered.height
    const context = canvas.getContext('2d', { alpha: false })
    if (!context) throw Error('Canvas unavailable')
    context.drawImage(rendered, 0, 0)
    readyRole.value = role?.id ?? 'sky'
  } catch {
    if (version === cardRevision) saveError.value = '这张年卡暂时没有画好，请重试。'
  }
}
watch([cardActive, cardRole, portrait, report, () => props.offline], refreshCard, { flush: 'post' })
async function saveLocal() {
  if (saving.value || !readyRole.value || !cardCanvas.value) return
  saving.value = true
  saveError.value = ''
  try { await downloadCard(cardCanvas.value, cardName.value) }
  catch { saveError.value = '年卡保存失败，请重试。' }
  finally { saving.value = false }
}
const firstLight = computed(() => report.value ? firstToken(report.value) : '')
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
const castArt = computed(() => ['cast/sky', ...ending.value.actors.map(actor => `cast/${portraitId(actor.id)}`)])
const scene = computed(() => pages.value[position.value])
const track = computed(() => scene.value ? timing(scene.value, ending.value, wish.value) : { length: 0, cues: [] })
const fading = computed(() => continuous.value && playing.value && elapsed.value > track.value.length - .27 && !audio.speaking())
const id = computed(() => scene.value?.id ?? 'open')
const buffering = ref(false)
const paused = computed(() => buffering.value || (!playing.value && !pageDone.value && !['open', 'end'].includes(id.value)))
const backgrounded = ref(document.hidden)
const filmDialogOpen = ref(false)
const effectsPaused = computed(() => paused.value || pageDone.value || backgrounded.value || cardActive.value || filmDialogOpen.value)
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
  if (['claude', 'glm', 'kimi', 'ernie', 'minimax'].includes(id.value)) return 'left'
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
function canSavePage() {
  return !props.offline
}
function snapshotPage(index: number): FilmPage | undefined {
  const page = pages.value[index]
  if (!page || !canSavePage()) return
  return {
    report: report.value, page, index, count: pages.value.length,
    greeting: '致这一年的你', signature: signature.value, firstLight: firstLight.value,
    totalTokens: totalTokens.value, totalRequests: totalRequests.value, sourceLabel: '本机',
    wish: page.id === 'memory' ? savedWish.value : undefined
  }
}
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
  savedWish.value = value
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
  backgrounded.value = document.hidden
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
    <LetterStage v-if="!offline" :chapter="scene" :side="side" :paused="effectsPaused" :launch="launch" />
    <StarDust :scene="id" :color="scene?.color ?? '#dfbcff'" :paused="effectsPaused" />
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
          <p v-if="firstLight" class="first-light">{{ firstLight }}</p>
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
            <p class="detail small">本机用量 · {{ ((family.tokens / Math.max(1, report.totals.tokens)) * 100).toFixed(2) }}%<template v-if="family.nightDays"> · 凌晨活跃 {{ family.nightDays }} 天</template></p>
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
        <FinaleCast v-else-if="id === 'finale'" :sequence="ending" :time="elapsed" :playing="!effectsPaused" />
        <div v-else class="closing">
          <p class="kicker">2026 · 本机篇 · 尾声</p>
          <h1>明年，星海再见。</h1>
          <p class="line">从 {{ day(report.start) }} 开始，星海记下了你来过的 {{ report.days }} 天。</p>
          <p class="total" :title="number(totalTokens) + ' Token'">{{ units(totalTokens).amount }}{{ units(totalTokens).suffix }} <small>Token</small></p>
          <p class="detail">{{ number(totalTokens) }} Token · {{ number(totalRequests) }} 次请求</p>
          <div class="actions">
            <button class="gold" type="button" @click="openCard">保存年卡</button>
            <PageVideo v-if="!offline" :report="report" :pages="pages" edition="本机篇"
              :make-page="snapshotPage" :allowed="canSavePage" @dialog-change="filmDialogOpen = $event" />
            <button class="soft-btn" type="button" @click="move(1, true)">重播</button>
            <button class="soft-btn" type="button" @click="move(position - 1, true)">再看合影</button>
          </div>
          <div class="guest-notes">
            <p class="guest-hd"><template v-if="offline">切换动画版后可下载视频。</template>本机保存带水印。登录<a href="https://ccapis.xyz/annual-report" target="_blank" rel="noopener noreferrer">官网个人年报</a>并配对上传后，可下载无水印版本。</p>
            <a class="guest-star" href="https://github.com/gaochiyifeng/AI-Token-Report-2026" target="_blank" rel="noopener noreferrer">如果觉得好用，欢迎在 GitHub 上点一颗星 ☆</a>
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
          <p>仪表盘显示全部系列和型号，年卡展示用量最高的五个系列及常用型号。片尾为伙伴合影，配音由 AI 合成。</p>
        </section>
      </div>
    </dialog>
    <dialog v-if="report" ref="preview" class="guest-preview" aria-label="本机年卡预览"
      @click.self="preview?.close()" @close="cardActive = false">
      <header class="guest-tools">
        <h2>年卡设置</h2>
        <div class="card-format" role="group" aria-label="卡片方向">
          <button type="button" :aria-pressed="!portrait" @click="portrait = false">横版</button>
          <button type="button" :aria-pressed="portrait" @click="portrait = true">竖版</button>
        </div>
        <button type="button" class="guest-save" :disabled="saving || !readyRole" @click="saveLocal">
          {{ saving ? '正在保存…' : '保存 PNG' }}
        </button>
        <button type="button" aria-label="关闭预览" class="card-close" @click="preview?.close()">×</button>
      </header>
      <div class="card-studio" :class="{ 'sky-only': offline }">
        <div class="card-stage">
          <canvas ref="cardCanvas" class="guest-card" :class="{ portrait }" :data-role="readyRole"
            :aria-label="`${cardName} · ${portrait ? '竖版' : '横版'}年卡`" role="img" aria-describedby="card-data"></canvas>
          <div id="card-data" class="card-description">
            <p>{{ number(totalTokens) }} Token · {{ number(totalRequests) }} 次请求 · {{ report.days }} 个活跃日</p>
            <div v-for="row in cardRows(report)" :key="row.name" class="guest-row">
              {{ row.name }} {{ row.models[0]?.name }} {{ (100 * row.tokens / Math.max(1, totalTokens)).toFixed(2) }}%
            </div>
            <small>✦ 星海来信 · ccapis.xyz</small>
          </div>
          <p v-if="saveError" role="alert">{{ saveError }} <button type="button" @click="refreshCard">重试</button></p>
          <p v-else-if="!readyRole" role="status">正在绘制年卡…</p>
        </div>
        <section v-if="!offline && cardActive" class="card-picker" aria-labelledby="pick-role">
          <h3 id="pick-role">选择角色 <span aria-live="polite">{{ cardName }}</span></h3>
          <div class="card-roles" role="group" aria-label="年卡角色">
            <button v-for="item in cardRoles" :key="item.id" type="button" :data-card-role="item.id"
              :style="{ '--tint': item.color }" :aria-pressed="item.id === cardRole.id" @click="cardRole = item">
              <span><img :src="`/annual-2026/cast/${item.art}.webp`" alt="" draggable="false" /></span>
              {{ item.name }}
            </button>
          </div>
        </section>
      </div>
      <footer class="card-note">
        <strong>{{ portrait ? '1080 × 1600' : '1600 × 900' }}</strong>
        <span v-if="offline">当前为星空版，切换动画版后可选择角色。</span>
        <span>本机保存带水印，<a href="https://ccapis.xyz/annual-report" target="_blank" rel="noopener noreferrer">官网个人年报</a>可下载无水印版本。</span>
      </footer>
    </dialog>
  </main>
</template>

<style scoped src="./annual-report.css"></style>
<style scoped>
.first-light { color:var(--gold); margin:10px 0 0; font:400 clamp(14px,1.16vw,20px)/1.65 var(--serif); overflow-wrap:anywhere; text-wrap:pretty; animation:first-light-in .65s .26s both }
@keyframes first-light-in { from { opacity:0; transform:translateY(6px) } to { opacity:1; transform:none } }
.closing .actions:has(.film-open) { display:grid; grid-template-columns:max-content max-content; gap:12px; align-items:center; width:fit-content; max-width:100% }
.closing .actions:has(.film-open) .soft-btn { min-height:36px; padding-inline:8px; border:0; background:transparent; color:#eee2ff; font-size:14px }
.closing .actions:has(.film-open) .soft-btn:hover { color:var(--gold) }
@media(max-width:390px), (max-height:700px) { .closing .actions:has(.film-open) { gap:6px 8px; margin-top:16px } }
@media(prefers-reduced-motion:reduce) { .first-light { animation:none } }
.annual-view.offline { background:radial-gradient(ellipse at 76% 27%,#503579 0%,transparent 48%),radial-gradient(ellipse at 20% 94%,#23386b,transparent 50%),#0f0923 }
.offline .paper .sky-wishes { width:min(92%,580px); padding:12px; overflow:auto; max-height:100% }
.sky-wishes h1 { font-size:clamp(24px,4vh,42px); margin-bottom:14px }
.sky-wishes p { display:flex; gap:12px; color:#ebddfe; padding:clamp(4px,1vh,10px); border-bottom:1px solid #f8e7ff20; font-size:clamp(13px,2vh,17px); transition:background .3s }
.sky-wishes b { color:var(--light); min-width:5.4em; font-weight:500 }
.sky-wishes p.current { background:#e4ccff21 }
.annual-view.offline[data-side] .paper { align-items:center; justify-content:center; padding-inline:5vw }
@media(max-width:680px) { .annual-view.offline[data-side] .paper { padding-block:calc(var(--top) + 12px) 16px } }
.guest-link { color:#ded1eb; text-decoration:none; font-size:12px; opacity:.8 }
.guest-link:hover { color:var(--gold) }
.guest-notes { margin-top:clamp(12px,2.5dvh,25px); font-size:14px; line-height:1.7; text-shadow:0 1px 6px #090416 }
.guest-hd { color:#f0e6ff; text-wrap:pretty }
.guest-hd a,.guest-star { color:var(--gold); text-underline-offset:3px }
.guest-hd a { display:inline-block; margin-inline:.25em; white-space:nowrap }
.guest-star { display:inline-block; padding:4px 0; color:#dfcef1; font-size:13px; text-decoration-color:#d1bcec66 }
.guest-hd a:hover,.guest-star:hover { color:white; text-decoration-color:currentColor }
.guest-preview {
  background:radial-gradient(ellipse at 90% 0,#362156,#180f2e 56%); color:#faf2ff;
  padding:clamp(12px,1.6vw,22px); border:1px solid #eedfff3d; border-radius:22px; margin:auto;
  width:min(1150px,96vw); max-width:96vw; max-height:96dvh; overflow:auto; scrollbar-width:thin;
  box-shadow:0 30px 120px #060215a8; font:14px/1.5 "Segoe UI","Microsoft YaHei",sans-serif;
}
.guest-preview::backdrop { background:#050217ce; backdrop-filter:blur(12px) }
.guest-tools,.card-note,.card-picker h3 { display:flex; align-items:center; gap:12px }
.guest-tools { margin-bottom:16px }
.guest-tools h2 { font:500 clamp(18px,2vw,24px)/1.3 var(--serif); margin-right:auto }
.guest-tools button { min-height:34px; border-radius:22px; padding:0 16px }
.card-format { display:flex; padding:3px; background:#0a061e99; border-radius:23px; border:1px solid #fff1 }
.card-format button[aria-pressed=true] { background:#61458c; color:#fff }
.guest-tools .guest-save { color:#301533; background:linear-gradient(100deg,#ffedcc,#ffd18d); font-weight:600; min-height:40px }
.guest-tools .card-close { font-size:23px; width:36px; padding:0; color:#e4d9f5 }
.guest-tools button:hover { filter:brightness(1.15) }
.card-studio { display:grid; grid-template-columns:minmax(0,1fr) clamp(244px,25vw,296px); gap:20px }
.card-studio.sky-only { grid-template-columns:1fr }
.card-stage {
  position:relative; display:grid; place-items:center; min-width:0; overflow:hidden; border-radius:14px;
  background:radial-gradient(ellipse at center,#2b2040,#0a071a); box-shadow:inset 0 0 0 1px #ffffff13;
}
.guest-card { display:block; width:min(100%,calc((96dvh - 160px) * 16 / 9)); height:auto; border-radius:10px }
.guest-card.portrait { width:min(100%,calc((96dvh - 160px) * .675),408px) }
.guest-card[data-role=""] { opacity:0 }
.card-stage>p { position:absolute; padding:12px; background:#140926e8; border-radius:12px }
.card-stage>p button,.card-note a { color:var(--gold); text-underline-offset:3px }
.card-description { position:absolute; width:1px; height:1px; overflow:hidden; clip-path:inset(50%); white-space:nowrap }
.card-picker h3 { justify-content:space-between; margin-bottom:10px; font-size:15px }
.card-picker h3 span { color:var(--gold); font-size:13px }
.card-roles { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:clamp(5px,1dvh,9px) }
.card-roles button {
  position:relative; display:flex; flex-direction:column; align-items:center; justify-content:center;
  gap:3px; padding:5px 0; min-width:0; background:#fff1; border:1px solid #ffffff16; border-radius:13px;
  font-size:13px; line-height:18px; transition:background .18s,border-color .18s;
}
.card-roles button:hover { background:#ffffff20; border-color:#ffffff50 }
.card-roles button[aria-pressed=true] { border-color:var(--tint); background:color-mix(in srgb,var(--tint) 17%,#201331); color:var(--tint) }
.card-roles button[aria-pressed=true]::after { content:'✦'; position:absolute; right:7px; top:4px; font-size:13px }
.card-roles button:first-child { grid-column:1/-1; flex-direction:row; gap:10px; padding:4px 0 }
.card-roles button span {
  display:block; width:clamp(32px,calc(13dvh - 42px),53px); aspect-ratio:1; overflow:hidden; border-radius:50%;
  background:linear-gradient(150deg,#160b28 10%,var(--tint) 160%);
}
.card-roles button img { width:130%; max-width:none; height:auto; margin:0 0 0 -15% }
.card-roles button:first-child img { width:145%; margin-left:-27% }
.card-note { justify-content:space-between; flex-wrap:wrap; margin-top:14px; color:#d5c8e9; font-size:13px }
.card-note strong { font:500 13px/1.5 "Segoe UI",sans-serif; letter-spacing:.04em; white-space:nowrap }
@media(max-width:780px) {
  .card-studio { grid-template-columns:1fr; gap:10px }
  .card-roles { display:flex; padding:3px; overflow-x:auto; scrollbar-width:thin }
  .card-roles button,.card-roles button:first-child { flex:0 0 78px; flex-direction:column; gap:3px }
  .card-roles button span { width:37px }
  .card-picker h3 { margin-bottom:3px }
  .guest-card.portrait { width:min(100%,max(182px,calc((93dvh - 275px) * .675))) }
  .card-note { gap:4px; margin-top:9px; font-size:12px }
  .guest-tools { gap:5px; margin-bottom:10px; flex-wrap:wrap }
  .guest-tools button { padding:0 9px; font-size:13px }
  .guest-tools .card-close { width:26px }
}
@media(max-height:580px) and (min-width:781px) {
  .card-roles button { flex-direction:row; gap:4px; padding:7px 0; font-size:12px }
  .card-roles button span { display:none }
  .card-roles button[aria-pressed=true]::after { display:none }
}
@media(max-width:480px) {
  .guest-notes { font-size:13px }
  .guest-star { font-size:12px }
  .closing:has(.guest-notes) .actions { gap:6px }
  .closing:has(.guest-notes) .actions button { min-height:40px; padding-inline:12px; font-size:13px }
}
@media(max-height:760px) and (orientation:portrait) {
  .annual-view[data-scene=end] .paper { padding-block:clamp(130px,29dvh,216px) 12px; background:linear-gradient(transparent 25%,#0e062886 44%,#100923 83%) }
  .closing h1 { margin-top:4px; font-size:26px }
  .closing .line { font-size:14px; margin-top:6px; line-height:1.6 }
  .closing .total { margin:14px 0 6px }
  .guest-notes { margin-top:7px; line-height:1.5 }
  .closing .actions:has(.film-open) { margin-top:12px; gap:5px }
}
@media(max-height:540px) and (orientation:landscape) {
  .annual-view[data-scene=end] .viewer { grid-row:2; grid-column:1 }
  .annual-view[data-scene=end] .paper { padding-block:6px; justify-content:center; background:linear-gradient(90deg,#100923af,transparent 75%) }
  .annual-view[data-scene=end] .paper .closing { width:min(100%,620px) }
  .closing h1 { margin-top:0; font-size:24px }
  .closing .line,.closing .detail { font-size:13px; margin-top:0 }
  .closing .total { font-size:28px; margin:4px 0 }
  .closing .actions:has(.film-open),.guest-notes { margin-top:6px; gap:6px; font-size:13px }
  .closing .actions button { min-height:34px; height:36px; font-size:13px; padding-inline:14px }
  .closing .actions :deep(.annual-save button) { height:36px; padding-inline:14px; font-size:13px }
  .guest-notes { line-height:1.5 }
}
@media(max-height:540px) and (min-width:620px) and (orientation:landscape) {
  .closing .actions:has(.film-open) { display:flex; gap:9px }
}
@media(max-width:680px) { .guest-link { position:absolute; top:calc(var(--top) + 1px); left:var(--margin); font-size:11px } }

.sound-setting { display:flex; align-items:center; justify-content:space-between; margin:0 0 12px; width:100%; background:#50377280; border-radius:14px; padding:10px 14px }
.sound-setting span { font-size:13px; color:#eadcff }
.sound-setting[aria-pressed=true],.sound-setting[aria-pressed=true] span { background:#ffdda0; color:#24142a }
</style>
