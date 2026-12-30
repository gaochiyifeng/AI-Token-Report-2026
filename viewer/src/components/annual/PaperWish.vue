<script setup lang="ts">
import PaperBoat from './PaperBoat.vue'

defineProps<{ paused: boolean }>()
// The spark positions follow the same Bézier as the boat from the desk to
// the city, staying to the left of her face even when the sky is cropped.
const sparks = Array.from({ length: 40 }, (_, i) => {
  const t = (i + .5) / 40
  const u = 1 - t
  return {
    x: 1356*u**3 + 3*1250*t*u*u + 3*872*u*t*t + 981*t**3 + 11*Math.sin(8*i),
    y: 810*u**3 + 3*583*t*u*u + 3*659*u*t*t + 249*t**3 + 13*Math.cos(17*i),
    delay: `${.16 + t * 1.69}s`,
    size: 2.5 + i % 4 * 1.6
  }
})
</script>

<template>
  <svg class="paper-wish" :class="{ frozen: paused }" aria-hidden="true" viewBox="0 0 1672 941">
    <defs>
      <linearGradient id="desk-inlay" x1="0" y1="0" x2="0" y2="1">
        <stop stop-color="#4a2036" />
        <stop offset=".45" stop-color="#89465a" />
        <stop offset=".8" stop-color="#c47158" />
        <stop offset="1" stop-color="#ffad54" />
      </linearGradient>
      <radialGradient id="wish-glow">
        <stop stop-color="#fffbee" />
        <stop offset=".28" stop-color="#ffcf6b" stop-opacity=".62" />
        <stop offset="1" stop-color="#ff9c3d" stop-opacity="0" />
      </radialGradient>
    </defs>
    <!-- Cover only the boat painted on the desk. Its reflection stays below. -->
    <path d="M1269 777Q1323 759 1354 760Q1428 775 1446 784L1415 850 1294 850Z"
      fill="url(#desk-inlay)" style="filter: blur(5px)" />
    <ellipse cx="1355" cy="845" rx="134" ry="29" fill="url(#wish-glow)" opacity=".74" />
    <path class="ink" d="M1037 783q5 -10 6 1q5 -9 6 0q3 -6 5 -1"
      stroke="#995e58" stroke-width="1.7" fill="none" stroke-linecap="round" />
    <g class="wake" fill="none" stroke="#ffe79c">
      <path d="M1356 810C1250 583 872 659 981 249" pathLength="1" stroke-width="2.4" />
      <path d="M1356 810C1262 575 897 662 981 249" pathLength="1" stroke-width=".9" />
    </g>
    <g class="motes" fill="#fff1b3">
      <path v-for="(spark, i) in sparks" :key="i" :style="{ animationDelay: spark.delay }"
        :d="`M${spark.x} ${spark.y - spark.size} l${spark.size * .25} ${spark.size * .75}
        l${spark.size * .75} ${spark.size * .25} l${-spark.size * .75} ${spark.size * .25}
        l${-spark.size * .25} ${spark.size * .75} l${-spark.size * .25} ${-spark.size * .75}
        l${-spark.size * .75} ${-spark.size * .25} l${spark.size * .75} ${-spark.size * .25}Z`" />
    </g>
    <g class="vessel">
      <g class="float">
        <ellipse cx="0" cy="6" rx="141" ry="86" fill="url(#wish-glow)" opacity=".78" />
        <PaperBoat x="-75" y="-39" width="150" height="78" />
      </g>
    </g>
    <g class="beacon" fill="url(#wish-glow)">
      <circle cx="981" cy="249" r="42" />
      <path d="M981 210L985 245 1014 249 985 253 981 288 977 253 948 249 977 245Z" fill="#fff7df" />
    </g>
  </svg>
</template>

<style scoped>
.paper-wish { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
.vessel { transform: translate(1356px,810px); }
.float { animation: float 3.5s ease-in-out alternate infinite; }
.ink { stroke-dasharray: 36; animation: write 4.8s linear infinite; }
.wake { stroke-dasharray: .36 1; stroke-dashoffset: .37; }
.motes path, .beacon { opacity: 0; }
.paper-wish.frozen * { animation-play-state: paused !important; }
:global(.annual-view[data-wish] .paper-wish .vessel) { animation: launch 1.9s linear both; }
:global(.annual-view[data-wish] .paper-wish .wake) { animation: trail 2.2s ease-in-out both; }
:global(.annual-view[data-wish] .paper-wish .motes path) { animation-name: scatter; animation-duration: .95s; animation-fill-mode: both; }
:global(.annual-view[data-wish] .paper-wish .beacon) { animation: glow 1.32s 1.53s ease-out both; }
@keyframes write {
  0%, 9% { stroke-dashoffset: 36; opacity: 0; }
  13% { opacity: .78; }
  50%, 69% { stroke-dashoffset: 0; opacity: .78; }
  84%, 100% { stroke-dashoffset: 0; opacity: 0; }
}
@keyframes float { from { transform: translateY(0) rotate(1deg); } to { transform: translateY(-9px) rotate(-3deg); } }
@keyframes launch {
  0% { transform: translate(1356px,810px); opacity: 1; animation-timing-function: ease-in; }
  13% { transform: translate(1317px,750px) rotate(9deg) scale(.94); }
  22% { transform: translate(1266px,704px) rotate(13deg) scale(.89); }
  31% { transform: translate(1208px,666px) rotate(16deg) scale(.83); }
  40% { transform: translate(1147px,633px) rotate(16deg) scale(.8); }
  49% { transform: translate(1088px,598px) rotate(14deg) scale(.76); }
  58% { transform: translate(1035px,558px) rotate(11deg) scale(.7); }
  67% { transform: translate(994px,508px) rotate(6deg) scale(.6); }
  77% { transform: translate(968px,443px) rotate(1deg) scale(.49); }
  88% { transform: translate(962px,358px) rotate(-7deg) scale(.31); opacity: 1; }
  100% { transform: translate(981px,249px) rotate(-11deg) scale(.12); opacity: 0; }
}
@keyframes trail { 0% { stroke-dashoffset: .37; opacity: 0; } 19%,58% { opacity: .8; } 100% { stroke-dashoffset: -1; opacity: 0; } }
@keyframes scatter { 0% { opacity: 0; } 27% { opacity: 1; } 100% { opacity: 0; transform: translate(-19px,-34px); } }
@keyframes glow { 0%,100% { opacity: 0; } 29% { opacity: 1; } }
@media (prefers-reduced-motion: reduce) {
  .paper-wish { display: none; }
}
</style>
