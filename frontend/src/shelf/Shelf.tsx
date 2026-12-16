import { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState } from 'react'
import {
  IconAlertTriangle, IconCheck, IconCopy, IconDeviceDesktop, IconFolder, IconLink,
  IconLoader2, IconPackage, IconPackages, IconPlus, IconRefresh, IconSearch, IconStar,
  IconStarFilled, IconTrash, IconVersions, IconX, IconArrowUp, IconDownload,
} from '@tabler/icons-react'
import { downloads, list, managers, type Manager, type Item, type Task } from './api'
import TaskCenter from './TaskCenter'
import Settings from './Settings'
import { useSettings } from './i18n'
import Operation, { type Request } from './Operation'
import { Logo, Mark, defaults, available, info } from './marks'
import { shortcut } from '@platform'
import './shelf.css'

type Filter = Manager | 'all' | 'stars' | 'multi'
type Entry = Item & { manager: Manager }
type Inventory = Partial<Record<Manager, { items: Item[]; error?: string }>>
const categories = ['all', 'stars', 'multi']
const storage = 'toolshelf:stars:v1'
const order = new Intl.Collator('en', { numeric: true, sensitivity: 'base' })
function getStars(): string[] {
  try {
    const value = JSON.parse(localStorage.getItem(storage) || '[]')
    if (Array.isArray(value)) return value.filter(x => typeof x === 'string')
  } catch { /* A private webview may not expose storage. */ }
  return []
}

function Details({ name, items, favorite, toggle, open, downloadable }: {
  downloadable: Manager[]
  name: string; items: Entry[]; favorite: boolean; toggle: () => void; open: (r: Request) => void
}) {
  const { t, showPaths } = useSettings()
  const [choice, setChoice] = useState<Manager>()
  const [pathVersion, setPathVersion] = useState('')
  const [copy, setCopy] = useState('')
  const options = [...new Set(items.map(i => i.manager))]
  const manager = choice && options.includes(choice) ? choice : options[0]!
  const versions = items.filter(i => i.manager === manager).sort((a, b) => Number(b.active) - Number(a.active) || order.compare(b.version, a.version))
  const current = versions.find(v => v.active) || versions[0]!
  const target = versions.find(v => v.version === pathVersion) || current
  const isMise = manager === 'mise'
  const source = info(manager)
  const canUpdate = !current.linked && current.active
  const act = (action: Request['action'], version: string) => open({ action, manager, name, version })
  async function copyPath() {
    try { await navigator.clipboard.writeText(target.path); setCopy('ok') }
    catch { setCopy('error') }
  }
  const favText = favorite ? t('取消收藏','Remove from favorites') : t('添加收藏','Add to favorites')
  return <article className="ts-detail">
    <div className="ts-heading">
      <Mark name={name} size={65} />
      <div className="ts-grow"><h1>{name}</h1><div className="ts-sub">{current.active ? <span className="ts-live">{t('当前版本','Current version')}</span> : t('已安装','Installed')}<code>{current.version}</code></div></div>
      <button className={`ts-icon ${favorite ? 'gold' : ''}`} aria-pressed={favorite} aria-label={favText} title={favText} onClick={toggle}>{favorite ? <IconStarFilled /> : <IconStar />}</button>
    </div>
    <div className="ts-actions">
      {source.versioned && <button className="primary" disabled={!isMise && current.linked} onClick={() => act('install', '')}><IconPlus />{isMise ? t('安装其他版本','Install another version') : t('指定版本','Choose version')}</button>}
      <button disabled={!canUpdate} title={current.linked ? t('链接版本由原安装来源更新','Update through the original source') : undefined} onClick={() => act('update', current.version)}><IconArrowUp />{t('更新','Update')}</button>
      {downloadable.includes(manager) && <button onClick={() => act('download', source.versioned ? current.version : '')}><IconDownload />{t('下载','Download')}</button>}
    </div>
    <section><h3>{t('安装来源','Sources')}</h3>
      <div className="ts-options">{options.map(m => <button key={m} aria-pressed={manager === m} onClick={() => {setChoice(m); setPathVersion(''); setCopy('')}}>
        <Mark size={24} name={m} />{info(m).title}{manager === m && <IconCheck />}
      </button>)}</div>
      {(showPaths || pathVersion) && <div className="ts-path"><IconFolder /><code className="ts-grow">{target.path || t('未提供安装路径','Installation path unavailable')}</code>
        {copy && <span role="status">{copy === 'ok' ? t('已复制','Copied') : t('请手动复制','Copy manually')}</span>}
        {target.path && <button className="ts-icon" aria-label={t('复制安装路径','Copy installation path')} title={t('复制安装路径','Copy installation path')} onClick={copyPath}><IconCopy /></button>}
      </div>}
    </section>
    <section><h3>{t('已安装版本','Installed versions')} <span>{versions.length}</span></h3>
      <div className="ts-versions">{versions.map(v => {
        const removable = !v.linked && (isMise ? !v.active : v.active)
        const reason = v.linked ? t('链接版本请在原安装来源中管理','Manage linked versions at their source') : isMise && v.active ? t('请先切换全局版本','Switch the global version first') : t('此来源只能移除当前版本','Only the current version can be removed')
        return <div className="ts-version" key={v.version}>
          <code className="ts-grow">{v.version}</code>
          {v.linked && <span className="ts-linked" title={t('链接到外部安装','Linked to an external installation')}><IconLink />{t('链接','Linked')}</span>}
          {v.active && <span className="ts-active"><IconCheck />{t('当前','Current')}</span>}
          {isMise && !v.active && <button onClick={() => act('use', v.version)}>{t('设为全局','Set global')}</button>}
          {v.path && <button className="ts-icon" title={`${t('查看安装路径','Show installation path')} · ${v.path}`} aria-label={t(`查看 ${v.version} 路径`,`Show path for ${v.version}`)} aria-pressed={(showPaths || !!pathVersion) && target === v} onClick={() => {setPathVersion(pathVersion === v.version ? '' : v.version); setCopy('')}}><IconFolder /></button>}
          {!source.noRemoval && <button className="ts-icon danger" title={removable ? t('移除','Remove') : reason} aria-label={t(`移除 ${v.version}`,`Remove ${v.version}`)} disabled={!removable} onClick={() => act('remove', v.version)}><IconTrash /></button>}
        </div>
      })}</div>
      {versions.some(v => v.linked) && <p className="ts-note">{t('链接版本保留原安装目录，请通过原来源更新或移除。','Linked versions keep their original location. Update or remove them at the original source.')}</p>}
    </section>
  </article>
}

