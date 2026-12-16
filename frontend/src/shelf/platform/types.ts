import type { IconPackage } from '@tabler/icons-react'
import type { Manager } from '../api'

export interface Source {
  id: Manager
  title: string
  icon: typeof IconPackage
  color: string
  sample: string
  versioned?: boolean
  noRemoval?: boolean
  install?: readonly [string, string]
  remove?: readonly [string, string]
  warning?: readonly [string, string]
}
