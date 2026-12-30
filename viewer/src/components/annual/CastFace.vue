<script setup lang="ts">
import { computed } from 'vue'
import landmarks from './landmarks.json'

const props = defineProps<{ id: string; index: number; time: number; volume: number }>()
const face = computed(() => props.id === 'host'
  ? { left: [715, 375, 55], right: [826, 306, 92], mouth: [791, 434, 63] }
  : landmarks[props.id as keyof typeof landmarks])
const tilt = computed(() => {
  const { left, right } = face.value
  return Math.atan2(right[1] - left[1], right[0] - left[0]) * 180 / Math.PI
})
function anchor(point: number[]) {
  return `translate(${point[0]} ${point[1]}) rotate(${tilt.value}) scale(${point[2] / 100})`
}
const blink = computed(() => {
  const phase = (props.time + 1.39 * props.index + .36) % (3.8 + (props.index % 3) * .53)
  const offset = phase - 1.1
  return Math.max(0, 1 - Math.abs(offset) / (offset < 0 ? .095 : .17))
})
const smile = computed(() => props.id === 'deepseek' || props.id === 'mimo' || props.id === 'gemini')
</script>

<template>
  <svg v-if="face && (blink || volume > .05)" class="face" aria-hidden="true"
    :viewBox="id === 'host' ? '0 0 1254 1254' : '0 0 480 640'">
    <g v-if="blink" :opacity="Math.min(1, blink * 1.55)">
      <g v-for="(eye, i) in [face.left, face.right]" :key="i" :transform="anchor(eye)">
        <ellipse cx="0" cy="0" rx="50" ry="29" :fill="id === 'host' ? '#e6a3ba' : '#f3c6b8'" />
        <path :d="`M-52 0 Q-2 ${-43 + 78 * blink} 52 -1 Q-1 ${-27 + 82 * blink} -52 0`" fill="#3e2031" />
      </g>
    </g>
    <g v-if="volume > .05" :transform="anchor(face.mouth)" :opacity="Math.min(1, volume * 2.8)">
      <g :transform="`scale(1 ${smile ? .72 + volume * .42 : .2 + volume * .7})`">
        <path d="M-47 -6 Q-6 -15 47 -7 C25 48 -29 49 -47 -6" fill="#791e38" />
        <path d="M-28 18 Q-3 -2 29 16 Q2 47 -28 18" fill="#e67c89" />
        <path d="M-42 -6 Q-6 -14 44 -7 Q3 7 -42 -6" fill="#fff3e8" />
      </g>
    </g>
  </svg>
</template>

<style scoped>
.face { position: absolute; width: 100%; height: 100%; inset: 0; pointer-events: none; }
@media(prefers-reduced-motion:reduce) { .face { display: none; } }
</style>
