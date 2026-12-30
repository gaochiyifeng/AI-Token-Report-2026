<script setup lang="ts">
import { computed } from 'vue'
import { type Chapter, number } from './report'
import WhaleFlight from './WhaleFlight.vue'
import StageMotion from './StageMotion.vue'
import PaperWish from './PaperWish.vue'
import { useIllustration } from './illustrations'

const props = defineProps<{ chapter?: Chapter; side: string; paused: boolean; launch?: number }>()
const illustration = useIllustration()
const art = computed(() => props.chapter?.art ?? 'host')
// Anchors are in illustration space, including when a portrait viewport crops the sky.
const anchors: Record<string, number[]> = {
  host: [214, 111], gpt: [211, 132], claude: [247, 139], gemini: [230, 137],
  glm: [221, 135], kimi: [175, 43], qwen: [235, 93], mimo: [245, 142],
  ernie: [236, 87], night: [306, 45], letter: [176, 119]
}
const anchor = computed(() => anchors[art.value] ?? [220, 125])
const glow = computed(() => ({
  left: `${anchor.value[0] / 432 * 100}%`, top: `${anchor.value[1] / 243 * 100}%`
}))
const highlight = computed(() => {
  const f = props.chapter?.family
  if (!f) return ''
  if (art.value === 'claude') return `${f.days} 天`
  if (art.value === 'gpt' && f.late) return f.late
  if (art.value === 'gemini') return `${number(f.requests)} 次`
  if (art.value === 'mimo') return `${f.models.length} 个型号`
  return ''
})
</script>

