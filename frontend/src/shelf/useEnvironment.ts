import { useEffect, useMemo, useState } from 'react'
import { environmentList, type Item, type Manager } from './api'

const runtimes: Partial<Record<Manager, string[]>> = {
  go: ['go'], npm: ['node', 'npm'], pnpm: ['node', 'pnpm'], cargo: ['rust', 'cargo'],
  dotnet: ['dotnet'], bun: ['bun'], pipx: ['python', 'pipx'], uv: ['python', 'uv'],
}
const names: Record<string, string> = { go: 'Go', node: 'Node', rust: 'Rust', python: 'Python', dotnet: '.NET', bun: 'Bun' }
export type Choice = { key: string; label: string; tool: string; version: string }
type Snapshot = { choice: Choice; items: Item[]; error?: string }

// A shared copy supersedes only the same command and version, not a different
// release or another Go module that happens to produce the same executable.
const identity = (item: Item) => JSON.stringify([item.command || item.name, item.version.replace(/^v(?=\d)/, '')])
const backends: Partial<Record<Manager, string>> = {
  go: 'go', npm: 'npm', pnpm: 'npm', bun: 'npm', cargo: 'cargo', dotnet: 'dotnet', pipx: 'pypi', uv: 'pypi',
}

// Mirrors retain the original mise name for every action and update query.
export function miseTools(manager: Manager, mise: Item[]) {
  const backend = backends[manager]
  if (!backend) return []
  const prefix = `${backend}:`
  const active = new Set(mise.filter(i => i.active && i.name.startsWith(prefix)).map(i => i.name))
  return mise.filter(i => active.has(i.name))
}

export function withoutManaged(items: Item[], mirrors: Item[]) {
  if (!mirrors.length) return items
  const managed = new Set(mirrors.filter(i => i.active).map(i => identity({ ...i, name: i.name.slice(i.name.indexOf(':') + 1) })))
  return items.filter(item => item.referenced || item.ownerUpdate || item.pinned || !managed.has(identity(item)))
}

export function mergeShared(manager: Manager, items: Item[], sharedNpm: Item[] = []) {
  if (manager !== 'go' && manager !== 'npm') return items
  const shared = manager === 'go' ? items.filter(i => i.goEnv === 'GOPATH') : sharedNpm
  if (!shared.length) return items
  const copies = new Map(shared.map(i => [identity(i), { ...i, shared: true }]))
  const globals = new Set(copies.keys())
  const merged: Item[] = []
  for (const item of items) {
    const key = identity(item)
    if (!globals.has(key)) merged.push(item)
    else if (item.active && copies.delete(key)) merged.push({ ...item, shared: true })
  }
  return [...merged, ...copies.values()]
}

export function useEnvironment(source: Manager | undefined, mise: Item[] | undefined, packages: Item[] | undefined) {
  const [key, select] = useState('')
  const [snapshot, setSnapshot] = useState<Snapshot>()
  const { choices, current } = useMemo(() => {
    const choices: Choice[] = [], current: string[] = []
    for (const tool of (source && runtimes[source]) || []) {
      const rows = mise?.filter(i => i.name === tool).sort((a,b) => b.version.localeCompare(a.version, 'en', {numeric:true})) ?? []
      for (const { version, active } of rows) {
        const label = `${names[tool] ?? tool} ${version}`
        if (active) current.push(label)
        else choices.push({ key: tool + version, tool, version, label })
      }
    }
    if (source === 'go') {
      for (const item of packages ?? []) {
        if (item.active || item.shared || !item.goEnv || choices.some(c => c.key === item.goEnv)) continue
        choices.push({ key: item.goEnv, tool: 'go', version: '', label: item.goEnv })
      }
    }
    return { choices, current: current.join(' · ') }
  }, [source, mise, packages])
  const choice = choices.find(c => c.key === key)
  useEffect(() => {
    if (!choice || !source || source === 'go') return
    let live = true
    environmentList(source, choice.tool, choice.version).then(items => {
      if (live) setSnapshot({ choice, items })
    }, error => {
      if (live) setSnapshot({ choice, items: [], error: String(error) })
    })
    return () => { live = false }
  }, [choice, source])
  const view = snapshot?.choice === choice ? snapshot : undefined
  const items = useMemo(() => {
    if (source === 'go') return packages?.filter(item => choice ? !item.shared && !item.active && item.goEnv === choice.key : item.active || item.shared)
    if (!choice) return packages
    // npm has a separate shared prefix. Other CLI managers use their global inventory.
    const shared = new Set(packages?.filter(i => i.shared || (source !== 'npm' && i.active && !i.linked)).map(identity))
    return withoutManaged(view?.items ?? [], miseTools(source!, mise ?? [])).filter(i => !shared.has(identity(i)))
  }, [source, packages, choice, view, mise])
  return { choices, current, choice, select, items, error: view?.error, loading: !!choice && source !== 'go' && !view }
}
