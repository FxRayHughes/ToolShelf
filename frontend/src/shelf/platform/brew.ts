import { IconBeer } from '@tabler/icons-react'
import type { Source } from './types'

export const brew: Source = {
  id: 'brew', title: 'Homebrew', icon: IconBeer, color: '#a76908', sample: 'ripgrep',
  warning: ['操作会影响共享此 Homebrew 环境的其他工具，请先确认依赖关系。', 'Check dependencies first. Other tools sharing this Homebrew environment may be affected.'],
}
