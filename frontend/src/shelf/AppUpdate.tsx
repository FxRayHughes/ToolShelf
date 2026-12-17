import { useEffect, useRef, useState } from 'react'
import { IconDownload, IconRefresh, IconLoader2 } from '@tabler/icons-react'
import { checkAppUpdate, queueAppUpdate, tasks, type AppRelease } from './api'
import { useSettings } from './i18n'
import './app-update.css'

export default function AppUpdate({ networkReady, close }: { networkReady: boolean; close: () => void }) {
  const { t } = useSettings()
  const [release, setRelease] = useState<AppRelease>()
  const [busy, setBusy] = useState<'checking' | 'sending'>()
  const [error, setError] = useState('')
  const [confirm, setConfirm] = useState<'download' | 'install'>()
  const [active, setActive] = useState(false)
  const mounted = useRef(false)
  const same = release?.current === release?.latest
  const canInstall = release?.available && !same

  useEffect(() => {
    mounted.current = true
    let stale = false
    const finished = (e: Event) => {
      if ((e as CustomEvent<{manager:string}[]>).detail.some(item => item.manager === 'toolshelf')) {
        stale = true
        setActive(false)
      }
    }
    window.addEventListener('toolshelf:finished',finished)
    void tasks().then(rows => {
      if (!stale) setActive(rows.some(row => row.manager === 'toolshelf' && ['queued','running','stopping'].includes(row.status)))
    }).catch(reason => { if (!stale) setError(String(reason)) })
    return () => { mounted.current = false; stale = true; window.removeEventListener('toolshelf:finished',finished) }
  }, [])

  const showTasks = () => {
    close()
    window.dispatchEvent(new Event('toolshelf:show-tasks'))
  }
  const check = async () => {
    setBusy('checking'); setError(''); setRelease(undefined); setConfirm(undefined)
    try { setRelease(await checkAppUpdate()) }
    catch (reason) { setError(String(reason)) }
    finally { setBusy(undefined) }
  }
  const submit = async () => {
    if (!release || !confirm || busy || active || !networkReady || (confirm === 'install' && !canInstall)) return
    setBusy('sending'); setError('')
    try {
      await queueAppUpdate(release.latest, confirm === 'install')
      if (mounted.current) showTasks()
    } catch (reason) { setError(String(reason)); setConfirm(undefined) }
    finally { setBusy(undefined) }
  }
  const disabled = !!busy || active || !networkReady
  return <section className="prefs-app-update" aria-busy={!!busy}>
    <div className="prefs-row">
      <div><h3>ToolShelf</h3><p>{t('当前版本','Current version')} · {release?.current ?? `v${__APP_VERSION__}`}</p></div>
      <button disabled={disabled} onClick={check}>{busy === 'checking' ? <IconLoader2 className="ts-spin"/> : <IconRefresh/>}
        {busy === 'checking' ? t('正在检查…','Checking…') : t('检查更新','Check for updates')}</button>
    </div>
    {!networkReady && <p role="alert">{t('请先在「代理与镜像」保存修改或放弃更改。','Save or discard your changes in Proxy & mirrors first.')}</p>}
    {active && <div className="prefs-row"><p>{t('已有应用更新任务。','An app update task is already pending.')}</p>
      <button disabled={!networkReady} onClick={showTasks}>{t('查看任务','View tasks')}</button></div>}
    {!release && !active && <p>{t('手动检查 GitHub 上的最新发布。可在「代理与镜像」中为 ToolShelf 应用更新单独配置网络。','Check the latest GitHub release manually. Configure ToolShelf updates separately under Proxy & mirrors.')}</p>}
    {error && <p role="alert">{error}</p>}
    {release && <div className="prefs-release">
      <h3 role="status">{canInstall ? t('发现新版本','Update available') : same ? t('已是最新版本','Up to date') : t('没有更新版本','No newer release')} · {release.latest}</h3>
      <p>{release.asset}{release.size > 0 && ` · ${(release.size / 1048576).toFixed(1)} MiB`}</p>
      {!confirm ? <div className="prefs-update-actions">
        {canInstall && <button className="primary" disabled={disabled} onClick={()=>setConfirm('install')}><IconDownload/>{t('下载并安装','Download and install')}</button>}
        {(canInstall || same) && <button disabled={disabled} onClick={()=>setConfirm('download')}>
          {same ? t('下载当前版本','Download current version') : t('仅下载','Download only')}</button>}
      </div> : <div className="prefs-update-confirm">
        <p>{confirm === 'install'
          ? t(`确认安装 ${release.latest}？成功后应用会自动关闭，请手动重新启动 ToolShelf。`,`Install ${release.latest}? After installation, ToolShelf will close. Reopen it manually.`)
          : t('更新包将保存到下载目录，不会安装。','The archive will be saved to Downloads without installing it.')}</p>
        <div className="prefs-update-actions">
          <button disabled={!!busy} onClick={()=>setConfirm(undefined)}>{t('取消','Cancel')}</button>
          <button className="primary" disabled={disabled} onClick={submit}>{confirm === 'install' ? t('确认安装','Confirm install') : t('确认下载','Confirm download')}</button>
        </div>
      </div>}
      <h3>{t('更新说明','Release notes')}</h3>
      <p className="prefs-release-notes">{release.notes?.trim() || t('此版本没有附加说明。','No notes for this release.')}</p>
    </div>}
  </section>
}
