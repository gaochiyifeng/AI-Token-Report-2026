import { ducking, effects, voiceUrl } from '../annualAudio'
import type { Cue } from '../score'

export async function mix(id: string, index: number, cues: Cue[], seconds: number, signal: AbortSignal) {
  const context = new OfflineAudioContext(2, Math.round(seconds * 48000), 48000)
  const fx = effects.indexOf(id)
  const tracks = new Set([id === 'arrival' ? 'intro-bed' : 'sky', ...cues.map(c => c.file || 'lines')])
  if (fx >= 0) tracks.add('effects')
  const decoded = new Map<string, AudioBuffer>()
  await Promise.all([...tracks].map(async name => {
    const response = await fetch(voiceUrl(name), { signal })
    if (!response.ok) throw Error('Missing audio')
    decoded.set(name, await context.decodeAudioData(await response.arrayBuffer()))
  }))
  signal.throwIfAborted()
  const master = context.createGain()
  master.connect(context.destination)
  // The fade begins only in the non-verbal tail. A page always starts with its own score.
  const last = Math.max(0, ...cues.map(c => c.at + c.duration))
  master.gain.setValueAtTime(0, 0).linearRampToValueAtTime(1, .045)
    .setValueAtTime(1, Math.max(last + .02, seconds - .68)).linearRampToValueAtTime(0, seconds - .015)
  function part(name: string, at: number, from: number, len: number, gain = 1, loop = false) {
    const buffer = decoded.get(name)
    if (!buffer || (!loop && buffer.duration < from + len - .035)) throw Error('Incomplete audio segment')
    const bus = context.createGain()
    bus.gain.value = gain
    bus.connect(master)
    const src = context.createBufferSource()
    src.buffer = buffer
    src.loop = loop
    src.connect(bus)
    src.start(at, from % buffer.duration, len)
    return bus.gain
  }
  if (id === 'arrival') part('intro-bed', 0, 0, 8)
  else {
    const gain = part('sky', 0, (index * 9 + 3) % 48, seconds, 0, true)
    gain.setTargetAtTime(cues.length ? .28 : .44, 0, .115)
    for (const span of ducking(cues)) {
      gain.setTargetAtTime(.073, Math.max(.001, span.start - .19), .055)
      gain.setTargetAtTime(.28, span.end, .28)
    }
  }
  if (fx >= 0) part('effects', 0, fx, 1, .8)
  for (const cue of cues) part(cue.file || 'lines', cue.at, cue.start, cue.duration)
  const rendered = await context.startRendering()
  signal.throwIfAborted()
  let max = 0
  for (let i = 0; i < 2; i++) {
    const channel = rendered.getChannelData(i)
    for (let n = 0; n < channel.length; n++) max = Math.max(max, Math.abs(channel[n]))
  }
  if (max < .0005 || !Number.isFinite(max)) throw Error('Silent audio')
  if (max > .84) for (let i = 0; i < 2; i++) {
    const ch = rendered.getChannelData(i)
    for (let n = 0; n < ch.length; n++) ch[n] *= .84 / max
  }
  return rendered
}
