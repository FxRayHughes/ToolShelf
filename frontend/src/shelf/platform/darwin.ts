import { brew } from './brew'
import { IconBrandAppstore, IconAnchor } from '@tabler/icons-react'
import type { Source } from './types'

export const shortcut = '⌘ K'
export const native: Source[] = [
  brew,
  { id: 'port', title: 'MacPorts', icon: IconAnchor, color: '#29679b', sample: 'ripgrep', warning: ['MacPorts 可能需要管理权限。请核对依赖和系统授权提示。', 'MacPorts may need administrator rights. Check dependencies and review any system prompts.'] },
  { id: 'mas', title: 'App Store', icon: IconBrandAppstore, color: '#187ad9', sample: '497799835', noRemoval: true,
    install: ['请填写应用的数字 ID。安装前请确认已登录 App Store 并获取该应用。', 'Enter the numeric app ID. Sign in to the App Store and acquire the app first.'], warning: ['App Store 可能需要验证账户。移除应用请使用系统工具。', 'The App Store may ask you to verify your account. Use system tools to remove apps.'] },
]
