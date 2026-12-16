import { IconBox, IconBrandWindows, IconCandy } from '@tabler/icons-react'
import type { Source } from './types'

export const shortcut = 'Ctrl K'
export const native: Source[] = [
  { id: 'scoop', title: 'Scoop', icon: IconBox, color: '#2271ca', sample: 'ripgrep',
    remove: ['Scoop 将卸载该应用及其所有历史版本。该操作无法撤销。', 'Scoop will uninstall this app and all its previous versions. This cannot be undone.'] },
  { id: 'winget', title: 'WinGet', icon: IconBrandWindows, color: '#1571be', sample: 'Microsoft.PowerToys', versioned: true,
    install: ['请填写完整的软件包 ID。留空版本号将安装最新可用版本。', 'Enter the full package ID. Leave the version blank to install the latest release.'],
    warning: ['仅支持 winget 源。可能弹出系统授权窗口，部分协议需先在终端中确认。', 'Only the winget source is supported. You may need to approve system prompts or accept agreements in a terminal first.'] },
  { id: 'choco', title: 'Chocolatey', icon: IconCandy, color: '#8c5636', sample: 'ripgrep',
    warning: ['Chocolatey 可能需要管理员权限。变更可能影响所有用户，请核对包来源和权限。', 'Chocolatey may need administrator rights and affect all users. Check the source and permissions.'] },
]
