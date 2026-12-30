import { copyFileSync, mkdirSync, statSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const path = relative => fileURLToPath(new URL(relative, import.meta.url))
if (!statSync(path('../cmd/collector/viewer.go')).isFile()) throw Error('Missing Go client')
const files = ['player.js', 'style.css']
for (const file of files) {
  if (!statSync(path(`./viewer-dist/${file}`)).isFile()) throw Error('Build the player first')
}
mkdirSync(path('../cmd/collector/player/'), { recursive: true })
for (const file of files) {
  copyFileSync(path(`./viewer-dist/${file}`), path(`../cmd/collector/player/${file}`))
}
