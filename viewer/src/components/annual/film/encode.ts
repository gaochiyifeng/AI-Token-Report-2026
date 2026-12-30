import { AudioBufferSource, BufferTarget, BufferSource, CanvasSink, CanvasSource, Input, MP4,
  Mp4OutputFormat, Output, WebMOutputFormat, canEncodeAudio, canEncodeVideo } from 'mediabunny'
import { ensemble, timing } from '../score'
import type { FilmPage } from './types'
import { stamp } from '../localCard'
import { mix } from './mix'
import { loadScene, paint } from './scene'

const fps = 30
async function codecs() {
  const sound = { numberOfChannels: 2, sampleRate: 48000, bitrate: 192000 }
  for (const [video, audio] of [['avc', 'aac'], ['vp9', 'opus']] as const) {
    if (!await canEncodeAudio(audio, sound)) continue
    for (const width of [1600, 1280]) {
      const size = { width, height: width * 9 / 16, bitrate: width === 1600 ? 6300000 : 4500000 }
      if (await canEncodeVideo(video, size)) return { video, audio, sound, ...size }
    }
  }
  throw new DOMException('No supported video and audio combination', 'NotSupportedError')
}

// Decode in timestamp order on a private clock. Navigation and system audio are unrelated.
async function* introduction(count: number, signal: AbortSignal) {
  const res = await fetch('/annual-2026/arrival.mp4', { signal })
  if (!res.ok) throw Error('Missing opening')
  const input = new Input({ formats: [MP4], source: new BufferSource(await res.arrayBuffer()) })
  try {
    const track = await input.getPrimaryVideoTrack()
    if (!track || !await track.canDecode()) throw new DOMException('No video decoder', 'NotSupportedError')
    const sink = new CanvasSink(track, { poolSize: 3 })
    const stamps = Array.from({ length: count }, (_, i) => Math.min(7.98, (i + .25) / fps))
    for await (const frame of sink.canvasesAtTimestamps(stamps)) {
      signal.throwIfAborted()
      if (!frame) throw Error('Incomplete opening')
      yield frame.canvas
    }
  } finally { input.dispose() }
}

export async function makeFilm(p: FilmPage, signal: AbortSignal, update: (value: number) => void) {
  signal.throwIfAborted()
  const { id } = p.page
  const seq = ensemble(p.report)
  const track = timing(p.page, seq)
  if (id === 'memory' && p.wish) {
    const reply = timing(p.page, seq, p.wish).cues[0]
    const question = track.cues[0]
    const at = question.at + question.duration + .46
    track.cues.push({ ...reply, at })
    track.length = at + reply.duration + 1.12
  }
  const n = p.report.families.reduce((sum, f) => sum + f.models.length, 0)
  const min: Record<string, number> = { open: 5, end: 6, arrival: 8.38, moments: 7, memory: 5.5, footprints: 6,
    orbits: Math.min(30, Math.max(7, 2 + Math.ceil(Math.max(n, p.report.families.length) / 10) * 3.2)) }
  const frames = Math.ceil(fps * Math.max(track.length, min[id] ?? 5.3))
  const length = frames / fps
  const config = await codecs()
  update(2)
  const [assets, audio] = await Promise.all([loadScene(p, seq, signal), mix(id, p.index, track.cues, length, signal)])
  signal.throwIfAborted()
  const canvas = document.createElement('canvas')
  canvas.width = config.width
  canvas.height = config.height
  const c = canvas.getContext('2d', { alpha: false })
  if (!c) throw Error('Canvas unavailable')
  c.scale(config.width / 1600, config.height / 900)
  const mp4 = config.video === 'avc'
  const target = new BufferTarget()
  const output = new Output({ target, format: mp4 ? new Mp4OutputFormat({ fastStart: 'in-memory' }) : new WebMOutputFormat() })
  const video = new CanvasSource(canvas, { codec: config.video, bitrate: config.bitrate, keyFrameInterval: 2 })
  const sound = new AudioBufferSource({ codec: config.audio, bitrate: config.sound.bitrate })
  output.addVideoTrack(video, { frameRate: fps })
  output.addAudioTrack(sound)
  const intro = id === 'arrival' ? introduction(frames, signal) : undefined
  try {
    await output.start()
    await sound.add(audio)
    sound.close()
    let refresh = performance.now()
    for (let i = 0; i < frames; i++) {
      signal.throwIfAborted()
      const shot = await intro?.next()
      if (shot?.done) throw Error('Incomplete video')
      c.save()
      paint(c, p, seq, track.cues, assets, i / fps, length, shot?.value)
      c.restore()
      stamp(c, 1600, 900)
      await video.add(i / fps, 1 / fps)
      if (performance.now() - refresh > 65) {
        update(6 + Math.floor(91 * (i + 1) / frames))
        await new Promise<void>(resolve => setTimeout(resolve, 0))
        refresh = performance.now()
      }
    }
    video.close()
    update(98)
    signal.throwIfAborted()
    await output.finalize()
    if (!target.buffer?.byteLength) throw Error('Empty video')
    return new Blob([target.buffer], { type: mp4 ? 'video/mp4' : 'video/webm' })
  } finally {
    await intro?.return(undefined)
    if (output.state === 'started') await output.cancel().catch(() => {})
    canvas.width = canvas.height = 1
  }
}
