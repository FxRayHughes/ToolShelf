import { useEffect, useState } from 'react'
import { updates, type Item, type Manager, type Updates } from './api'

// One query per source inventory, shared across detail selections until refresh.
const checks = new WeakMap<Item[], Promise<Updates>>()

export const supportsUpdate = (manager: Manager, item: Item) => item.active &&
  (!item.linked && !item.referenced || (manager !== 'mise' && item.ownerUpdate === true))

export function useUpdate(manager: Manager, inventory: Item[], item: Item) {
  const enabled = supportsUpdate(manager, item) && ['mise', 'npm', 'pnpm', 'brew', 'go', 'scoop', 'winget'].includes(manager)
    && (manager !== 'go' || /^v\d+\.\d+\.\d+(-[\w.-]+)?(\+incompatible)?$/.test(item.version))
  const [result, setResult] = useState<{ inventory: Item[]; data?: Updates }>()
  useEffect(() => {
    if (!enabled) return
    let live = true
    const check = checks.get(inventory) ?? updates(manager)
    checks.set(inventory, check)
    check.then(data => {
      if (live) setResult({ inventory, data: data && typeof data === 'object' && !Array.isArray(data) ? data : undefined })
    }, () => {
      checks.delete(inventory)
      if (live) setResult({ inventory })
    })
    return () => { live = false }
  }, [enabled, inventory, manager])
  if (!enabled) return { status: 'manual' }
  if (manager === 'winget' && (!item.version || /^unknown$/i.test(item.version))) return { status: 'unknown' }
  if (result?.inventory !== inventory) return { status: 'checking' }
  if (!result.data) return { status: 'failed' }
  const key = Object.hasOwn(result.data, item.name) ? item.name : manager === 'winget' || manager === 'scoop'
    ? Object.keys(result.data).find(id => id.toLowerCase() === item.name.toLowerCase()) : undefined
  if (!key) return { status: 'current' }
  const update = result.data[key]
  if (!update?.latest || update.latest.toLowerCase() === 'unknown') return { status: 'failed' }
  if (update?.current && update.current !== item.version) return { status: 'failed' }
  if (update.latest === item.version) return { status: 'current' }
  return { status: 'available', latest: update.latest }
}
