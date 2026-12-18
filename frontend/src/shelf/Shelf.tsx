import { useCallback, useDeferredValue, useEffect, useEffectEvent, useMemo, useRef, useState } from 'react'
import {
  IconAlertTriangle, IconCheck, IconCopy, IconDeviceDesktop, IconFilePlus, IconFolder, IconLink,
  IconLoader2, IconPackage, IconPackages, IconPlus, IconRefresh, IconSearch, IconStar,
  IconStarFilled, IconTrash, IconVersions, IconX, IconArrowUp, IconDownload, IconWorld, IconChevronDown, IconAdjustmentsHorizontal,
} from '@tabler/icons-react'
import { adoptions, downloads, environmentList, list, managers, type Adoption, type Manager, type Item, type Task } from './api'
import AdoptFiles from './AdoptFiles'
import TaskCenter from './TaskCenter'
import Settings from './Settings'
import { useSettings } from './i18n'
import { supportsUpdate, useUpdate } from './useUpdate'
import { mergeShared, miseTools, withoutManaged, useEnvironment, type Choice } from './useEnvironment'
import styles from './Shelf.module.css'
import Operation, { type Request } from './Operation'
import { Logo, Mark, defaults, available, info } from './marks'
import { shortcut } from '@platform'
import './shelf.css'

type Filter = Manager | 'all' | 'stars' | 'multi' | 'tools'
type Entry = Item & { manager: Manager }
type Inventory = Partial<Record<Manager, { items: Item[]; error?: string }>>
const categories = ['all', 'stars', 'multi', 'tools']
const toolSources = new Set<Manager>(['go','npm','pnpm','cargo','bun','dotnet','uv','pipx'])
const qualified = /^[\w-]+:.+/
function isTool(item: Entry) {
  if (item.manager === 'mise') return qualified.test(item.name)
  return toolSources.has(item.manager) && (item.active || item.shared || item.goEnv === 'GOPATH')
}
function shortName(name: string) {
  const plain = name.replace(/^[\w-]+:/, '')
  return (plain.startsWith('@') || plain !== name) ? plain.split('/').pop() || name : name
}
const priority = (item: Entry) => item.active ? 0 : item.shared || item.goEnv === 'GOPATH' ? 1 : 2
const groupName = (item: Item) => item.group || item.name
const sourceKey = (item: Entry) => `${item.manager}:${item.name}`
const normalPath = (path: string) => path.replaceAll('\\', '/').replace(/\/+$/, '').replace(/^[a-z]:.*/i, s => s.toLowerCase())
function matchesLink(owner: Entry, linked: Entry) {
  if (owner.manager === 'mise' || linked.manager !== 'mise' || !linked.linked) return false
  if (owner.path && linked.path && normalPath(owner.path) === normalPath(linked.path)) return true
  return !!owner.pinned && linked.active
}
function preferred(items: Entry[]) {
  if (items.length === 1) return items[0]!
  const linked = items.find(row => row.manager === 'mise' && row.linked && row.active)
  const owners = linked && new Set(items.filter(row => matchesLink(row, linked)).map(sourceKey))
  const rank = (row: Entry) => {
    if (!row.active) return 5 + priority(row)
    if (row.manager === 'mise') return row.linked ? 4 : 0
    if (!supportsUpdate(row.manager, row)) return 3
    return owners?.has(sourceKey(row)) ? -1 : row.ownerUpdate ? 1 : 2
  }
  return items.reduce((a,b) => rank(a) <= rank(b) ? a : b)
}
function groupItems(entries: Entry[]) {
  const map = new Map<string, Entry[]>()
  for (const entry of entries) {
    const key = groupName(entry)
    const group = map.get(key) ?? []
    group.push(entry)
    map.set(key, group)
  }
  return [...map].sort(([a],[b]) => order.compare(shortName(a),shortName(b)))
}
const storage = 'toolshelf:stars:v1'
const order = new Intl.Collator('en', { numeric: true, sensitivity: 'base' })
function getStars(): string[] {
  try {
    const value = JSON.parse(localStorage.getItem(storage) || '[]')
    if (Array.isArray(value)) return value.filter(x => typeof x === 'string')
  } catch { /* A private webview may not expose storage. */ }
  return []
}

