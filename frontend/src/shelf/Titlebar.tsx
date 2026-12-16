import { useEffect, useState } from 'react'
import { Window } from '@wailsio/runtime'
import { useWindowControls } from '../components/TitleBar/useWindowControls'
import { useSettings } from './i18n'
import './titlebar.css'

declare const __SHELF_OS__: 'darwin' | 'linux' | 'windows'

function Captions() {
  const { t } = useSettings()
  const controls = useWindowControls()
  const [max, setMax] = useState(false)
  useEffect(() => {
    let frame = 0
    const read = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => { void Window.IsMaximised().then(setMax).catch(() => {}) })
    }
    read()
    window.addEventListener('resize', read)
    return () => { cancelAnimationFrame(frame); window.removeEventListener('resize', read) }
  }, [])
  const buttons = [
    [t('最小化','Minimize'), 'M3 8h10', controls.minimise],
    [max ? t('还原','Restore') : t('最大化','Maximize'), max ? 'M3 5h8v8H3z M5 5V3h8v8h-2' : 'M3 3h10v10H3z', controls.toggleMaximise],
    [t('关闭','Close'), 'M3 3l10 10M13 3L3 13', controls.close],
  ] as const
  return <div className="ts-captions">{buttons.map(([label, glyph, handler],index) =>
    <button key={index} type="button" onClick={handler} aria-label={label} title={label}>
      <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16"><path d={glyph} stroke="currentColor" fill="none" /></svg>
    </button>
  )}</div>
}

export default function Titlebar() {
  return <header className={`ts-window-title ts-${__SHELF_OS__}`}>
    <span>ToolShelf</span>
    {__SHELF_OS__ !== 'darwin' && <Captions />}
  </header>
}
