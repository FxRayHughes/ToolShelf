import { useSyncExternalStore } from 'react'
import { localeRegistry } from '@/i18n/registry'
import { zhCN } from '@/i18n/locales/zh-CN'
import { enUS } from '@/i18n/locales/en-US'
import { themeRegistry } from '@/styles/themes/registry'
import { lightPreset } from '@/styles/themes/presets/light'
import { darkPreset } from '@/styles/themes/presets/dark'
import { obsidianPreset } from '@/styles/themes/presets/obsidian'

localeRegistry.register(zhCN, { default: true })
localeRegistry.register(enUS)
for (const preset of [lightPreset, darkPreset, obsidianPreset]) themeRegistry.register(preset)
export const languages = { zh: localeRegistry.get('zh-CN'), en: localeRegistry.get('en-US') }
export const themes = themeRegistry.list()
export type Preferences = {
  language: 'zh' | 'en'
  theme: string
  layout: 'normal' | 'compact' | 'wide'
  showPaths: boolean
  showVersions: boolean
  pageSize: number
}
const defaults: Preferences = { language: 'zh', theme: 'auto', layout: 'normal', showPaths: true, showVersions: true, pageSize: 100 }
const key = 'toolshelf:preferences:v1'
export const sizes = [50, 100, 200, 500]
const listeners = new Set<() => void>()
const translations = { zh: (zh:string, _en:string) => zh, en: (_zh:string, en:string) => en }
function load(): Preferences {
  try {
    const v: Partial<Preferences> = JSON.parse(localStorage.getItem(key) || '{}')
    return {
      language: v.language === 'en' ? 'en' : 'zh',
      theme: v.theme && themeRegistry.has(v.theme) ? v.theme : 'auto',
      layout: v.layout === 'compact' || v.layout === 'wide' ? v.layout : 'normal',
      showPaths: v.showPaths !== false, showVersions: v.showVersions !== false,
      pageSize: v.pageSize && sizes.includes(v.pageSize) ? v.pageSize : defaults.pageSize,
    }
  } catch { return defaults }
}
let prefs = load()
let saved = true
const subscribe = (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener) } }
const snapshot = () => prefs
export function changeSettings(patch: Partial<Preferences>) {
  prefs = { ...prefs, ...patch }
  try { localStorage.setItem(key, JSON.stringify(prefs)); saved = true } catch { saved = false }
  listeners.forEach(listener => listener())
}
export function useSettings() {
  const state = useSyncExternalStore(subscribe, snapshot)
  return { ...state, t: translations[state.language], saved }
}