function Details({ name, items, related, switchSource, favorite, toggle, open, downloadable, data, environment, records, manage, initialSource }: {
  initialSource?: string
  records: Adoption[]; manage: (id:string) => void
  related: Entry[]; switchSource: (item: Entry) => void
  environment?: Choice
  data: Inventory
  downloadable: Manager[]
  name: string; items: Entry[]; favorite: boolean; toggle: () => void; open: (r: Request) => void
}) {
  const { t, showPaths } = useSettings()
  const [choice, setChoice] = useState<string | undefined>(initialSource)
  const [pathVersion, setPathVersion] = useState('')
  const [copy, setCopy] = useState('')
  const options = new Map(items.map(item => [sourceKey(item), item]))
  const selected = choice && options.has(choice) ? choice : sourceKey(preferred(items))
  const versions = items.filter(i => sourceKey(i) === selected).sort((a, b) => priority(a) - priority(b) || order.compare(b.version, a.version))
  const current = versions.find(v => v.active) || versions[0]!
  const manager = current.manager
  const target = versions.find(v => v.path === pathVersion) || current
  const record=records.find(r=>r.manager===manager && r.name===current.name)
  const packageName = current.command || current.name
  const otherGo = manager === 'go' && !current.active
  const shared = current.shared
  const canShare = !shared && !current.linked && !current.referenced && toolSources.has(manager)
    && !(['npm','pnpm'].includes(manager) && ['node','npm','pnpm','corepack'].includes(current.name))
  const share = () => open({ manager, name: current.name, action: 'share', version: current.version,
    share: { manager, name: current.name, version: current.version, tool: environment?.tool ?? '', environment: current.goEnv ?? environment?.version ?? '' } })
  const isMise = manager === 'mise'
  const source = info(manager)
  const canUpdate = !record && supportsUpdate(manager, current)
  const { status, latest } = useUpdate(manager, data[manager]?.items ?? [], current)
  const updateLabel = latest ? t(`更新到 ${latest}`, `Update to ${latest}`)
    : status === 'checking' ? t('检查更新中…', 'Checking…')
    : status === 'current' ? t('暂无更新', 'No updates')
    : status === 'failed' ? t('检查失败，手动更新', 'Check failed · Update manually') : t('检查并更新', 'Check and update')
  const act = (action: Request['action'], version: string, entry = current) => open({ action, manager, name: entry.command || entry.name, version })
  async function copyPath() {
    try { await navigator.clipboard.writeText(target.path); setCopy('ok') }
    catch { setCopy('error') }
  }
  const favText = favorite ? t('取消收藏','Remove from favorites') : t('添加收藏','Add to favorites')
  const title = shortName(name)
  const identifier = current.command || (current.name !== title ? current.name : '')
  const hasUpdate = !!latest && !environment
  const [expanded, setExpanded] = useState(false)
  const shown = expanded ? versions : versions.slice(0, 1)
  const owners = isMise && target.linked ? related.filter(row => matchesLink(row,target)) : []
  const staleLink = owners.find(row => !row.active && related.some(item => item.active && sourceKey(item) === sourceKey(row)))
  const pin = !isMise && versions.find(v => v.pinned && !v.active)
  const selectSource = (item: Entry) => {
    if (!options.has(sourceKey(item))) return switchSource(item)
    setChoice(sourceKey(item));setPathVersion('');setCopy('');setExpanded(false)
  }
  return <article className="ts-detail">
    <div className="ts-heading">
      <Mark name={name} size={54} />
      <div className="ts-grow"><h1 title={name}>{title}</h1>
        <div className={styles.meta}><span>{isMise && qualified.test(current.name) ? t('由 mise 管理','Managed by mise') : source.title}</span>{shared ? <span><IconWorld size={14}/>{t('全局共享','Shared')}</span> : <span>{environment?.label || current.goEnv || (current.active ? t('当前环境','Current environment') : t('已安装','Installed'))}</span>}</div>
      </div>
      <button className={`ts-icon ${favorite ? 'gold' : ''}`} aria-pressed={favorite} aria-label={favText} title={favText} onClick={toggle}>{favorite ? <IconStarFilled /> : <IconStar />}</button>
    </div>
    {identifier && <p className="ts-note"><code>{identifier}</code></p>}
    {record && <div className={styles.owner}>{t(`已由 ${source.title} 接管文件`,`File managed by ${source.title}`)}<code>{record.path}</code>
      <button onClick={()=>manage(record.id)}>{t('更新接管文件','Update managed file')}</button></div>}
    {options.size > 1 && <div className={`ts-options ${styles.sources}`}>{[...options].map(([key,row]) => <button key={key} aria-pressed={selected === key} title={row.name} onClick={() => selectSource(row)}>
      <Mark size={20} name={row.manager} />{info(row.manager).title}{items.some(v=>v.manager===row.manager && v.name!==row.name) && ` · ${row.name}`}{selected === key && <IconCheck />}
    </button>)}</div>}
    {isMise && target.linked && <div className={styles.owner}>
      {staleLink ? t(`mise 仍链接 ${info(staleLink.manager).title} 的旧版本 ${staleLink.version}。请重新关联后再清理旧版本。`,`mise still links to ${info(staleLink.manager).title}’s previous version ${staleLink.version}. Relink before removing it.`) : owners.length ? t('此版本由 mise 链接。请切换到实际来源管理更新。','This version is linked by mise. Switch to its original source to manage updates.') : t('mise 只链接此安装，未识别到对应来源。请通过原安装方式更新。','This mise link has no matching source. Update it using the original installer.')}
      {owners.map(row => <button key={sourceKey(row)} onClick={() => selectSource(row)}>{info(row.manager).title} · {row.name}</button>)}
    </div>}
    {pin && <div className={styles.owner}>{t(`mise 仍指向 ${pin.version}，当前来源版本为 ${current.version}。请重新关联后再清理旧版本。`,`mise still points to ${pin.version}; this source uses ${current.version}. Relink before cleaning up the previous version.`)}</div>}
    {!isMise && current.referenced && <div className={styles.owner}>{t('此安装被 mise 引用，已保护卸载。更新后请核对链接路径和版本。','This installation is referenced by mise and protected from removal. Verify its path and version after updating.')}</div>}
    <div className={styles.summary}>
      <div className="ts-grow"><small className={current.active ? 'ts-live' : undefined}>{current.active ? t('当前版本','Current version') : t('已安装版本','Installed version')}</small><code>{current.version}</code></div>
      {!environment && canUpdate && <button className={`${styles.update} ${hasUpdate ? 'primary' : ''}`} disabled={status === 'checking' || status === 'current'}
        title={status === 'failed' ? t('版本查询失败，可刷新重试或直接更新','Version check failed. Refresh to retry or update directly.') : undefined}
        onClick={() => open({ action: 'update', manager, name: packageName, version: current.version, latest })}>
        {status === 'checking' ? <IconLoader2 className="ts-spin" /> : status === 'current' ? <IconCheck /> : <IconArrowUp />}{updateLabel}
      </button>}
      {canShare && (environment || otherGo) && <button className="primary" onClick={share}><IconWorld />{t('提取为全局工具','Share globally')}</button>}
    </div>
    {manager === 'scoop' && <p className="ts-note">{t('更新信息基于本地 bucket，可能滞后于远端。','Update information uses local buckets and may lag behind the remote repositories.')}</p>}
    {status === 'unknown' && <p className="ts-note">{t('该来源未提供当前版本，无法比较版本。','The source did not report the installed version, so versions cannot be compared.')}</p>}
    <div className={`ts-actions ${styles.actions}`}>
      {!record && source.versioned && (!environment || otherGo) && (!shared || current.active || otherGo) && <button disabled={!isMise && current.linked} onClick={() => act('install', otherGo && current.version.startsWith('v') && !current.version.includes('+dirty') ? current.version : '')}><IconPlus />{otherGo ? t('安装到当前环境','Install in current environment') : isMise ? t('安装其他版本','Install another version') : t('指定版本','Choose version')}</button>}
      {canShare && !environment && !otherGo && <button onClick={share}><IconWorld />{t('提取为全局工具','Share globally')}</button>}
      {!environment && downloadable.includes(manager) && <button onClick={() => act('download', source.versioned ? current.version : '')}><IconDownload />{t('下载','Download')}</button>}
    </div>
    <section><div className={styles.versionTitle}><h3>{t('安装记录','Installations')} <span>{versions.length}</span></h3>
      {versions.length > 1 && <button aria-expanded={expanded} onClick={() => {setExpanded(!expanded);setPathVersion('');setCopy('')}}>{expanded ? t('收起','Collapse') : t(`其他版本与环境 (${versions.length - 1})`,`Other installations (${versions.length - 1})`)}<IconChevronDown /></button>}
    </div>
      <div className="ts-versions">{shown.map(v => {
        const removable = !record && !v.linked && !v.referenced && !v.pinned && (isMise ? !v.active : v.active)
        return <div className="ts-version" key={`${v.path}:${v.version}`}>
          {expanded ? <code className="ts-grow">{v.version}</code> : <span className={`ts-grow ${styles.origin}`}><Mark name={manager} size={23}/>{source.title}</span>}
          {v.goEnv && v.goEnv !== 'GOPATH' && <small title={v.command}>{v.goEnv}</small>}
          {v.shared && <span className="ts-linked"><IconWorld />{t('共享','Shared')}</span>}
          {(v.linked || v.referenced || v.pinned) && <span className="ts-linked"><IconLink />{v.pinned ? t('mise 当前','Active in mise') : v.referenced ? t('mise 引用','Used by mise') : t('链接','Linked')}</span>}
          {v.active && <span className="ts-active"><IconCheck />{t('当前','Current')}</span>}
          {isMise && !v.active && <button onClick={() => act('use', v.version, v)}>{t('设为全局','Set global')}</button>}
          {v.path && <button className="ts-icon" title={`${t('查看安装路径','Show installation path')} · ${v.path}`} aria-label={t(`查看 ${v.version} 路径`,`Show path for ${v.version}`)} aria-pressed={(showPaths || !!pathVersion) && target === v} onClick={() => {setPathVersion(pathVersion === v.path ? '' : v.path); setCopy('')}}><IconFolder /></button>}
          {!source.noRemoval && removable && <button className="ts-icon danger" title={t('移除','Remove')} aria-label={t(`移除 ${v.version}`,`Remove ${v.version}`)} onClick={() => act('remove', v.version, v)}><IconTrash /></button>}
        </div>
      })}</div>
      {(showPaths || pathVersion) && <div className="ts-path"><IconFolder /><code className="ts-grow">{target.path || t('未提供安装路径','Installation path unavailable')}</code>
        {copy && <span role="status">{copy === 'ok' ? t('已复制','Copied') : t('请手动复制','Copy manually')}</span>}
        {target.path && <button className="ts-icon" aria-label={t('复制安装路径','Copy installation path')} title={t('复制安装路径','Copy installation path')} onClick={copyPath}><IconCopy /></button>}
      </div>}
      {!current.referenced && !target.linked && versions.some(v => v.linked) && <p className="ts-note">{t('链接版本保留原安装目录，请通过原来源更新或移除。','Linked versions keep their original location. Update or remove them at the original source.')}</p>}
    </section>
  </article>
}

