import type { Cue } from './score'

function unlock() {
  try {
    const ctx = new AudioContext()
    void ctx.resume().catch(() => {})
    return ctx
  } catch { return undefined }
}

export const effects = ['gpt', 'claude', 'deepseek', 'glm', 'qwen', 'mimo', 'kimi', 'gemini', 'ernie',
  'orbits', 'moments', 'memory', 'finale']

export const voiceUrl = (name: string) => `/annual-2026/voices/remix1/${name}.mp3`

// Short rests between adjacent speakers should not lift the music between words.
export function ducking(cues: Cue[]) {
  const groups: Array<{start: number; end: number}> = []
  for (const cue of cues) {
    const prev = groups[groups.length - 1]
    if (prev && cue.at - prev.end < .62) prev.end = Math.max(prev.end, cue.at + cue.duration)
    else groups.push({ start: cue.at, end: cue.at + cue.duration })
  }
  return groups
}
export function soundtrack(initial?: AudioContext, offline = false) {
  let ctx = initial
  let output: GainNode | undefined
  let backing: GainNode | undefined
  let foley: GainNode | undefined
  let bed: GainNode | undefined
  let music: AudioBufferSourceNode | undefined
  let tail: AudioBufferSourceNode | undefined
  let offset = 0
  let began = 0
  let revision = 0
  let active = false
  let muted = false
  let voiceOnly = false
  let anchor = 0
  let position = 0
  let lastAdvance = 0
  const voices = new Set<AudioBufferSourceNode>()
  const layers = new Set<AudioBufferSourceNode>()
  const buffers = new Map<string, Promise<AudioBuffer | undefined>>()
  const decoded = new Map<string, AudioBuffer>()
  const controller = new AbortController()
  function load(name: string) {
    const context = ctx
    if (!context) return
    if (!buffers.has(name)) {
      buffers.set(name, fetch(voiceUrl(name), { signal: controller.signal })
        .then(response => {
          if (!response.ok) throw new Error('Unavailable annual audio')
          return response.arrayBuffer()
        })
        .then(data => context.decodeAudioData(data))
        .then(buffer => {
          if (!controller.signal.aborted) decoded.set(name, buffer)
          return buffer
        })
        .catch(() => { buffers.delete(name); return undefined }))
    }
    return buffers.get(name)
  }
  function prepare() {
    if (offline) return
    if (!ctx) ctx = unlock()
    if (!ctx) return
    if (ctx.state !== 'running') void ctx.resume().catch(() => {})
    if (output) return
    output = ctx.createGain()
    output.gain.value = muted ? 0 : 1
    output.connect(ctx.destination)
    backing = ctx.createGain()
    backing.gain.value = voiceOnly ? 0 : 1
    backing.connect(output)
    foley = ctx.createGain()
    foley.gain.value = .8
    foley.connect(backing)
    bed = ctx.createGain()
    bed.gain.value = 0
    bed.connect(backing)
    void load('greeting')
    void load('intro-bed')
    void load('solos')
    void load('lines')
    void load('sky')
    void load('effects')
  }
  // Start decoding within the user gesture. The player checks the current
  // chapter each frame so a stale fetch can never start an abandoned scene.
  function prepareVoice(cues: Cue[]) {
    prepare()
    for (const cue of cues) {
      void load(cue.file || 'lines')
      if (cue.file === 'greeting') void load('intro-bed')
    }
  }
  function voicePending(cues: Cue[]) {
    const loading = (file: string) => buffers.has(file) && !decoded.has(file)
    return cues.some(cue => {
      const file = cue.file || 'lines'
      return loading(file) || (file === 'greeting' && loading('intro-bed'))
    })
  }
  function mute(value: boolean) {
    muted = value
    if (ctx && output) output.gain.setTargetAtTime(value ? 0 : 1, ctx.currentTime, .012)
  }
  function isolate(value: boolean) {
    voiceOnly = value
    if (ctx && backing) backing.gain.setTargetAtTime(value ? 0 : 1, ctx.currentTime, .025)
  }
  function clearScene() {
    revision++
    for (const voice of voices) voice.stop()
    voices.clear()
    for (const layer of layers) layer.stop()
    layers.clear()
  }
  // Only spoken lines participate in the end-of-page gate. A stopped source
  // can fire ended after a seek, so remove just that source, never a new one.
  function segment(buffer: AudioBuffer | undefined, bus: GainNode, when: number, from: number,
    duration: number, group: Set<AudioBufferSourceNode>) {
    if (!ctx || !buffer || duration <= 0) return
    const source = ctx.createBufferSource()
    source.buffer = buffer
    source.connect(bus)
    group.add(source)
    source.onended = () => {
      group.delete(source)
      source.disconnect()
    }
    source.start(when, from, duration)
  }
  function stopMusic() {
    tail?.stop()
    tail = undefined
    if (music && ctx) {
      offset += ctx.currentTime - began
      music.stop()
      music = undefined
    }
  }
  function pause() {
    active = false
    clearScene()
    stopMusic()
  }
  function rest() {
    clearScene()
    if (!ctx || !bed) return
    bed.gain.cancelScheduledValues(ctx.currentTime)
    bed.gain.setTargetAtTime(.14, ctx.currentTime, .24)
  }
  function play(id: string, cues: Cue[], t: number, entering: boolean) {
    clearScene()
    prepare()
    position = t
    lastAdvance = performance.now()
    if (!ctx || !output || !bed || !backing || !foley) return
    tail?.stop()
    tail = undefined
    const context = ctx
    const now = context.currentTime
    anchor = now - t
    const version = revision
    const here = () => active && revision === version && !controller.signal.aborted
    active = true
    if (id === 'arrival') {
      stopMusic()
      offset = 0
      segment(decoded.get('intro-bed'), backing, now, t, 8 - t, layers)
    } else {
      const level = bed.gain
      level.cancelScheduledValues(now)
      level.setTargetAtTime(.28, now, .18)
      for (const span of ducking(cues)) {
        const after = span.end - t
        if (after <= 0) continue
        level.setTargetAtTime(.073, now + Math.max(0, span.start - t - .19), .055)
        level.setTargetAtTime(.28, now + after, .23)
      }
      const effect = effects.indexOf(id)
      if (entering && effect >= 0) {
        segment(decoded.get('effects'), foley, now, effect, 1, layers)
      }
      if (!music) void load('sky')?.then(buffer => {
        if (!buffer || !here() || !bed) return
        music = context.createBufferSource()
        music.buffer = buffer
        music.loop = true
        music.connect(bed)
        began = context.currentTime
        music.start(began, offset % buffer.duration)
      })
    }
    // After the wait limit, keep captions and skip missing audio for this
    // playthrough. A late download must never cut in halfway through a word.
    for (const cue of cues) {
      const buffer = decoded.get(cue.file || 'lines')
      const elapsed = Math.max(0, t - cue.at)
      if (!buffer || elapsed >= cue.duration) continue
      segment(buffer, output, now + Math.max(0, cue.at - t), cue.start + elapsed, cue.duration - elapsed, voices)
    }
  }
  function speaking() { return voices.size > 0 }
  function time() {
    const wall = performance.now()
    if (ctx && active) {
      const current = ctx.currentTime - anchor
      if (current > position) {
        position = current
        lastAdvance = wall
      }
      if (wall - lastAdvance < 1800) return position
      // A blocked or stalled audio device must not lock the entire report.
      // Cancel queued clips before switching to the silent caption clock.
      pause()
      lastAdvance = wall
    }
    return position + (wall - lastAdvance) / 1000
  }
  function finish() {
    clearScene()
    active = false
    if (ctx && music && bed) {
      bed.gain.cancelScheduledValues(ctx.currentTime)
      bed.gain.setTargetAtTime(0, ctx.currentTime, .36)
      music.stop(ctx.currentTime + 1.9)
      tail = music
      music = undefined
    }
    offset = 0
  }
  function dispose() {
    pause()
    controller.abort()
    buffers.clear()
    decoded.clear()
    void ctx?.close()
  }
  return { prepare, prepareVoice, voicePending, play, time, speaking, rest, pause, finish, mute, isolate, dispose }
}
