import { IconBrandDebian, IconBoxMultiple, IconPacman, IconCube, IconBrandUbuntu, IconMountain, IconLeaf } from '@tabler/icons-react'
import { brew } from './brew'
import type { Source } from './types'

const warning = ['此操作会修改系统软件包，可能连带变更依赖或影响系统服务。请在系统授权窗口或终端中核对变更后再确认。', 'This changes system packages and may affect dependencies or services. Check the changes in the system prompt or terminal before approving.'] as const
export const shortcut = 'Ctrl K'
export const native: Source[] = [
  brew,
  { id: 'apt', title: 'APT', icon: IconBrandDebian, color: '#aa2651', sample: 'ripgrep', warning },
  { id: 'dnf', title: 'DNF', icon: IconBoxMultiple, color: '#3765a6', sample: 'ripgrep', warning },
  { id: 'pacman', title: 'Pacman', icon: IconPacman, color: '#0577ad', sample: 'ripgrep', warning },
  { id: 'snap', title: 'Snap', icon: IconBrandUbuntu, color: '#c84a1d', sample: 'hello-world', warning },
  { id: 'flatpak', title: 'Flatpak', icon: IconCube, color: '#2486c9', sample: 'org.gnome.Calculator', warning: ['请核对应用 ID、软件源和应用访问权限。', 'Verify the app ID, package source and requested permissions.'] },
  { id: 'zypper', title: 'Zypper', icon: IconLeaf, color: '#378441', sample: 'ripgrep', warning },
  { id: 'apk', title: 'APK', icon: IconMountain, color: '#247799', sample: 'ripgrep', warning },
]