export default function Shelf() {
  const { t, showVersions, pageSize } = useSettings()
  const labels = { all: t('全部软件包','All packages'), tools: t('全局工具','Global tools'), stars: t('我的收藏','Favorites'), multi: t('多版本','Multiple versions') }
  const [sharedNpm, setSharedNpm] = useState<Item[]>([])
  const [sharedError, setSharedError] = useState('')
  const [toolFilter, setToolFilter] = useState('')
  const [downloadable, setDownloadable] = useState<Manager[]>([])
  const [data, setData] = useState<Inventory>({})
  const [sources, setSources] = useState<Manager[]>(defaults)
  const [detecting, setDetecting] = useState(true)
  const [discoveryError, setDiscoveryError] = useState('')
  const [pending, setPending] = useState<Manager[]>([])
  const [page, setPage] = useState(0)
  const [filter, setFilter] = useState<Filter>('all')
  const [globalTools, setGlobalTools] = useState(false)
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState('')
  const [detailFocus,setDetailFocus]=useState<{name:string;source?:string;revision:number}>()
  const [stars, setStars] = useState(getStars)
  const [operation, setOperation] = useState<Request>()
  const [managed,setManaged]=useState<Adoption[]>([])
  const [adoptID,setAdoptID]=useState<string>()
  const [adoptPending,setAdoptPending]=useState(false)
  const [adoptError,setAdoptError]=useState('')
  const adoptionGeneration=useRef(0)
  const loadAdoptions=useCallback(async()=>{
    const token=++adoptionGeneration.current
    setAdoptPending(true);setAdoptError('')
    try {const response=await adoptions();if(token===adoptionGeneration.current)setManaged(response)}
    catch(e){if(token===adoptionGeneration.current)setAdoptError(String(e))}
    finally{if(token===adoptionGeneration.current)setAdoptPending(false)}
  },[])
  const generation = useRef(0)
  const revisions = useRef(new Map<Manager, number>())
  const search = useRef<HTMLInputElement>(null)
  const reloadSource = useCallback(async (manager: Manager) => {
    const revision = (revisions.current.get(manager) ?? 0) + 1
    revisions.current.set(manager, revision)
    const current = () => revisions.current.get(manager) === revision
    const shared = manager === 'npm' && environmentList('npm', 'shared', '').then(items => {
      if (current()) { setSharedNpm(items); setSharedError('') }
    }, error => {
      if (current()) setSharedError(String(error))
    })
    let result: Inventory[Manager]
    try { result = { items: await list(manager) || [] } }
    catch (error) { result = { items: [], error: String(error) || '—' } }
    if (!current()) return
    setData(prev => ({ ...prev, [manager]: result }))
    await shared
    if (current()) setPending(prev => prev.filter(s => s !== manager))
  }, [])
  const refresh = useCallback(async () => {
    void loadAdoptions()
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
    await Promise.all(detected.map(reloadSource))
  }, [reloadSource,loadAdoptions])
  const followChange = useEffectEvent((tasks: Task[]) => {
    const changed = tasks.find(item => item.action==='takeover' && item.status==='done' &&
      (item.name===active?.name || !active))
    if (changed) {
      focusSource(changed.name, 'mise', changed.name)
    } else if (active && tasks.some(item => active.items.some(i=>i.manager===item.manager && i.name===item.name))) {
      setDetailFocus(old=>({name:active.name,revision:(old?.revision??0)+1}))
    }
  })
  useEffect(() => {
    const timer = window.setTimeout(refresh, 0)
    const handleKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && ['f', 'k'].includes(e.key.toLowerCase()) && !document.querySelector('dialog[open]')) {
        e.preventDefault(); search.current?.select()
      }
    }
    let refreshTimer = 0
    const finished = (event: Event) => {
      const completed = (event as CustomEvent<Task[]>).detail
      if (completed.some(item=>item.manager==='toolshelf' && item.action==='update')) void loadAdoptions()
      const changes = completed.filter((item): item is Task & {manager: Manager} => item.manager !== 'toolshelf')
      const shared = changes.filter(item => item.action === 'share' && item.status === 'done')
      if (shared.length) new Set<Manager>(['mise', ...shared.map(item => item.manager)]).forEach(reloadSource)
      if (!changes.some(item => !['share','download','clean'].includes(item.action))) return
      followChange(changes)
      if (changes.some(item=>item.action==='takeover')) {
        clearTimeout(refreshTimer)
        void refresh()
        return
      }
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
  }, [refresh, reloadSource,loadAdoptions])
  const source = sources.find(m => filter === m)
  const go = useMemo(() => ({ items: mergeShared('go', data.go?.items ?? []) }), [data.go])
  const npm = useMemo(() => ({ items: mergeShared('npm', data.npm?.items ?? [], sharedNpm) }), [data.npm, sharedNpm])
  const inventory = useMemo<Inventory>(() => {
    const result: Inventory = { ...data, go, npm }
    for (const manager of toolSources) {
      const items = result[manager]?.items
      if (items) result[manager] = { items: withoutManaged(items, miseTools(manager, data.mise?.items ?? [])) }
    }
    return result
  }, [data, go, npm])
  const env = useEnvironment(source, data.mise?.items, source ? inventory[source]?.items : undefined)
  const history = env.choices
  const families = [...new Set(history.map(c => c.tool))]
  const catalog = useMemo(() => {
    const entries: Entry[] = sources.flatMap(manager => (inventory[manager]?.items ?? []).map(item => ({ ...item, manager })))
    return groupItems(entries)
  }, [inventory, sources])
  const tools = useMemo(() => catalog.map(([name, entries]): [string, Entry[]] => [name, entries.filter(isTool)]).filter(([, entries]) => entries.length), [catalog])
  const toolManagers = sources.filter(m => tools.some(([, entries]) => entries.some(i => i.manager === m)))
  const grouped = useMemo(() => new Map(catalog), [catalog])
  const aliases = useMemo(() => new Map(catalog.flatMap(([key,items]) => items.map(v => [v.name,key] as const))), [catalog])
  const favorites = useMemo(() => new Set(stars.map(s => aliases.get(s) ?? s)), [stars, aliases])
  const counts = useMemo(() => {
    const totals = new Map<Filter, number>([['all', catalog.length], ['tools', tools.length]])
    const add = (f: Filter) => totals.set(f, (totals.get(f) ?? 0) + 1)
    for (const [name, items] of catalog) {
      if (favorites.has(name)) add('stars')
      if (items.some(v => v.version !== items[0]!.version)) add('multi')
      new Set(items.map(i => i.manager)).forEach(add)
    }
    for (const m of toolSources) {
      const mirrors = miseTools(m, data.mise?.items ?? [])
      const extra = new Set(mirrors.map(groupName))
      for (const item of inventory[m]?.items ?? []) extra.delete(groupName(item))
      totals.set(m, (totals.get(m) ?? 0) + extra.size)
    }
    return totals
  }, [catalog, favorites, tools, data.mise, inventory])
  const scoped = useMemo(() => {
    if (filter === 'tools') return tools
    if (!source) return catalog
    const entries: Entry[] = (env.items ?? []).map(item => ({ ...item, manager: source }))
    if (!env.choice) for (const item of miseTools(source, data.mise?.items ?? [])) entries.push({ ...item, manager: 'mise' })
    return groupItems(entries)
  }, [catalog, source, env.items, env.choice, filter, tools, data.mise])
  const needle = useDeferredValue(query.toLowerCase().trim())
  const matches = useMemo(() => {
    const rows = []
    for (const [name, entries] of scoped) {
      const items = filter === 'tools' && toolFilter ? entries.filter(i => i.manager === toolFilter) : entries
      if (!items.length) continue
      if (filter === 'stars' && !favorites.has(name)) continue
      if (filter === 'multi' && !items.some(v => v.version !== items[0]!.version)) continue
      if (needle && !name.toLowerCase().includes(needle) && !items.some(i => [i.name,i.version, i.command, i.goEnv].some(s => s?.toLowerCase().includes(needle)))) continue
      rows.push({name, items})
    }
    return rows
  }, [scoped, filter, favorites, needle, toolFilter])
  const groups = useMemo(() => {
    if (source !== 'mise') return
    const tools: typeof matches = [], runtimes: typeof matches = []
    for (const row of matches) {
      const group = row.items.some(i => qualified.test(i.name)) ? tools : runtimes
      group.push(row)
    }
    return { tools, runtimes }
  }, [matches, source])
  const visible = groups ? (globalTools ? groups.tools : groups.runtimes) : matches
  const pages = Math.ceil(visible.length / pageSize)
  const selectedIndex = selected ? visible.findIndex(row => row.name === selected) : -1
  const currentPage = selectedIndex >= 0 ? Math.floor(selectedIndex / pageSize) : Math.max(0, Math.min(page, pages - 1))
  const rows = visible.slice(currentPage * pageSize, (currentPage + 1) * pageSize)
  const active = rows.find(v => v.name === selected) || rows[0]
  const loading = detecting || pending.length > 0 || env.loading
  const errors = sources.filter(m => data[m]?.error && (!source || source === m) && (!env.choice || source === 'go'))
  function toggleStar(name: string) {
    const next = favorites.has(name) ? [...favorites].filter(v => v !== name) : [...favorites, name]
    setStars(next)
    try { localStorage.setItem(storage, JSON.stringify(next)) } catch { /* Session only. */ }
  }
  const searchFor = (value: string) => {setQuery(value); setPage(0); setSelected('')}
  function focusSource(name:string,manager:Manager,raw:string){
    if(filter!=='all' && filter!==manager) setFilter('all')
    setToolFilter('');env.select('');setGlobalTools(false)
    if(needle && !name.toLowerCase().includes(needle))setQuery(name)
    setSelected(name)
    setDetailFocus(old=>({name,source:`${manager}:${raw}`,revision:(old?.revision??0)+1}))
  }
  const bindingChanged=(record?:Adoption)=>{
    if(record && record.manager!=='toolshelf'){
      const name=aliases.get(record.name)??record.name
      if(!active || active.name===name) focusSource(name,record.manager,record.name)
    } else if(active) setDetailFocus(old=>({name:active.name,revision:(old?.revision??0)+1}))
    void refresh()
  }
  const switchSource = (item: Entry) => {
    setFilter(item.manager); setToolFilter(''); env.select(''); searchFor(item.name); setSelected(groupName(item))
  }
  const switchEnv = (key: string) => { env.select(key); setPage(0); setSelected('') }
  const nav = (f: Filter, label: string, icon: React.ReactNode) => <button key={f} aria-current={filter === f ? 'page' : undefined} onClick={() => { setFilter(f); setToolFilter(''); env.select(''); searchFor('') }}>
    {icon}{label}<span className="ts-count">{counts.get(f) ?? 0}</span>
  </button>
  return <main className="ts-app">
    <aside>
      <div className="ts-logo"><Logo />ToolShelf</div>
      <nav aria-label={t('软件包分类', 'Package categories')}>
        {nav('all', labels.all, <IconPackages />)}
        {nav('tools', labels.tools, <IconWorld />)}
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
      {groups && <div className={styles.groups} role="group" aria-label={t('mise 分类', 'mise categories')}>
        <button aria-pressed={!globalTools} onClick={() => { setGlobalTools(false); setPage(0); setSelected('') }}>{t('开发环境', 'Runtimes')}<span>{groups.runtimes.length}</span></button>
        <button aria-pressed={globalTools} onClick={() => { setGlobalTools(true); setPage(0); setSelected('') }}>{t('全局工具', 'Global tools')}<span>{groups.tools.length}</span></button>
      </div>}
      {filter === 'tools' && <label className={styles.picker}><IconAdjustmentsHorizontal size={17}/><select aria-label={t('按来源筛选','Filter by source')} value={toolFilter} onChange={e => {setToolFilter(e.target.value); setPage(0); setSelected('')}}>
        <option value="">{t('全部来源','All sources')} · {tools.length}</option>
        {toolManagers.map(m => <option key={m} value={m}>{info(m).title} · {tools.filter(([,items]) => items.some(i => i.manager === m)).length}</option>)}
      </select><IconChevronDown size={15}/></label>}
      {env.choices.length > 0 && <>
        <div className={`${styles.groups} ${styles.scope}`} role="group" aria-label={t('环境版本','Environment versions')}>
          <button aria-pressed={!env.choice} onClick={() => switchEnv('')}>{t('当前全局','Current')}</button>
          <button aria-pressed={!!env.choice} onClick={() => switchEnv(env.choice?.key ?? history[0]!.key)}>{t('其他版本','Other')}<span>{history.length}</span></button>
        </div>
        {env.choice ? <label className={styles.picker}><IconVersions size={17}/><select value={env.choice.key} aria-label={t('选择环境版本','Choose environment version')} onChange={e => switchEnv(e.target.value)}>
          {families.map(tool => <optgroup key={tool} label={tool}>{history.filter(c => c.tool === tool).map(c => <option key={c.key} value={c.key}>{c.label}</option>)}</optgroup>)}
        </select><IconChevronDown size={15}/></label> : <div className={styles.context}><IconCheck size={15}/>{env.current || t('当前环境','Current environment')}</div>}
      </>}
      <div className="ts-list" key={`${filter}:${toolFilter}:${env.choice?.key}:${globalTools}:${needle}:${currentPage}`} aria-label={t('软件包列表','Package list')}>
        {sharedError && (!source || source === 'npm') && <details className="ts-error"><summary>{t('npm 共享工具读取失败','Shared npm tools unavailable')}</summary><pre>{sharedError}</pre></details>}
        {env.error && <details open className="ts-error"><summary><IconAlertTriangle />{t('环境读取失败','Could not load environment')}</summary><pre>{env.error}</pre><button disabled={loading} onClick={() => refresh()}>{t('重试','Retry')}</button></details>}
        {discoveryError && <details className="ts-error"><summary><IconAlertTriangle />{t('本机来源检测失败','Source detection failed')}</summary><pre>{discoveryError}</pre><button onClick={() => refresh()} disabled={loading}>{t('重试','Retry')}</button></details>}
        {errors.map(m => <details key={m} className="ts-error"><summary><IconAlertTriangle />{info(m).title} {t('读取失败','could not be loaded')}</summary><pre>{data[m]?.error}</pre><button onClick={() => refresh()} disabled={loading}>{t('重试','Retry')}</button></details>)}
        {rows.map(({ name, items }) => {
          const item = preferred(items)
          const title = shortName(name)
          const sources = [...new Set(items.map(i => info(i.manager).title))]
          const subtitle = sources.length > 1 ? sources.join(' · ') : item.manager === 'mise' && qualified.test(item.name) ? `${t('由 mise 管理','Managed by mise')} · ${item.name.slice(0, -shortName(item.name).length).replace(/[/:]$/, '')}` : item.name !== name ? item.name : title !== name ? name.slice(0, -title.length).replace(/[/:]$/, '') : item.goEnv === 'GOPATH' || item.shared ? `${info(item.manager).title} · ${t('共享','Shared')}` : item.goEnv || info(item.manager).title
          return <button key={name} className="ts-item" aria-pressed={active?.name === name} onClick={() => setSelected(name)}>
            <Mark name={name} /><span className="ts-grow"><strong title={name}>{title}</strong><small title={name}>{subtitle}</small></span>
            {favorites.has(name) && <IconStarFilled className="gold" />}
            {showVersions && <span className={styles.rowVersion}><code title={item.version}>{item.version}</code>{items.length > 1 && <small>{t(`${items.length} 项安装`,`${items.length} installs`)}</small>}</span>}
          </button>
        })}
      </div>
      <footer><span>{visible.length} {t('个软件包',visible.length === 1 ? 'package' : 'packages')}</span>{pages > 1 && <>
        <button disabled={!currentPage} onClick={() => { setSelected(''); setPage(currentPage - 1) }}>{t('上页','Prev')}</button>
        <span>{currentPage + 1} / {pages}</span>
        <button disabled={currentPage + 1 === pages} onClick={() => { setSelected(''); setPage(currentPage + 1) }}>{t('下页','Next')}</button>
      </>}</footer>
    </section>
    <section className="ts-pane">
      <header className="ts-bar"><h2>{t('软件包详情','Package details')}</h2>
        <div className="ts-task-actions">
          <TaskCenter />
          <button className="ts-icon" title={t('接管文件','Manage files')} aria-label={t('接管文件','Manage files')} onClick={()=>setAdoptID('')}><IconFilePlus/></button>
          {!!downloadable.length && <button className="ts-icon" title={t('下载软件包','Download package')} aria-label={t('下载软件包','Download package')} onClick={() => setOperation({manager: source && downloadable.includes(source) ? source : downloadable[0]!, action: 'download', name: query.trim(), version: ''})}><IconDownload /></button>}
          <button className="primary" disabled={detecting || !!env.choice} onClick={() => setOperation({manager: source ?? 'mise', action: 'install', name: query.trim(), version: ''})}><IconPlus />{t('安装软件包','Install package')}</button>
        </div>
      </header>
      {active ? <Details key={`${filter}:${toolFilter}:${env.choice?.key}:${active.name}:${detailFocus?.revision}`} {...active} initialSource={detailFocus?.name===active.name ? detailFocus.source : undefined} records={managed} manage={setAdoptID} related={grouped.get(active.name) ?? active.items} switchSource={switchSource} environment={env.choice} data={data} favorite={favorites.has(active.name)} toggle={() => toggleStar(active.name)} open={setOperation} downloadable={downloadable} /> :
        <div className="ts-empty">{loading ? <IconLoader2 className="ts-spin" /> : <IconPackage />}<h2>{loading ? t('正在读取本机软件包…','Loading local packages…') : query ? t('未找到匹配的软件包','No matching packages') : filter === 'stars' ? t('暂无收藏','No favorites yet') : t('没有可显示的软件包','No packages to display')}</h2>
          {!loading && source === 'go' && !env.choice && env.choices.length > 0 && <p>{t('可在中栏切换 Go 版本，查看其他环境中的工具。','Choose another Go version in the middle pane to view its tools.')}</p>}
          {!loading && query && <button onClick={() => searchFor('')}>{t('清空搜索','Clear search')}</button>}
        </div>}
    </section>
    {operation && <Operation initial={operation} sources={operation.action === 'download' ? downloadable : sources} close={() => setOperation(undefined)} />}
    {adoptID!==undefined&&<AdoptFiles initial={adoptID} records={managed} pending={adoptPending} loadError={adoptError} reload={loadAdoptions} changed={bindingChanged} close={()=>setAdoptID(undefined)}/>}
  </main>
}
