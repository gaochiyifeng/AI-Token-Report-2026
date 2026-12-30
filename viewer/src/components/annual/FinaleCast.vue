<script setup lang="ts">
import { computed } from 'vue'
import { portraitId } from './report'
import { useIllustration } from './illustrations'
import type { Sequence } from './score'
import CastFace from './CastFace.vue'
import CastHands from './CastHands.vue'
import PaperBoat from './PaperBoat.vue'
import speech from './speech.json'

const props = defineProps<{ sequence: Sequence; time: number; playing: boolean }>()
const illustration = useIllustration()
// Centre positions, top edge, height and depth in the ensemble's camera frame.
const places = [
  [22, 39, 57, 3], [78, 39, 57, 3],
  [37, 15, 49, 2], [63, 15, 49, 2], [10, 13, 46, 2], [90, 13, 46, 2],
  [50, 0, 40, 1], [24, 1, 39, 1], [76, 1, 39, 1],
  [45, 36, 62, 4]
]
// On wide screens the first two actors flank the host. Place every label
// above the next row's hair, even when all twelve families are present.
function expandedPlace(i: number, count: number) {
  if (i === count - 1) return [46, 54, 42, 4]
  if (i < 2) return [i ? 79 : 21, 53, 41, 3]
  const middle = Math.ceil((count - 3) / 2)
  const back = i >= middle + 2
  const n = back ? count - middle - 3 : middle
  const pos = i - 2 - (back ? middle : 0)
  const margin = back ? 15 : 10
  return [margin + pos * (100 - 2 * margin) / (n - 1), back ? 0 : 25.5, back ? 30 : 34, back ? 1 : 2]
}
const actors = computed(() => props.sequence.actors.map((member, i) => {
  const count = props.sequence.actors.length
  const [x, y, height, layer] = count > 10 ? expandedPlace(i, count) : places[i]
  // A portrait screen has four columns, with the host on a separate row.
  const columnCount = i < 8 ? 4 : count - 9
  const narrowX = member.id === 'host' ? 46 : ((i % 4) + .5) * 100 / columnCount
  const narrowY = member.id === 'host' ? 69 : [47, 23.5, 0][Math.floor(i / 4)]
  return {
    ...member, portrait: portraitId(member.id), layer, style: {
      '--x': `${x}%`, '--y': `${y}%`, '--h': `${height}%`, '--light': member.color,
      '--narrow-x': `${narrowX}%`, '--narrow-y': `${narrowY}%`,
      '--delay': `${(4 - layer) * .065 + (i % 3) * .032}s`,
      '--mirror': x < 45 ? -1 : 1
    }
  }
}))
const active = computed(() => {
  let i = 0
  while (i + 1 < props.sequence.cues.length && props.sequence.cues[i + 1].at <= props.time) i++
  return i
})
const cue = computed(() => props.sequence.cues[active.value])
const speaking = computed(() => actors.value[active.value])
const volume = computed(() => {
  const offset = props.time - cue.value.at
  if (offset < 0 || offset > cue.value.duration) return 0
  const frame = Math.round((cue.value.start + offset) * 30)
  return ((speech[frame - 1] || 0) + 2 * (speech[frame] || 0) + (speech[frame + 1] || 0)) / 396
})
</script>

<template>
  <div class="finale-cast" :class="{ expanded: actors.length > 10, together: speaking.id === 'host', paused: !playing }" :aria-label="actors.length === 10 ? '九位 AI 伙伴与站娘合影' : `${actors.length - 1} 位 AI 伙伴与站娘合影`">
    <p class="next-year" aria-hidden="true">✧&#x3000;2027&#x3000;✧</p>
    <div class="panorama">
      <div class="aureole" aria-hidden="true"></div>
      <svg class="starlanes" viewBox="0 0 1200 600" preserveAspectRatio="none" aria-hidden="true">
        <g fill="none" stroke="#ffdda0">
          <ellipse v-for="i in 4" :key="i" cx="600" cy="344" :rx="630 + 35*i" :ry="295 - 42*i"
            :stroke-opacity="i === 1 ? .5 : .26" :stroke-dasharray="i % 2 ? '2 5 25 0 220 34' : '1 5'"
            :transform="`rotate(${i % 2 ? -10 : 10} 600 320)`" />
        </g>
      </svg>
      <div v-for="(actor, i) in actors" :key="actor.id" class="performer"
        :class="[`depth-${actor.layer}`, { spotlight: actor.id === speaking.id }]"
        :style="actor.style" :data-actor="actor.id" :data-returning="actor.returning">
        <div class="body-light">
          <div class="breath">
            <img :src="illustration(`cast/${actor.portrait}`)" alt="" draggable="false" />
            <CastHands :id="actor.portrait" :active="actor.id === speaking.id" :paused="!playing" />
            <CastFace :id="actor.portrait" :index="i" :time="time" :volume="i === active ? volume : 0" />
            <PaperBoat v-if="actor.id === 'host'" class="boat" />
          </div>
        </div>
        <span class="nameplate">{{ actor.name }}</span>
      </div>
      <div class="tide" aria-hidden="true"></div>
      <div class="glints" aria-hidden="true">
        <i v-for="i in 45" :key="i" :style="{
          left: `${(i * 61.8) % 100}%`, top: `${(i * 17.3) % 88}%`,
          animationDelay: `${-i * .71}s`, fontSize: `${7 + i % 6 * 3}px`
        }">✦</i>
      </div>
    </div>
    <div class="caption" aria-live="polite">
      <div :key="speaking.id" class="subtitle" :style="{ '--light': speaking.color }">
        <p>{{ speaking.name }}</p>
        <h1>{{ cue.text }}</h1>
      </div>
    </div>
  </div>
