import { useEffect, useRef, useState } from 'react'
import { IconAlertTriangle, IconLoader2, IconX } from '@tabler/icons-react'
import { enqueue, enqueueShare, previewShare, type Action, type Manager, type ShareRequest, type SharePlan } from './api'
import { Mark, info } from './marks'
import { useSettings } from './i18n'

export type Request = { manager: Manager; action: Exclude<Action, 'clean'|'takeover'|'relocate'>; name: string; version: string; latest?: string; share?: ShareRequest }

export default function Operation({ initial, close, sources }: {
  initial: Request; close: () => void; sources: Manager[]
}) {
  const { t } = useSettings()
  const dialog = useRef<HTMLDialogElement>(null)
  const [request, setRequest] = useState(initial)
  const { manager, action, name, version } = request
  const source = info(manager)
  const canEdit = action === 'install' || action === 'download'
  const [phase, setPhase] = useState<'edit' | 'confirm' | 'running' | 'error'>(canEdit ? 'edit' : 'confirm')
  const [output, setOutput] = useState('')
  const [plan, setPlan] = useState<SharePlan>()
  useEffect(() => {
    if (!request.share) return
    let live = true
    previewShare(request.share).then(value => { if (live) setPlan(value) }, error => {
      if (live) setOutput(String(error))
    })
    return () => { live = false }
  }, [request.share])
  useEffect(() => {
    const element = dialog.current!
    element.showModal()
    return () => element.close()
  }, [])
  const submit = async () => {
    if (phase === 'edit') {
      if (!name.trim()) return
      setRequest({ ...request, name: name.trim(), version: source.versioned ? version.trim() : '' })
      setPhase('confirm')
      return
    }
    if (phase !== 'confirm') return
    if (action === 'share' && (!plan || plan.shared || !request.share)) return
    setPhase('running')
    try {
      if (action === 'share') await enqueueShare(request.share!, plan!.target)
      else await enqueue(manager, action, name, version)
      close()
    } catch (error) {
      setOutput(String(error))
      setPhase('error')
    }
  }
  const details = {
    share: plan?.shared ? t('此版本已全局共享，无需重复提取。','This version is already shared.')
      : plan?.mise ? t('将通过 mise 安装并固定此全局版本，保留原环境。请确认安装来源可信。','Install and pin this version globally with mise, keeping the original copy. Verify the source first.')
      : manager === 'go' ? t('将复制此版本的可执行文件，保留原文件，不切换 Go 版本。','Copy this executable without removing the original or switching Go versions.')
      : t('将按原版本安装到共享目录，保留原环境。安装脚本可能执行本地代码，请确认来源可信。','Install the same version in the shared directory and keep the original. Verify the source before running installation scripts.'),
    install: source.install ? t(...source.install) : t(`将安装 ${source.title} 软件源提供的默认版本。`, `Install the default version from ${source.title}.`),
    update: request.latest
      ? t(`预计从 ${version} 更新到 ${request.latest}，实际版本以执行时的软件源为准。`, `Expected update from ${version} to ${request.latest}. The source resolves the final version at execution time.`)
      : t('将通过当前来源检查并执行更新，可能改变全局版本。', 'Check for updates and apply them. This may change the global version.'),
    use: t('将修改 mise 的全局版本。项目内的版本配置仍然优先。', 'Set the global mise version. Project versions still take precedence.'),
    remove: source.remove ? t(...source.remove) : t('将从此来源卸载该版本，依赖它的命令可能无法运行。该操作无法撤销。', 'This removes the version from this source and may break dependent commands. This cannot be undone.'),
    download: t('仅下载，不安装。文件会保存到下载目录或包管理器的缓存中，可在任务中心查看结果。', 'Download only, without installing. Check the task center for the download folder or package cache.'),
  }
  const confirm = {
    share: t('提取为全局工具', 'Share globally'),
    install: t('确认安装', 'Confirm installation'), download: t('确认下载', 'Confirm download'),
    use: t('确认设为全局版本', 'Set global version'), update: t('确认更新', 'Confirm update'), remove: t('确认移除', 'Confirm removal'),
  }[action]
  const editTitle = action === 'download' ? t('下载软件包', 'Download package') : t('安装软件包', 'Install package')
  const closeText = t('关闭', 'Close')
  return <dialog ref={dialog} className="ts-dialog" aria-labelledby="ts-modal-title" onCancel={e => {
    e.preventDefault()
    if (phase !== 'running') close()
  }}>
    <form onSubmit={e => { e.preventDefault(); void submit() }}>
      <header><h2 id="ts-modal-title">{phase === 'edit' ? editTitle : confirm}</h2>
        <button className="ts-icon" type="button" aria-label={closeText} onClick={close} disabled={phase === 'running'}><IconX /></button>
      </header>
      {phase === 'edit' ? <>
        <label>{t('包管理器', 'Package manager')}<select value={manager} onChange={e => setRequest({ ...request, manager: e.target.value as Manager, version: '' })}>
          {sources.map(m => <option value={m} key={m}>{info(m).title}</option>)}
        </select></label>
        <label>{t('软件包名称', 'Package name')}<input required autoFocus autoComplete="off" spellCheck={false} placeholder={t(`例如 ${source.sample}`, `e.g. ${source.sample}`)} value={name} onChange={e => setRequest({ ...request, name: e.target.value })} /></label>
        {source.versioned && <label>{t('版本号（可选）', 'Version (optional)')}<input autoComplete="off" spellCheck={false} placeholder={t('留空使用最新版本', 'Leave blank for the latest version')} value={version} onChange={e => setRequest({ ...request, version: e.target.value })} /></label>}
        <p>{details[action]}</p>
      </> : <>
        <div className="ts-target"><Mark name={name} size={45} /><div><strong>{name}</strong><div>{source.title} · {version || (source.versioned ? t('最新版本', 'Latest version') : t('默认版本', 'Default version'))}</div></div></div>
        {phase === 'confirm' && action === 'share' && (plan ? <>
          <div className="ts-target"><strong>{plan.mise ? t('由 mise 管理','Managed by mise') : t('共享目录','Shared directory')}</strong><code>{plan.target}</code></div>
          {!plan.mise && !plan.onPath && <div className="ts-warning"><IconAlertTriangle />{t('应用的 PATH 中没有此目录。请确认终端 PATH 包含上方目录，否则可能无法直接运行此工具。','This directory is not in the app’s PATH. Include it in your terminal PATH to run the tool by name.')}</div>}
        </> : <p role="status">{output || t('正在核对工具及共享目录…','Checking the tool and shared directory…')}</p>)}
        {phase === 'confirm' && (action !== 'share' || plan) && <p>{details[action]}{(action === 'install' || action === 'update') && t(' 安装脚本可能运行本地代码，请确认来源可信。', ' Installation scripts may execute local code. Verify the source first.')}</p>}
        {phase === 'confirm' && source.warning && action !== 'download' && <div className="ts-warning"><IconAlertTriangle size={17} />{t(...source.warning)}</div>}
        {phase === 'running' && <div role="status" className="ts-result running"><IconLoader2 className="ts-spin" />{t('正在加入队列…', 'Adding to queue…')}</div>}
        {phase === 'error' && <><div role="alert" className="ts-result error"><IconAlertTriangle />{t('无法提交任务', 'Could not queue the task')}</div><pre tabIndex={0}>{output}</pre></>}
      </>}
      {phase !== 'running' && <footer>
        {phase === 'confirm' && canEdit && <button type="button" onClick={() => setPhase('edit')}>{t('返回修改', 'Edit')}</button>}
        {phase === 'error' && <button type="button" onClick={() => setPhase(canEdit ? 'edit' : 'confirm')}>{t('重新检查', 'Review')}</button>}
        <button type="button" onClick={close}>{phase === 'error' ? closeText : t('取消', 'Cancel')}</button>
        {phase !== 'error' && <button type="submit" disabled={(phase === 'edit' && !name.trim()) || (action === 'share' && (!plan || plan.shared))} className={action === 'remove' ? 'destructive' : 'primary'}>{phase === 'edit' ? t('下一步', 'Next') : confirm}</button>}
      </footer>}
    </form>
  </dialog>
}