export default function Shelf() {
  const { t, showVersions, pageSize } = useSettings()
  const labels = { all: t('全部软件包','All packages'), stars: t('我的收藏','Favorites'), multi: t('多版本','Multiple versions') }
  const [downloadable, setDownloadable] = useState<Manager[]>([])
  const [data, setData] = useState<Inventory>({})
  const [sources, setSources] = useState<Manager[]>(defaults)
  const [detecting, setDetecting] = useState(true)
  const [discoveryError, setDiscoveryError] = useState('')
  const [pending, setPending] = useState<Manager[]>([])
  const [page, setPage] = useState(0)
  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState('')
  const [stars, setStars] = useState(getStars)
  const [operation, setOperation] = useState<Request>()
  const generation = useRef(0)
  const search = useRef<HTMLInputElement>(null)
  const refresh = useCallback(async () => {
    const token = ++generation.current
    setDetecting(true)
    let detected = defaults
    let failure = ''
    const supported = downloads().catch(() => [])
    try { detected = available(await managers()) }
    catch (error) { failure = String(error) }
    const allowed = new Set<string>(await supported)
    if (generation.current !== token) return
    setDownloadable(detected.filter(m => allowed.has(m)))
    setDiscoveryError(failure)
    setSources(detected)
    setFilter(prev => categories.includes(prev) || detected.includes(prev as Manager) ? prev : 'all')
    setPending(detected)
    setDetecting(false)
    detected.forEach(async manager => {
      let result: Inventory[Manager]
      try { result = { items: await list(manager) || [] } }
      catch (error) { result = { items: [], error: String(error) || '—' } }
      if (generation.current !== token) return
      setData(prev => ({ ...prev, [manager]: result }))
      setPending(prev => prev.filter(s => s !== manager))
    })
  }, [])
  useEffect(() => {
    const timer = window.setTimeout(refresh, 0)
    const handleKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && ['f', 'k'].includes(e.key.toLowerCase()) && !document.querySelector('dialog[open]')) {
        e.preventDefault(); search.current?.select()
      }
    }
    let refreshTimer = 0
    const finished = (event: Event) => {
      const changes: Task[] = (event as CustomEvent<Task[]>).detail
      if (!changes.some(item => item.action !== 'download' && item.action !== 'clean')) return
      clearTimeout(refreshTimer)
      refreshTimer = window.setTimeout(refresh, 300)
    }
    window.addEventListener('toolshelf:finished', finished)
    window.addEventListener('keydown', handleKey)
    return () => {
      clearTimeout(timer); clearTimeout(refreshTimer); generation.current++
      window.removeEventListener('keydown', handleKey)
      window.removeEventListener('toolshelf:finished', finished)
    }
  }, [refresh])
  const catalog = useMemo(() => {
    const map = new Map<string, Entry[]>()
    for (const manager of sources) for (const item of data[manager]?.items ?? []) {
      const entries = map.get(item.name) ?? []
      entries.push({ ...item, manager })
      map.set(item.name, entries)
    }
    return [...map].sort(([a], [b]) => order.compare(a, b))
  }, [data, sources])
  const favorites = useMemo(() => new Set(stars), [stars])
  const counts = useMemo(() => {
    const totals = new Map<Filter, number>([['all', catalog.length]])
    const add = (f: Filter) => totals.set(f, (totals.get(f) ?? 0) + 1)
    for (const [name, items] of catalog) {
      if (favorites.has(name)) add('stars')
      if (items.some(v => v.version !== items[0]!.version)) add('multi')
      if (items.length === 1) add(items[0]!.manager)
      else new Set(items.map(i => i.manager)).forEach(add)
    }
    return totals
  }, [catalog, favorites])
  const source = sources.find(m => filter === m)
  const needle = useDeferredValue(query.toLowerCase().trim())
  const visible = useMemo(() => {
    const rows = []
    for (const [name, entries] of catalog) {
      if (filter === 'stars' && !favorites.has(name)) continue
      if (filter === 'multi' && !entries.some(v => v.version !== entries[0]!.version)) continue
      const items = source ? entries.filter(v => v.manager === source) : entries
      if (!items.length) continue
      if (needle && !name.toLowerCase().includes(needle) && !items.some(i => i.version.toLowerCase().includes(needle))) continue
      rows.push({name, items})
    }
    return rows
  }, [catalog, filter, favorites, source, needle])
  const pages = Math.ceil(visible.length / pageSize)
  const currentPage = Math.max(0, Math.min(page, pages - 1))
  const rows = visible.slice(currentPage * pageSize, (currentPage + 1) * pageSize)
  const active = rows.find(v => v.name === selected) || rows[0]
  const loading = detecting || pending.length > 0
  const errors = sources.filter(m => data[m]?.error && (!source || source === m))
  function toggleStar(name: string) {
    const next = stars.includes(name) ? stars.filter(v => v !== name) : [...stars, name]
    setStars(next)
    try { localStorage.setItem(storage, JSON.stringify(next)) } catch { /* Session only. */ }
  }
  const searchFor = (value: string) => {setQuery(value); setPage(0); setSelected('')}
  const nav = (f: Filter, label: string, icon: React.ReactNode) => <button key={f} aria-current={filter === f ? 'page' : undefined} onClick={() => { setFilter(f); searchFor('') }}>
    {icon}{label}<span className="ts-count">{counts.get(f) ?? 0}</span>
  </button>
  return <main className="ts-app">
    <aside>
      <div className="ts-logo"><Logo />ToolShelf</div>
      <nav aria-label={t('软件包分类', 'Package categories')}>
        {nav('all', labels.all, <IconPackages />)}
        {nav('stars', labels.stars, <IconStar />)}
        {nav('multi', labels.multi, <IconVersions />)}
        <h3>{t('包管理器','Package managers')}</h3>
        {sources.map(m => nav(m, info(m).title, <Mark name={m} size={23} />))}
      </nav>
      <Settings />
      <div className="ts-machine"><IconDeviceDesktop /><span>{t('本机环境','Local')}</span><span role="status">{loading ? t('读取中','Loading') : `${sources.filter(m => !data[m]?.error).length} / ${sources.length}`}</span></div>
    </aside>
    <section className="ts-browser">
      <header className="ts-bar"><h2>{source ? info(source).title : labels[filter as keyof typeof labels]}</h2>
        <button className="ts-icon" disabled={loading} title={t('刷新所有来源','Refresh all sources')} aria-label={t('刷新所有来源','Refresh all sources')} onClick={() => refresh()}><IconRefresh className={loading ? 'ts-spin' : ''} /></button>
      </header>
      <div className="ts-search"><IconSearch /><input ref={search} type="text" placeholder={t('搜索名称或版本','Search name or version')} aria-label={t('搜索名称或版本','Search name or version')} value={query} onChange={e => searchFor(e.target.value)} />
        {query ? <button className="ts-icon" aria-label={t('清空搜索','Clear search')} onClick={() => searchFor('')}><IconX /></button> : <kbd>{shortcut}</kbd>}
      </div>
      <div className="ts-list" key={`${filter}:${needle}:${currentPage}`} aria-label={t('软件包列表','Package list')}>
        {discoveryError && <details className="ts-error"><summary><IconAlertTriangle />{t('本机来源检测失败','Source detection failed')}</summary><pre>{discoveryError}</pre><button onClick={() => refresh()} disabled={loading}>{t('重试','Retry')}</button></details>}
        {errors.map(m => <details key={m} className="ts-error"><summary><IconAlertTriangle />{info(m).title} {t('读取失败','could not be loaded')}</summary><pre>{data[m]?.error}</pre><button onClick={() => refresh()} disabled={loading}>{t('重试','Retry')}</button></details>)}
        {rows.map(({ name, items }) => {
          const item = items.find(v => v.active) || items[0]!
          return <button key={name} className="ts-item" aria-pressed={active?.name === name} onClick={() => setSelected(name)}>
            <Mark name={name} /><span className="ts-grow"><strong title={name}>{name}</strong><small>{[...new Set(items.map(i => info(i.manager).title))].join(' · ')}</small></span>
            {favorites.has(name) && <IconStarFilled className="gold" />}
            {showVersions && <code title={item.version}>{item.version}</code>}
          </button>
        })}
      </div>
      <footer><span>{visible.length} {t('个软件包',visible.length === 1 ? 'package' : 'packages')}</span>{pages > 1 && <>
        <button disabled={!currentPage} onClick={() => setPage(currentPage - 1)}>{t('上页','Prev')}</button>
        <span>{currentPage + 1} / {pages}</span>
        <button disabled={currentPage + 1 === pages} onClick={() => setPage(currentPage + 1)}>{t('下页','Next')}</button>
      </>}</footer>
    </section>
    <section className="ts-pane">
      <header className="ts-bar"><h2>{t('软件包详情','Package details')}</h2>
        <div className="ts-task-actions">
          <TaskCenter />
          {!!downloadable.length && <button className="ts-icon" title={t('下载软件包','Download package')} aria-label={t('下载软件包','Download package')} onClick={() => setOperation({manager: source && downloadable.includes(source) ? source : downloadable[0]!, action: 'download', name: query.trim(), version: ''})}><IconDownload /></button>}
          <button className="primary" disabled={detecting} onClick={() => setOperation({manager: source ?? 'mise', action: 'install', name: query.trim(), version: ''})}><IconPlus />{t('安装软件包','Install package')}</button>
        </div>
      </header>
      {active ? <Details key={`${filter}:${active.name}`} {...active} favorite={stars.includes(active.name)} toggle={() => toggleStar(active.name)} open={setOperation} downloadable={downloadable} /> :
        <div className="ts-empty">{loading ? <IconLoader2 className="ts-spin" /> : <IconPackage />}<h2>{loading ? t('正在读取本机软件包…','Loading local packages…') : query ? t('未找到匹配的软件包','No matching packages') : filter === 'stars' ? t('暂无收藏','No favorites yet') : t('没有可显示的软件包','No packages to display')}</h2>
          {!loading && query && <button onClick={() => searchFor('')}>{t('清空搜索','Clear search')}</button>}
        </div>}
    </section>
    {operation && <Operation initial={operation} sources={operation.action === 'download' ? downloadable : sources} close={() => setOperation(undefined)} />}
  </main>
}
