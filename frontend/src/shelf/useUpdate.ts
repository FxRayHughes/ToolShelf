import { useEffect, useState } from 'react'
import { updates, type Item, type Manager, type Updates } from './api'

// One query per source inventory, shared across detail selections until refresh.
const checks = new WeakMap<Item[], Promise<Updates>>()

export function useUpdate(manager: Manager, inventory: Item[], item: Item) {
  const enabled = item.active && !item.linked && ['mise', 'npm', 'pnpm', 'brew', 'go'].includes(manager)
    && (manager !== 'go' || /^v\d+\.\d+\.\d+(-[\w.-]+)?(\+incompatible)?$/.test(item.version))
  const [result, setResult] = useState<{ inventory: Item[]; data?: Updates }>()
  useEffect(() => {
    if (!enabled) return
    let live = true
    const check = checks.get(inventory) ?? updates(manager)
    checks.set(inventory, check)
    check.then(data => {
      if (live) setResult({ inventory, data })
    }, () => {
      checks.delete(inventory)
      if (live) setResult({ inventory })
    })
    return () => { live = false }
  }, [enabled, inventory, manager])
  if (!enabled) return { status: 'manual' }
  if (result?.inventory !== inventory) return { status: 'checking' }
  if (!result.data) return { status: 'failed' }
  const update = Object.hasOwn(result.data, item.name) ? result.data[item.name] : undefined
  if (update?.current && update.current !== item.version) return { status: 'failed' }
  if (!update || update.latest === item.version) return { status: 'current' }
  return { status: 'available', latest: update.latest }
}