</template>

<style scoped>
.finale-cast {
  position: relative; isolation: isolate; container-type: size; height: 100%; text-align: center;
  display: grid; justify-items: center; align-items: center;
}
.panorama {
  position: absolute; top: 0; height: 92%; width: min(100%, 197cqh);
}
.next-year { display: none; }
.aureole { position: absolute; inset: -14% -8%; background: radial-gradient(ellipse,#fdb4aa6e, #b95aff38 44%, transparent 66%); }
.starlanes { position: absolute; width: 100%; height: 100%; }
.performer {
  position: absolute; height: var(--h); aspect-ratio: 3 / 4; left: var(--x); top: var(--y);
  translate: -50% 0; animation: arrive .64s var(--delay) cubic-bezier(.22,.7,.24,1) both;
  --name-height: 73%; --brightness: .93;
}
.depth-1 { z-index: 1; --brightness: .86; --name-height: 65%; }
.depth-2 { z-index: 2; --name-height: 66%; }
.depth-3 { z-index: 3; }
.depth-4 { z-index: 4; aspect-ratio: 1; --name-height: 72%; }
.depth-4 .body-light { mask-image: linear-gradient(90deg,transparent,black 7% 86%,transparent); }
.body-light {
  position: absolute; inset: 0; transition: filter .42s;
  filter: brightness(var(--brightness));
}
.body-light::before {
  content: ''; position: absolute; inset: -14%; background: radial-gradient(ellipse, var(--light), transparent 68%);
  opacity: .26; transition: opacity .5s;
}
.breath { position: absolute; inset: 0; scale: var(--mirror) 1;
  mask-image: linear-gradient(black 62%,#000d 76%,transparent 98%); }
.breath img { position: absolute; inset: 0; width: 100%; height: 100%; }
.boat {
  position: absolute; left: 8%; top: 36%; width: 17%;
  filter: drop-shadow(0 0 5px #fff4b4) drop-shadow(0 0 18px #ffbc44);
  animation: afloat 3.6s ease-in-out infinite;
}
.spotlight .body-light, .together .body-light { filter: brightness(1.09) drop-shadow(0 0 12px var(--light)); }
.spotlight .body-light::before, .together .body-light::before { opacity: .73; }
.nameplate {
  position: absolute; left: 50%; top: var(--name-height); translate: -50% 0;
  font: 500 clamp(15px, min(1.58cqw, 3cqh), 30px)/1.64 var(--serif);
  padding: 0 1.25em; white-space: nowrap; color: white; letter-spacing: .035em;
  text-shadow: 0 1px 5px #080520,0 0 7px #0f0321;
  background: linear-gradient(90deg,transparent,#170b2aad 20%,#100720e6 49%,#190b35ad 80%,transparent);
}
.nameplate::after { content: ''; position: absolute; inset: auto 0 0; height: 1px;
  background: linear-gradient(90deg,transparent,var(--light),transparent); }
.spotlight .nameplate, .together .nameplate { color: var(--light); }
.spotlight .nameplate::before { content: '✦'; color: var(--light); position: absolute; right: calc(100% - 1em); }
.depth-1 .nameplate { font-size: clamp(14px, min(1.35cqw, 2.6cqh), 26px); }
.depth-4 .nameplate { left: 64%; letter-spacing: .16em; }
.tide { position: absolute; z-index: 5; inset: 81% -40% -26%; background: linear-gradient(transparent,#100624e8 53%,transparent); }
.glints { position: absolute; inset: 0; z-index: 6; pointer-events: none; }
.glints i { position: absolute; color: #fff6cd; text-shadow: 0 0 9px #f7a545; font-style: normal; animation: sparkle 4s infinite both; }
.caption { position: absolute; bottom: 1.4%; width: 100%; z-index: 7; }
.subtitle { animation: spoken .16s ease-out both; }
.subtitle p {
  display: flex; align-items: center; justify-content: center; gap: 14px; color: var(--light);
  font: 500 clamp(14px,2.5cqh,24px)/1.4 var(--serif); letter-spacing: .12em;
}
.subtitle p::before, .subtitle p::after { content: ''; width: 74px; height: 1px; background: linear-gradient(90deg,transparent,currentColor); }
.subtitle p::after { scale: -1 1; }
.finale-cast .subtitle h1 { font: 500 clamp(20px,min(3.15cqw,5.8cqh),65px)/1.42 var(--serif);
  letter-spacing: .07em; color: #fff3db; text-shadow: 0 0 24px #ffbc7d70; }
.paused .boat, .paused .glints i { animation-play-state: paused; }
@keyframes arrive { from { opacity: 0; } }
@keyframes sparkle { 0%,100% { opacity: 0; transform: translateY(25px) scale(.1); } 55% { opacity: .9; } 90% { opacity: 0; transform: translateY(-32px) scale(1); } }
@keyframes afloat { 0%,100% { transform: rotate(-4deg); } 55% { transform: translateY(-13%) rotate(5deg); } }
@keyframes spoken { from { opacity: .08; transform: translateY(5px); } }
@container (max-aspect-ratio: 13/10) {
  .panorama { height: min(89%,110cqw); top: 44%; translate: 0 -50%; }
  .performer { height: calc(var(--h) * .76); }
  .finale-cast:not(.expanded) .depth-1 { --y: 0% !important; --name-height: 71%; }
  .finale-cast:not(.expanded) .depth-2 { --y: 26% !important; --name-height: 64%; }
  .finale-cast:not(.expanded) .depth-2:nth-of-type(6) { --x: 12% !important; }
  .finale-cast:not(.expanded) .depth-2:nth-of-type(7) { --x: 88% !important; }
  .finale-cast:not(.expanded) .depth-3 { --y: 55% !important; --x: 16% !important; }
  .finale-cast:not(.expanded) .depth-3:nth-of-type(3) { --x: 84% !important; }
  .finale-cast:not(.expanded) .depth-4 { --y: 55% !important; --x: 44% !important; }
  .boat { left: 16%; width: 14%; top: 37%; }
  .performer .nameplate { font-size: clamp(12px,3.5cqw,20px); padding-inline: .8em; }
  .finale-cast .subtitle h1 { font-size: clamp(18px,5.3cqw,35px); letter-spacing: .03em; }
  .tide { top: 88%; }
  .caption { bottom: max(1.5%, calc(47cqh - 56cqw)); }
}
@container (max-aspect-ratio: 65/100) {
  .next-year { display: block; position: absolute; top: calc(21cqh - 28cqw); color: #ffdda0;
    font: 500 5.4cqw/1.3 Georgia,serif; letter-spacing: .3em; }
}
.expanded .performer { --name-height: 64%; }
.expanded .depth-3,.expanded .depth-4 { --name-height: 68%; }
.expanded .nameplate { font-size:clamp(11px,min(1.48cqw,2.5cqh),22px); padding-inline:.8em; }
@container (max-aspect-ratio: 13/10) {
  .expanded .panorama { height:min(89%,140cqw); }
  .expanded .next-year { display:none; }
  .expanded .performer { left:var(--narrow-x); top:var(--narrow-y); height:min(27%,32cqw); --name-height:64%; }
  .expanded .depth-4 { height:31%; --name-height:71%; }
  .expanded .performer .nameplate { font-size:clamp(10px,min(3.2cqw,2.55cqh),18px); padding-inline:.44em; }
  .expanded .caption { bottom:max(1.5%,calc(47cqh - 70cqw)); }
}
@container (max-height: 350px) and (min-aspect-ratio: 13/10) {
  .expanded .panorama { height:85%; }
  .expanded .nameplate { line-height:1.25; }
  .expanded .depth-4 { --name-height:64%; }
}
@media(prefers-reduced-motion:reduce) {
  .finale-cast *, .finale-cast *::before { animation: none !important; transition: none !important; }
  .glints { display: none; }
}
</style>
