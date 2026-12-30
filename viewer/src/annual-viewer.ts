import { createApp } from 'vue'
import AnnualPlayer from './views/AnnualPlayer.vue'
import type { AnnualReport } from './components/annual/report'
import './views/annual-guest.css'

// The loopback parent is bound by the local HTTP server, never a query parameter.
const parent = document.querySelector<HTMLMetaElement>('meta[name="collector"]')?.content
if (parent && /^http:\/\/127\.0\.0\.1:\d+$/.test(parent) && window.parent !== window) {
  const close = () => window.parent.postMessage('starletter:close', parent)
  const start = (event: MessageEvent) => {
    if (event.source !== window.parent || event.origin !== parent || event.data?.type !== 'starletter:report') return
    const report: AnnualReport = event.data.report
    if (report?.scope !== 'personal' || !report.totals?.tokens || !report.families?.length) return
    window.removeEventListener('message', start)
    const app = createApp(AnnualPlayer, { localReport: report, offline: event.data.offline === true, onClose: close })
    app.mount('#app')
    window.addEventListener('pagehide', () => app.unmount(), { once: true })
    window.parent.postMessage('starletter:playing', parent)
  }
  window.addEventListener('message', start)
  window.parent.postMessage('starletter:ready', parent)
}
