<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { two, type AnnualReport, type Chapter } from './report'
import { useIllustration } from './illustrations'
import type { FilmPage } from './film/types'

const props = defineProps<{
  report: AnnualReport
  pages: Chapter[]
  edition: string
  makePage: (index: number) => FilmPage | undefined
  allowed: () => boolean
}>()
const emit = defineEmits<{ dialogChange: [active: boolean] }>()
const illustration = useIllustration()
const picker = ref<HTMLDialogElement>()
const progress = ref(-1)
const chosen = ref(-1)
const error = ref('')
const url = ref('')
const file = ref('')
let job: AbortController | undefined
function clear() {
  job?.abort()
  job = undefined
  progress.value = chosen.value = -1
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = file.value = error.value = ''
}
function close() {
  picker.value?.close()
  emit('dialogChange', false)
  clear()
}
watch([() => props.report, () => props.edition], close, { flush: 'sync' })
onBeforeUnmount(close)
function open() {
  if (!props.allowed() || !picker.value) return
  picker.value.showModal()
  emit('dialogChange', true)
}
function save() {
  if (!props.allowed()) return close()
  if (!url.value) return
  const link = document.createElement('a')
  link.download = file.value
  link.href = url.value
  document.body.appendChild(link)
  try { link.click() } finally { link.remove() }
}
async function start(index: number) {
  if (job || !props.allowed()) return
  const page = props.makePage(index)
  if (!page) return
  clear()
  const controller = new AbortController()
  const { signal } = controller
  job = controller
  progress.value = 0
  chosen.value = index
  const name = Array.from(page.page.label.replace(/[\\/:*?"<>|\p{Cc}\p{Cf}]/gu, '').trim()).slice(0,32).join('')
  try {
    const { makeFilm } = await import('./film/encode')
    signal.throwIfAborted()
    const result = await makeFilm(page, signal, value => {
      if (signal.aborted) return
      if (!props.allowed()) return close()
      progress.value = value
    })
    if (signal.aborted || !props.allowed()) return
    file.value = `星海来信-2026-${props.edition}-${two(index+1)}-${name}.${result.type === 'video/mp4' ? 'mp4' : 'webm'}`
    url.value = URL.createObjectURL(result)
    save()
  } catch (e) {
    if (!signal.aborted) {
      error.value = e instanceof Error && e.name === 'NotSupportedError'
        ? '当前浏览器无法编码本页，请用桌面版 Chrome 或 Edge 打开。'
        : '视频生成失败，请检查素材加载情况后重试。'
      console.warn('Annual film export failed', e instanceof Error ? e.name : 'Error')
    }
  } finally {
    if (job === controller) {
      job = undefined
      progress.value = -1
    }
  }
}
</script>

<template>
  <button type="button" class="film-open" aria-haspopup="dialog" @click.stop="open">
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 4h13v12H7zM4 8v11h12M12 8l4 2-4 2z"/></svg>分页下载
  </button>
  <Teleport to="body">
    <dialog ref="picker" class="film-picker" aria-labelledby="film-title" @click.self="close" @cancel.prevent="close">
      <section>
        <header>
          <div><h2 id="film-title">分页下载</h2><p>{{ edition }} · 共 {{ pages.length }} 页</p></div>
          <button type="button" title="关闭" aria-label="关闭分页下载" @click="close">×</button>
        </header>
        <div v-if="chosen < 0" class="select-page">
          <p class="hint">选一页，下载独立视频。保留该页动画、字幕和原声。本机下载带水印。</p>
          <div class="film-grid">
            <button v-for="(page, i) in pages" :key="page.id" class="film-tile" type="button" :data-export="page.id"
              :aria-label="`下载第 ${i+1} 页，${page.label}视频`" @click="start(i)">
              <img :src="illustration(page.id === 'finale' ? 'cast/sky' : page.art)" alt="" />
              <span><small>{{ two(i+1) }}</small><b>{{ page.label }}</b></span>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5"/></svg>
            </button>
          </div>
          <p class="format">优先保存为 MP4，部分浏览器使用 WebM。</p>
        </div>
        <div v-else class="film-result">
          <h3>{{ two(chosen+1) }}&#x3000;{{ pages[chosen]?.label }}</h3>
          <video v-if="url" controls playsinline preload="metadata" :src="url" aria-label="所选章节视频预览"></video>
          <template v-else-if="progress >= 0">
            <progress :value="progress" max="100" aria-label="生成进度"></progress>
            <p role="status">正在本机生成视频 · {{ progress }}%</p>
          </template>
          <p v-if="error" role="alert">{{ error }}</p>
          <p v-if="url" role="status">已生成 {{ file.endsWith('mp4') ? 'MP4' : 'WebM' }}，如未自动下载，可再次保存。</p>
          <div>
            <button type="button" @click="clear">{{ progress >= 0 ? '取消生成' : '返回选页' }}</button>
            <button v-if="url" type="button" class="primary" @click="save">再次保存</button>
            <button v-if="error" type="button" class="primary" @click="start(chosen)">重试</button>
          </div>
        </div>
      </section>
    </dialog>
  </Teleport>
</template>

<style scoped>
.film-open,.film-picker button { cursor:pointer; color:inherit; font:inherit; appearance:none; background:none; border:none }
button.film-open { display:inline-flex; gap:8px; align-items:center; justify-content:center; white-space:nowrap; color:#fff0d5; background:linear-gradient(112deg,#281535db,#4b2c64ac); border:1px solid #e9c89794; border-radius:30px; padding:0 22px; height:48px; font:500 15px 'PingFang SC','Microsoft YaHei',sans-serif }
.film-open svg,.film-picker svg { width:19px; height:19px; fill:none; stroke:currentColor; stroke-width:1.6; stroke-linejoin:round; stroke-linecap:round; flex:none }
button.film-open:hover { background:#553762; border-color:#ffdb9e }
.film-picker { width:min(760px,94vw); max-height:90dvh; padding:0; margin:auto; color:#fff6ec; border:1px solid #d2bcff5c; border-radius:24px; background:radial-gradient(ellipse at top left,#412c62,#1b1234 62%); box-shadow:0 24px 96px #090317a8; font:15px/1.5 'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif; overflow:hidden; text-align:left; color-scheme:dark }
.film-picker::backdrop { background:#07031bc7; backdrop-filter:blur(6px) }
.film-picker section { display:flex; flex-direction:column; max-height:89dvh; padding:clamp(16px,3vw,26px); box-sizing:border-box }
.film-picker header { display:flex; justify-content:space-between; align-items:center; margin-bottom:14px; flex-shrink:0 }
.film-picker :is(h2,h3,p) { margin:0 }
.film-picker h2 { font:500 28px/1.4 'Songti SC',SimSun,serif; letter-spacing:.08em; color:#ffe5b6 }
.film-picker p { color:#ded4ef; font-size:14px }
.film-picker header button { background:#ffffff13; border-radius:50%; font-size:24px; width:38px; height:38px; line-height:36px }
.film-picker button:focus-visible { outline:2px solid #ffe6b3; outline-offset:2px }
.select-page,.film-result { overflow:auto; overscroll-behavior:contain; padding:3px; scrollbar-width:thin; scrollbar-color:#cebaec63 transparent }
.film-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:10px; margin:15px 0 }
.film-picker .film-tile { display:flex; align-items:center; gap:15px; padding:8px 14px 8px 8px; border-radius:14px; border:1px solid #e5d6ff33; text-align:left; background:#fbf2ff08 }
.film-picker .film-tile:hover,.film-picker header button:hover { background:#ffebc117; border-color:#ffdb9d99 }
.film-tile img { width:90px; height:54px; object-fit:cover; object-position:72% 36%; border-radius:9px }
.film-tile span { display:grid; flex:1; min-width:0 }
.film-tile small { color:#f8d9a6; font:15px Georgia,serif; letter-spacing:.09em }
.film-tile b { font-weight:500; overflow-wrap:anywhere }
.film-tile svg { color:#ffe4ba }
.film-picker .format { font-size:12px; color:#cbbcdc }
.film-result { display:grid; gap:18px; text-align:center; padding-block:10px }
.film-result h3 { font-size:19px; font-weight:500 }
.film-result video { width:100%; max-height:45dvh; border-radius:12px; background:#0b0616; aspect-ratio:16/9 }
.film-result progress { width:85%; height:12px; accent-color:#ffdc99; margin:auto }
.film-result button { padding:10px 18px; border-radius:26px; border:1px solid #d5b6fb75; margin:4px }
.film-result .primary { color:#321c36; background:#ffdfac }
@media(min-width:611px) and (max-height:950px){ .film-grid { gap:8px; margin-block:12px } .film-tile img { width:78px; height:46px } .film-picker .film-tile { padding:7px 12px 7px 7px } .film-picker header { margin-bottom:8px } }
@media(max-width:610px){ .film-grid { grid-template-columns:1fr; gap:7px } .film-tile img { width:85px; height:49px } .film-picker .film-tile { padding:6px 13px 6px 6px } }
@media(max-width:410px){ button.film-open { padding:0 12px; gap:5px; font-size:14px } }
</style>