<template>
  <div aria-hidden="true" class="stage" :class="{ paused }">
    <Transition name="arrival">
      <div :key="chapter?.id ?? 'open'" class="layer" :class="[`art-${art}`, side, chapter?.id]">
        <WhaleFlight v-if="art === 'deepseek'" :paused="paused" />
        <div v-else-if="chapter?.id === 'finale'" class="universe"
          :style="{ backgroundImage: `url(${illustration('cast/sky')})` }"></div>
        <div v-else-if="art.startsWith('cast/')" class="portrait-world frame" :class="chapter?.id"
          :style="{ '--tint': chapter?.color, '--stars': `url(${illustration('cast/sky')})` }">
          <div class="halo-ring"></div>
          <svg viewBox="0 0 800 500" fill="none" aria-hidden="true" class="paths">
            <g v-if="art === 'cast/hunyuan'" stroke="currentColor" opacity=".6">
              <path v-for="i in 5" :key="i" :transform="`translate(0 ${i * 7})`" d="M0 420 Q120 264 315 343 C590 459 702 62 800 100"/>
            </g>
            <g v-else-if="chapter?.id === 'minimax'" stroke="currentColor" opacity=".7">
              <path v-for="i in 30" :key="i" :d="`M${i * 27} 368v-${25+20*Math.sin(i*.49)}`" class="meter" :style="{animationDelay: `${i * -.13}s`}" />
            </g>
            <g v-else stroke="currentColor" opacity=".56" transform="rotate(-26 500 300)">
              <ellipse v-for="i in 6" :key="i" cx="500" cy="300" :rx="254 + 15 * i" :ry="50 + 5 * i"/>
            </g>
          </svg>
          <img class="portrait" :src="illustration(art)" alt="" fetchpriority="high" />
          <i v-for="n in 26" :key="n" class="dust" :style="{ left: `${(n * 37.4) % 99}%`, top: `${(n * 53.1) % 95}%`, animationDelay: `${-.7 * n}s` }">✦</i>
        </div>
        <div v-else class="frame">
          <div class="plate">
            <img class="illustration" :src="illustration(art)" fetchpriority="high" alt="" />
            <StageMotion v-if="chapter?.family || chapter?.id === 'memory'" :art="art" :paused="paused" />
            <PaperWish v-if="chapter?.id === 'memory'" :key="launch" :paused="paused" />
            <svg class="magic" viewBox="0 0 432 243" fill="none">
              <g v-if="art === 'claude'">
                <g v-for="i in 3" :key="i" :style="{ animationDelay: i * .74 + 's' }" class="leaf">
                  <path d="M349 214Q347 176 383 168Q413 160 432 147L432 188Q395 203 349 214Z"
                    fill="#ffd18c" fill-opacity=".25" stroke="#fff1c4" stroke-width=".56" />
                  <path v-for="j in 4" :key="j" d="M365 183Q396 175 422 164" :transform="`translate(0,${j * 3.5})`" stroke="#fff4d6" stroke-opacity=".7" stroke-width=".36" />
                </g>
              </g>
              <g v-if="art === 'gpt'">
                <path v-for="(key, i) in ['M249 182l20 -9','M231 197l28 -8','M212 210l31 -6','M207 223l28 -3']"
                  :key="key" :d="key" stroke="#ffe3a5" stroke-linecap="round" stroke-width="3" class="key-light"
                  :style="{ animationDelay: `${i * .48}s` }" />
              </g>
              <g v-if="art === 'gemini'" stroke-linecap="round">
                <path d="M196 83 L230 137" class="beam" stroke="#ffd3ed" stroke-width="1.4" />
                <path d="M282 85 L230 137" class="beam" stroke="#bdedff" stroke-width="1.4" />
                <circle cx="196" cy="83" r="4" class="light" fill="#ffabe2" />
                <circle cx="282" cy="85" r="4" class="light" fill="#8adaff" />
              </g>
              <g v-if="art === 'glm'" fill="#c9f5ff">
                <circle class="light" cx="277" cy="34" r="3.4" />
                <path d="M234 112l-11 10 9-15z M195 105l9 6-5 1z M185 126l1 6 6 1z"
                  class="facet" />
              </g>
              <g v-if="art === 'kimi'" stroke="#e9f7ff">
                <path d="M176 43Q209 50 233 65" class="thread" stroke-width=".6" />
                <circle cx="233" cy="66" r="4" fill="#dfefff" class="light" />
              </g>
              <g v-if="art === 'ernie'">
                <path d="M191 112 C156 95 194 95 230 93" class="beam" stroke-width="1.1" stroke="#ffe099" />
                <circle cx="191" cy="112" r="3" fill="#ffedb2" class="light" />
              </g>
              <g v-if="art === 'mimo'" fill="#fff4b7">
                <circle cx="219" cy="174" r="3.2" class="light" />
                <circle cx="270" cy="171" r="3.2" class="light" />
              </g>
              <g v-if="art === 'host' || art === 'gpt' || art === 'qwen' || art === 'ernie'">
                <path v-for="i in 3" :key="i" :style="{ animationDelay: `${i * -.96}s` }" class="thread"
                  :d="`M${anchor[0]} ${anchor[1]} q${-50 + i * 18} ${-30 - i * 22} ${-108 + i * 54} -168`"
                  stroke="#ffeab0" stroke-width=".48" stroke-linecap="round" />
              </g>
            </svg>
            <div class="source-light" :style="glow">
              <i v-for="i in 12" :key="i" :style="{
                '--x': `${Math.cos(4 * i) * (1 + i * .42)}cqw`,
                '--y': `${-3 - i * .64}cqw`,
                animationDelay: `${-i * .355}s`
              }"></i>
              <span v-if="highlight">{{ highlight }}</span>
            </div>
          </div>
        </div>
        <div class="shade"></div>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.stage, .layer, .shade, .frame, .illustration, .magic { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
.stage { overflow: hidden; background: radial-gradient(ellipse at 70% 30%,#452069,#100924 66%); }
.stage.paused *, .stage.paused .source-light::before { animation-play-state: paused; }
.stage .layer.finale { height: 100%; mask-image: none; }
.finale .universe {
  height: 100%; background: center / cover;
}
.stage .finale .shade {
  background: linear-gradient(#0b042758,transparent 36%,#1c093561 65%,#09031ec9 95%),
    radial-gradient(ellipse,#9f6aff16, #11032850 92%);
}
.layer { --flip: 1; --axis: 76%; overflow: hidden; container-type: size; }
.layer.left { --flip: -1; }
.frame { transform: scaleX(var(--flip)); }
.plate {
  width: max(100cqw,177.68cqh); aspect-ratio: 1672 / 941;
  position: absolute; left: var(--axis); top: 25%; translate: calc(-1 * var(--axis)) -25%;
  container-type: inline-size;
}
.illustration { object-fit: cover; }
.magic { mix-blend-mode: screen; overflow: visible; perspective: 280px; }
.leaf { transform-origin: 349px 214px; transform-box: view-box; animation: page-turn 8s cubic-bezier(.38,.11,.42,1) infinite both; }
.key-light { filter: blur(1.3px); animation: key-glow 5s ease-in-out infinite both; }
.thread { stroke-dasharray: 15 210; animation: thread 4.9s linear infinite; }
.beam { stroke-dasharray: 68; animation: ray 4.7s ease-out infinite; }
.light { filter: blur(2px); animation: shine 2.9s ease-in-out infinite; }
.facet { animation: twinkle 3.4s ease-in-out alternate infinite; }
.source-light { position: absolute; transform: scaleX(var(--flip)); }
.source-light::before {
  content: ''; width: 22cqw; height: 22cqw; position: absolute;
  translate: -50% -50%; background: radial-gradient(#fffbd6ad, #ffca6630 29%, transparent 65%);
  mix-blend-mode: screen; animation: shine 3.8s ease-in-out infinite;
}
.source-light i { position: absolute; width: .19cqw; height: .19cqw; background: #fff5c3; box-shadow: 0 0 .4cqw #ffcb66; animation: float 4s ease-out infinite; }
.source-light span {
  position: absolute; white-space: nowrap; color: #fff7dd; font: italic 400 clamp(17px,1.85cqw,42px)/1.3 Georgia, "Songti SC", SimSun, serif;
  text-shadow: 0 0 15px #512007, 0 1px 6px #482740; translate: -50% -200%;
  animation: surface 8s 1s ease-in-out infinite both;
}
.art-gemini .source-light span { animation-delay: .2s; animation-duration: 4.7s; }
.art-night .source-light::before { background: radial-gradient(#fff4d641,#e88fff2e 30%,transparent 66%); }
.shade { background: linear-gradient(90deg, #08051eaa, #0e062741 37%, transparent 63%),linear-gradient(0deg,#0a051951, transparent 31%); transform: scaleX(var(--flip)); }
.art-gpt .shade { background: linear-gradient(90deg,#060819b3, #0b0b2470 38%, transparent 63%); }
.art-claude .shade { background: linear-gradient(90deg,#180b19bd, #210a199c 36%,transparent 58%); }
.art-glm .shade, .art-ernie .shade { background: linear-gradient(90deg,#061126c4, #06132796 35%, transparent 51%); }
.art-deepseek .shade { background: linear-gradient(100deg,#011539a6,transparent 38%,transparent 64%,#021432ae),linear-gradient(0deg,#01153bc7,transparent 48%); }
.art-gemini .shade, .art-letter .shade { background: linear-gradient(90deg,#0e0727df,#18082977 40%,transparent 69%); }
.orbits .shade { background: radial-gradient(ellipse at top,#31184ba1,#0d0822ea 78%); backdrop-filter: blur(7px); }
.orbits .frame { opacity: .45; }
.moments .shade { background: linear-gradient(90deg,#0b071ebf,#10082363 58%,transparent); }
.arrival-enter-active, .arrival-leave-active { transition: opacity .85s ease; }
.arrival-enter-from, .arrival-leave-to { opacity: 0; }
@keyframes twinkle { from { opacity: .08; } to { opacity: .74; } }
@keyframes shine { 0%,100% {opacity:.24;transform:scale(.83)} 50% {opacity:1;transform:scale(1.16)} }
@keyframes key-glow { 0%,38%,100% {opacity:0} 12% {opacity:.9} }
@keyframes thread { 0% { stroke-dashoffset: 15; opacity: 0; } 15% {opacity: .9} 65%,100% {stroke-dashoffset: -200;opacity: 0} }
@keyframes ray { 0%,6% {stroke-dashoffset: 68; opacity:0} 26% {stroke-dashoffset:0;opacity:1} 56%,100% {opacity:0;stroke-dashoffset:-68} }
@keyframes page-turn {
  0%, 50%, 100% { opacity: 0; }
  0% { transform: perspective(320px) rotateY(0); }
  8% { opacity: .78; }
  22% { transform: perspective(320px) rotateY(-65deg) rotateZ(-10deg); }
  32% { opacity: .67; }
  46%,100% { opacity: 0; transform: perspective(320px) rotateY(-151deg) rotateZ(-7deg); }
}
@keyframes float { 0% {opacity:0;transform:translate(0,0)} 15% {opacity:1} 100% {opacity:0; transform: translate(var(--x),var(--y)) rotate(126deg)} }
@keyframes surface { 0%, 15% { opacity:0;transform:translateY(1.7cqw) } 33%,65% {opacity:1} 86%,100% {opacity:0;transform:translateY(-1.5cqw)} }
@media(max-width:800px), (max-aspect-ratio:1/1) {
  .layer { height: max(354px,56dvh); --axis: 76%; top: 0; mask-image: linear-gradient(black 62%, transparent 100%); }
  .layer.art-deepseek { height: max(354px,52dvh); }
  .plate { width: max(100cqw,min(176cqw,177.68cqh)); top: 0; translate: calc(-1 * var(--axis)) 0; mask-image: linear-gradient(black 69%,transparent); }
  .layer .shade { background: linear-gradient(#08041c59,transparent 21%,transparent 57%,#0e0822b8); }
  .art-night.moments, .art-night.orbits { height: 100%; opacity: .33; }
  .layer.art-letter { height: 46dvh; mask-image: linear-gradient(black 84%,transparent); }
  .art-letter .plate { --axis: 85%; mask-image: linear-gradient(black 89%,transparent); }
  .art-letter .shade { background: linear-gradient(#08041c59,transparent 22%, transparent 76%,#0e08225c); }
  .art-gemini .plate, .art-host .plate { --axis: 80%; }
  .art-kimi .plate { --axis: 72%; }
  .source-light span { font-size: 16px; }
}
.portrait-world { isolation:isolate; overflow:hidden; color:var(--tint); background:var(--stars) center / cover; }
.portrait-world::before { content:'';position:absolute; inset:0; background:radial-gradient(ellipse at 74% 39%,#339bdba8,#10345aab 38%,#090925ec 80%); }
.portrait-world.minimax::before { background:radial-gradient(ellipse at 78% 46%,#fc764f99,#691838c9 47%,#1c0620ee 90%); }
.portrait-world.grok::before { background:radial-gradient(ellipse at 70% 40%,#7a8fa4a3,#1c2338ba 33%,#050414f7 84%); }
.portrait-world .portrait { position:absolute; bottom:-5%; right:2%; height:100%; width:58%; object-fit:contain; object-position:center bottom; filter:drop-shadow(0 0 33px #dedcff3b); }
.halo-ring { position:absolute; left:71%; top:40%; width:43%; aspect-ratio:1; border:1px solid; border-radius:50%; translate:-50% -50%; opacity:.58; box-shadow:inset 0 0 50px currentColor,0 0 20px currentColor; }
.paths {position:absolute; inset:0; width:100%; height:100%; }
.meter { transform-box:fill-box; transform-origin:bottom; stroke-width:3; animation: pulse 1.55s ease-in-out alternate infinite; }
@keyframes pulse { to {transform:scaleY(2.45)} }
.dust {position:absolute; font-size:11px; font-style:normal; text-shadow:0 0 10px currentColor; animation:shine 3.4s infinite; }
@media(max-width:800px), (max-aspect-ratio:1/1) {
  .portrait-world .portrait { right:0; width:100%; height:97%; object-position:center bottom; bottom:0; }
  .portrait-world .halo-ring { left:50%; width:74%; }
}
@media(prefers-reduced-motion:reduce) {
  .layer *, .source-light::before { animation: none !important; }
  .source-light i, .magic, .source-light span { display: none; }
  .arrival-enter-active, .arrival-leave-active { transition: none; }
}
</style>
