import { readdirSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineLoader } from 'vitepress'

export interface LayerRow {
  kind: string
  count: number
  nodes: string[]
  fields: string[]
}

// Structural keys are not knowledge: these describe wiring, not what the layer must know.
const structural = new Set(['kind', 'summary', 'body', 'tools', 'docs', 'tests', 'refs', 'paths', 'command', 'dependsOn', 'dir', 'timeout', 'code', 'start', 'steps'])
const order = ['workflow', 'business', 'module', 'code', 'doc']
const nodesDir = resolve(dirname(fileURLToPath(import.meta.url)), '../../../.freshfish/nodes')

export default defineLoader({
  watch: [nodesDir + '/*.json'],
  load(): LayerRow[] {
    const defs = readdirSync(nodesDir)
      .filter((name) => name.endsWith('.json'))
      .map((name) => {
        const id = name.slice(0, -'.json'.length)
        return { id, ...(JSON.parse(readFileSync(resolve(nodesDir, name), 'utf8')) as Record<string, unknown>) }
      })

    return order.map((kind) => {
      const nodes = defs.filter((d) => d.kind === kind)
      const fields = new Set<string>()
      for (const node of nodes) {
        for (const key of Object.keys(node)) {
          if (key !== 'id' && !structural.has(key)) fields.add(key)
        }
      }
      return { kind, count: nodes.length, nodes: nodes.map((d) => d.id).sort(), fields: [...fields].sort() }
    })
  },
})
