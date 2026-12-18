import { useState } from 'react'
import { IconFolderOpen, IconLoader2 } from '@tabler/icons-react'
import { adoptRelease, pickAdoptionFile, previewRelease, type ReleaseMode, type ReleasePlan, type ReleaseRequest } from './api'
import { useSettings } from './i18n'
import './release-adopt.css'

type Props = { reload: () => void; close: () => void; onLock?: (locked: boolean) => void }

export function ReleaseRisk({mode}: {mode: ReleaseMode}) {
  const {t} = useSettings()
  return <div className="ts-warning release-risk">
    <span>{mode === 'jar'
      ? t('更新前请关闭程序。ToolShelf 会备份并替换所选 JAR 文件。', 'Close the app before updating. ToolShelf will back up and replace the selected JAR.')
      : t('仅限独立应用目录。更新前请关闭程序并另存个人数据。ZIP 内须有同名入口；更新会备份并覆盖目录内同名程序和库，也可能新增文件。', 'Use a dedicated app folder. Close the app and save personal data elsewhere before updating. The ZIP must contain the same entry filename. Updates back up and overwrite matching programs and libraries and may add files.')}</span>
    <span>{t('SHA-256 只能核对下载内容，不能证明发布者可信。', 'SHA-256 verifies download integrity, not publisher trust.')}</span>
  </div>
}

export function ReleaseAdopt({reload, close, onLock}: Props) {
  const {t} = useSettings()
  const [draft, setDraft] = useState<ReleaseRequest>({path:'', repo:'', mode:'jar', pattern:''})
  const [plan, setPlan] = useState<ReleasePlan>()
  const [ack, setAck] = useState(false)
  const [busy, setBusy] = useState<'' | 'pick' | 'preview' | 'save'>('')
  const [error, setError] = useState('')
  const {path, repo, pattern, mode} = draft
  const canPreview = !busy && !!path.trim() && !!repo.trim()
  const ready = plan?.selected && plan.pattern && !plan.warning

  function change(fields: Partial<ReleaseRequest>) {
    setDraft(old => ({...old, ...fields}))
    setPlan(undefined)
    setError('')
    setAck(false)
  }

  async function run(action: 'pick' | 'preview' | 'save') {
    if (busy) return
    setBusy(action)
    setError('')
    if (action !== 'preview') onLock?.(true)
    try {
      if (action === 'pick') {
        const file = await pickAdoptionFile()
        if (file) change({path:file})
      } else if (action === 'preview' && canPreview) {
        setAck(false)
        setPlan(undefined)
        setPlan(await previewRelease({path:path.trim(), repo:repo.trim(), pattern:pattern.trim(), mode}))
      } else if (action === 'save' && plan && ready && ack) {
        await adoptRelease(plan)
        reload()
        close()
      }
    } catch (e) { setError(String(e)) }
    finally {
      setBusy('')
      if (action !== 'preview') onLock?.(false)
    }
  }

  return <section className="release-adopt" aria-busy={!!busy}>
    <form onSubmit={e => {e.preventDefault(); void run('preview')}}>
      <label>{t('GitHub Releases 更新方式', 'GitHub Releases update method')}
        <select autoFocus disabled={!!busy} value={mode} onChange={e => change({mode:e.target.value === 'zip' ? 'zip' : 'jar', path:'', pattern:''})}>
          <option value="jar">{t('JAR · 单文件', 'JAR · Single file')}</option>
          <option value="zip">{t('ZIP · 便携应用目录', 'ZIP · Portable app folder')}</option>
        </select>
      </label>
      <label htmlFor="release-path">{mode === 'jar' ? t('本地 JAR 文件', 'Local JAR file') : t('已解压的主程序（不是 ZIP 文件）', 'Extracted app executable (not the ZIP)')}</label>
      <div className="adopt-path">
        <input id="release-path" required disabled={!!busy} spellCheck={false} value={path} onChange={e => change({path:e.target.value})} placeholder={t('输入文件的绝对路径', 'Enter an absolute file path')}/>
        <button type="button" disabled={!!busy} onClick={() => run('pick')}><IconFolderOpen/>{t('浏览', 'Browse')}</button>
      </div>
      <label>GitHub {t('仓库', 'repository')}
        <input required disabled={!!busy} spellCheck={false} placeholder="owner/repo" value={repo} onChange={e => change({repo:e.target.value})}/>
      </label>
      <label>{t('发布文件名或匹配规则（glob）', 'Release filename or glob')}
        <input disabled={!!busy} spellCheck={false} placeholder={mode === 'jar' ? 'app-*.jar' : 'app-*-windows-x64.zip'} value={pattern} onChange={e => change({pattern:e.target.value})}/>
      </label>
      <p>{t('留空可查看候选文件。用 * 代替版本号，注意大小写；接管时须匹配唯一一个有 SHA-256 的文件。', 'Leave blank to list candidates. Use * for the version. The case-sensitive pattern must match exactly one file with a SHA-256 digest.')}</p>
      <footer>
        <button type="button" disabled={busy === 'save' || busy === 'pick'} onClick={close}>{t('返回列表', 'Back to list')}</button>
        <button className={ready ? '' : 'primary'} type="submit" disabled={!canPreview}>{busy === 'preview' && <IconLoader2 className="ts-spin"/>}{t('预览发布文件', 'Preview release')}</button>
      </footer>
    </form>
    {plan && <>
      <div className="adopt-card" role="status">
        <strong>{plan.repo} · {plan.version}</strong>
        {plan.assets?.length ? <ul className="release-assets">
          {plan.assets.map(asset => <li key={asset.name} data-match={!!plan.pattern && asset.matched}>
            <div><code>{asset.name}</code>
              <small>{asset.size.toLocaleString()} B · {asset.digest || t('无摘要', 'No digest')}</small>
            </div>
            <button type="button" disabled={!!busy || pattern === asset.name} onClick={() => change({pattern:asset.name})}>{t('填入文件名', 'Use name')}</button>
          </li>)}
        </ul> : <p>{t('没有对应类型的发布文件。', 'No assets of this type.')}</p>}
        {plan.warning && <div className="ts-warning">{plan.warning}</div>}
        {ready && <code>{plan.selected} → {plan.path}</code>}
      </div>
      {ready && <>
        <p>{t('接管只记录来源，不会立即下载或修改文件。', 'Adoption only records the source. No files are downloaded or changed now.')}</p>
        <ReleaseRisk mode={plan.mode}/>
        <label className="adopt-ack"><input type="checkbox" disabled={!!busy} checked={ack} onChange={e => setAck(e.target.checked)}/>
          {t('我信任此仓库，已核对文件和路径，允许更新时覆盖。', 'I trust this repository, verified the file and path, and allow replacement on update.')}
        </label>
        <footer><button className="primary" disabled={!!busy || !ack} onClick={() => run('save')}>{busy === 'save' && <IconLoader2 className="ts-spin"/>}{t('确认接管', 'Confirm adoption')}</button></footer>
      </>}
    </>}
    {error && <p className="ts-error" role="alert">{error}</p>}
  </section>
}
