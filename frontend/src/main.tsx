import { useLayoutEffect, useMemo } from 'react'
import { createRoot } from 'react-dom/client'
import { MantineProvider } from '@mantine/core'
import { useColorScheme } from '@mantine/hooks'
import '@mantine/core/styles.css'
import { buildMantineTheme, buildCssVariablesResolver } from '@/styles/themes/buildMantineTheme'
import { themeRegistry } from '@/styles/themes/registry'
import { languages, useSettings } from './shelf/i18n'
import Shelf from './shelf/Shelf'
import Titlebar from './shelf/Titlebar'

function Root() {
  const { language, theme, layout } = useSettings()
  const system = useColorScheme('light', { getInitialValueInEffect: false })
  const preset = themeRegistry.get(theme === 'auto' ? `foundation-${system}` : theme)
  const compiled = useMemo(() => buildMantineTheme(preset), [preset])
  const vars = useMemo(() => buildCssVariablesResolver(preset), [preset])
  useLayoutEffect(() => {
    document.documentElement.lang = languages[language].code
    document.documentElement.dataset.layout = layout
  }, [language, layout])
  return <MantineProvider theme={compiled} cssVariablesResolver={vars} forceColorScheme={preset.mode}>
    <Titlebar />
    <Shelf />
  </MantineProvider>
}
createRoot(document.getElementById('root')!).render(<Root />)
