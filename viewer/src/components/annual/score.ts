import lines from './lines.json'
import solos from './solos.json'
import { cast, type AnnualReport, type Chapter } from './report'

export type Cue = { at: number; start: number; duration: number; text: string; actor: string; file?: 'solos' | 'greeting' }
export type Performer = { id: string; name: string; color: string; returning: boolean }
export interface Sequence { actors: Performer[]; cues: Cue[]; length: number }
export const wishes = [
  { id: 'code', label: '写个小工具' },
  { id: 'art', label: '画个新世界' },
  { id: 'learn', label: '学点新东西' }
] as const
export type Wish = typeof wishes[number]['id']

// Keep the invitation cast independent of which families counted toward usage.
export function ensemble(report: AnnualReport): Sequence {
  const ranks = new Map(report.families.filter(f => f.requests > 0)
    .sort((a, b) => b.tokens - a.tokens).map((f, i) => [f.name, i]))
  const actors = [...cast].filter(([name]) => !['Hunyuan', 'MiniMax', 'Grok'].includes(name) || ranks.has(name)).sort(([a], [b]) => (ranks.get(a) ?? 99) - (ranks.get(b) ?? 99))
    .map(([key, [id, color]]) => ({
      id, color, name: key === 'GPT' ? 'ChatGPT' : key, returning: ranks.has(key)
    }))
  let at = .43
  const cues = actors.map(actor => {
    const line = lines[`${actor.id}-${actor.returning ? 'used' : 'new'}` as keyof typeof lines]
    const cue = { at, actor: actor.id, ...line }
    at += line.duration + .32
    return cue
  })
  actors.push({ id: 'host', name: '站娘', color: '#e1baff', returning: true })
  at += .06
  cues.push({ at, actor: 'host', ...lines.host })
  return { actors, cues, length: at + lines.host.duration + .95 }
}

export function timing(scene: Chapter, ending: Sequence, wish?: Wish) {
  if (scene.id === 'finale') return ending
  const cues: Cue[] = []
  if (scene.id === 'memory') {
    const line = wish ? lines[`wish-${wish}`] : lines.wish
    return { length: line.duration + (wish ? 1.1 : 2.4), cues: [{ at: wish ? .2 : .32, actor: 'host', ...line }] }
  }
  if (scene.id === 'orbits') cues.push({ at: .32, actor: 'host', ...lines.orbits })
  if (scene.id === 'arrival') cues.push({ at: 0, actor: 'host', start: 0, duration: 8, text: '', file: 'greeting' })
  const key = scene.id
  if (Object.prototype.hasOwnProperty.call(solos, key)) {
    cues.push({ at: .32, actor: scene.family ? scene.id : 'host', file: 'solos', ...solos[key as keyof typeof solos] })
  }
  const seconds: Record<string, number> = {
    open: 0, arrival: 8.35, orbits: 4.6, moments: 4.2, footprints: 4.2, end: 0
  }
  // Leave room after the last word for the subtitle and the page fade.
  // The intro is synchronized to a fixed eight-second video.
  const floor = seconds[scene.id] ?? 3.12
  const length = scene.id === 'arrival' ? floor :
    Math.max(floor, ...cues.map(c => c.at + c.duration + .92))
  return { length, cues }
}
