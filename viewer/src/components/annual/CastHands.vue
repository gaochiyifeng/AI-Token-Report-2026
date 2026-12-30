<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{ id: string; active: boolean; paused: boolean }>()
const layer = ref<HTMLSpanElement>()
const body = ref<HTMLCanvasElement>()
const hand = ref<HTMLCanvasElement>()
const live = ref(false)

// Two rigid cutouts, in native portrait coordinates. The short overlap is
// inside the wrist. Only isolated silhouettes can move without exposing
// a second hand or borrowing pixels from a face, garment or instrument.
const poses: Record<string, { edge: string; overlap: string; origin: string; lift: string }> = {
  host: {
    edge: 'M0 355H242V460L224 464L182 483H0Z',
    overlap: 'M0 355H242V460L224 464L229 477L189 489H0Z',
    origin: '27.2% 61.8%', lift: 'rotate(5deg)'
  },
  gemini: {
    edge: 'M12 177H114L173 283L85 306L76 324H12Z',
    overlap: 'M12 177H114L173 283L85 306L76 335H12Z',
    origin: '0 0', lift: 'translateY(-1.2%)'
  }
}

onMounted(() => {
  const media = window.matchMedia('(prefers-reduced-motion: reduce)')
  const reduce = ref(media.matches)
  const update = () => { reduce.value = media.matches }
  media.addEventListener('change', update)
  const stop = watch(() => [props.active, props.id, reduce.value], (_, __, cleanup) => {
    const rig = poses[props.id]
    const img = layer.value?.previousElementSibling
    const back = body.value
    const front = hand.value
    if (!props.active || reduce.value || !rig || !back || !front || !(img instanceof HTMLImageElement)) return
    const visible = img.style.visibility
    const mount = () => {
      if (!img.naturalWidth) return
      for (const canvas of [back, front]) {
        canvas.width = img.naturalWidth
        canvas.height = img.naturalHeight
        const ctx = canvas.getContext('2d')
        if (!ctx) return
        const path = new Path2D(canvas === back ? rig.edge : rig.overlap)
        if (canvas === back) path.rect(0, 0, canvas.width, canvas.height)
        ctx.clip(path, 'evenodd')
        ctx.drawImage(img, 0, 0)
      }
      front.style.transformOrigin = rig.origin
      front.style.setProperty('--gesture', rig.lift)
      img.style.visibility = 'hidden'
      live.value = true
    }
    if (img.complete) mount()
    else img.addEventListener('load', mount, { once: true })
    cleanup(() => {
      img.removeEventListener('load', mount)
      img.style.visibility = visible
      live.value = false
      back.width = front.width = 0
    })
  }, { immediate: true })
  dispose = () => { stop(); media.removeEventListener('change', update) }
})
let dispose: (() => void) | undefined
onBeforeUnmount(() => dispose?.())
</script>

<template>
  <span ref="layer" v-show="live" class="gesture" :class="{ paused, long: id === 'host' }" aria-hidden="true">
    <canvas ref="body" />
    <canvas ref="hand" class="palm" />
  </span>
</template>

<style scoped>
.gesture, .gesture canvas { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
.palm { animation: offer .93s ease-in-out both; }
.long .palm { animation-duration: 2.5s; }
.paused .palm { animation-play-state: paused; }
@keyframes offer {
  0%, 100% { transform: none; }
  39%, 53% { transform: var(--gesture); }
}
</style>
