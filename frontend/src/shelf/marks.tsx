import {
  IconBrandAndroid, IconBrandGit, IconBrandGithub, IconBrandGitlab, IconBrandGolang,
  IconBrandNodejs, IconBrandNpm, IconBrandOpenai, IconBrandPnpm, IconBrandPython,
  IconBrandRust, IconBrandVite, IconBrandVscode, IconBrandYarn,
  IconCoffee, IconCode, IconPackage, IconSparkles, IconStack2, IconTerminal2,
  IconTopologyStar3, IconPuzzle,
} from '@tabler/icons-react'
import type { Manager } from './api'
import { native } from '@platform'
import type { Source } from './platform/types'

const globalInstall = ['将全局安装该软件包，替换此来源中的原有版本。', 'This global installation will replace the existing version from this source.'] as const
const common: Source[] = [
  { id: 'mise', title: 'mise', icon: IconStack2, color: '#6552ce', sample: 'node', versioned: true, install: ['安装后将设为全局版本。', 'This version will become the global default.'] },
  { id: 'npm', title: 'npm', icon: IconBrandNpm, color: '#c4343a', sample: '@openai/codex', versioned: true, install: globalInstall },
  { id: 'pnpm', title: 'pnpm', icon: IconBrandPnpm, color: '#ba7500', sample: 'typescript', versioned: true, install: globalInstall },
]
export const defaults = common.map(m => m.id)
const optional: Source[] = [
  { id: 'go', title: 'Go', icon: IconBrandGolang, color: '#008aa6', sample: 'github.com/wailsapp/wails/v3/cmd/wails3', versioned: true,
    install: ['安装到当前 Go 环境。请输入完整命令包路径，版本号可填 v1.2.3。', 'Install into the current Go environment. Enter a full command package path and optionally a version like v1.2.3.'],
    remove: ['仅移除当前 Go 环境中的该可执行文件，不影响其他环境和模块缓存。', 'Remove only this executable from the current Go environment. Other environments and the module cache are unchanged.'] },
  { id: 'cargo', title: 'Cargo', icon: IconBrandRust, color: '#9c4620', sample: 'ripgrep' },
  { id: 'dotnet', title: '.NET', icon: IconCode, color: '#6638aa', sample: 'dotnet-ef' },
  { id: 'pipx', title: 'pipx', icon: IconBrandPython, color: '#37739b', sample: 'black' },
  { id: 'uv', title: 'uv', icon: IconSparkles, color: '#7054b8', sample: 'ruff' },
  { id: 'bun', title: 'Bun', icon: IconPuzzle, color: '#b76b34', sample: 'typescript' },
  ...native,
]
const registry = new Map([...common, ...optional].map(source => [source.id, source]))
export const available = (names: string[]) => [...defaults, ...optional.filter(m => names.includes(m.id)).map(m => m.id)]
export const info = (manager: Manager) => registry.get(manager)!

const brands: Record<string, [typeof IconPackage, string]> = {
  java: [IconCoffee, '#d65a23'], maven: [IconCoffee, '#ad3868'],
  python: [IconBrandPython, '#2e72a7'], node: [IconBrandNodejs, '#31814b'],
  rust: [IconBrandRust, '#9c4620'], zig: [IconCode, '#b06e00'], gh: [IconBrandGithub, '#222837'],
  glab: [IconBrandGitlab, '#e85e25'], git: [IconBrandGit, '#d94528'], 'vscode-cli': [IconBrandVscode, '#147ac4'],
  codex: [IconBrandOpenai, '#23574b'], claude: [IconSparkles, '#c6643c'], 'claude-code': [IconSparkles, '#c6643c'],
  codegraph: [IconTopologyStar3, '#5360ba'], opencode: [IconTerminal2, '#333e57'], yarn: [IconBrandYarn, '#2684a6'],
  'android-cli': [IconBrandAndroid, '#208354'], vp: [IconBrandVite, '#724ac5'],
  'vite-plus': [IconBrandVite, '#724ac5'], wails3: [IconBrandGolang, '#009796'],
}
for (const m of registry.values()) brands[m.id] = [m.icon, m.color]
const palette = ['#5057b8', '#13877d', '#a46528', '#9360b9', '#3277a3', '#b8506d']

export function Mark({ name, size = 35 }: { name: string; size?: number }) {
  const key = name.toLowerCase().split(/[/:]/).pop() || name
  const [Glyph, color] = Object.hasOwn(brands, key) ? brands[key]! : [IconPackage, palette[name.charCodeAt(0) % palette.length]!] as const
  return <span className="ts-mark" aria-hidden="true" style={{ color, width: size, height: size,
    backgroundColor: `${color}10`, borderRadius: size * .26 }}>
    <Glyph size={Math.round(size * (size < 30 ? .8 : .63))} stroke={size >= 60 ? 1.55 : 1.85} />
  </span>
}

export function Logo() {
  return <svg width="35" height="35" viewBox="0 0 36 36" aria-hidden="true">
    <rect width="36" height="36" rx="10" fill="#5847d8" />
    <path d="m6 22 12 6 12-6v3l-12 6-12-6z" fill="#b8b2ff" />
    <path d="m6 16.5 12 6 12-6v3l-12 6-12-6z" fill="#dfdeff" />
    <path d="M6 12 18 6l12 6v2l-12 6-12-6z" fill="white" />
    <path d="m12 12 6 3 6-3" fill="none" stroke="#6b60df" strokeLinecap="round" strokeWidth="2" />
  </svg>
}
