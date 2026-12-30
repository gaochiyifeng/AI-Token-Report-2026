import { inject, onBeforeUnmount, provide, type InjectionKey } from 'vue'

const key: InjectionKey<(name: string) => string> = Symbol('annual-illustration')
const original = (name: string) => `/annual-2026/${name}.webp${name === 'ernie' ? '?v=4' : ''}`

export function useIllustration() {
  return inject(key, original)
}

// Keep the few MB of public artwork for one viewing. Image hints alone can be
// evicted between chapters, or ignored altogether when HTTP caching is off.
export function provideIllustrations() {
  const urls = new Map<string, string>()
  const pending = new Map<string, Promise<void>>()
  const controller = new AbortController()
  const { signal } = controller
  provide(key, name => urls.get(name) ?? original(name))
  onBeforeUnmount(() => {
    controller.abort()
    for (const url of urls.values()) URL.revokeObjectURL(url)
    urls.clear()
  })
  async function load(name: string) {
    try {
      const response = await fetch(original(name), { signal })
      if (!response.ok || !response.headers.get('content-type')?.startsWith('image/')) return
      const file = await response.blob()
      if (!signal.aborted && file.size) urls.set(name, URL.createObjectURL(file))
    } catch {
      // A failed preload can still use the original image URL on entry.
    } finally {
      pending.delete(name)
    }
  }
  function preload(name: string) {
    if (urls.has(name) || signal.aborted) return
    if (!pending.has(name)) pending.set(name, load(name))
    return pending.get(name)
  }
  return { preload, ready: (names: string[]) => names.every(name => !pending.has(name)) }
}
