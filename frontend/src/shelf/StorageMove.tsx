import { useEffect, useState } from 'react'
import { Call } from '@wailsio/runtime'
import { managers, type Manager } from './api'
import { available, info } from './marks'
import { useSettings } from './i18n'
import './storage-move.css'

const service = 'foundation/internal/shelf.Service'
type Location = { key:string; kind:string; path:string; logical:string; issue:string }
type Plan = { source:string; destination:string; bytes:number; files:number; token:string }
type Props = {
  networkReady:boolean
  close:()=>void
  setQueueing:(pending:boolean)=>void
  formatBytes:(bytes:number)=>string
}

export default function StorageMove({ networkReady, close, setQueueing, formatBytes }:Props) {
  const { t } = useSettings()
  const [installed,setInstalled] = useState<Manager[]>()
  const [manager,setManager] = useState<Manager>()
  const [locations,setLocations] = useState<Location[]>()
  const [key,setKey] = useState('')
  const [destination,setDestination] = useState('')
  const [plan,setPlan] = useState<Plan>()
  const [busy,setBusy] = useState<'pick'|'preview'|'queue'>()
  const [error,setError] = useState('')
  const kinds:Record<string,string> = {
    data:t('数据','Data'), cache:t('缓存','Cache'), global:t('全局包','Global packages'),
    store:t('包存储','Package store'), modules:t('模块','Modules'), tools:t('工具','Tools'),
  }
  const location = locations?.find(item=>item.key===key)

  useEffect(()=>{
    let stale = false
    managers().then(ids=>{
      if (stale) return
      const list = available(ids).filter(id=>ids.includes(id))
      setInstalled(list)
      setManager(list[0])
    }).catch(e=>{ if (!stale) setError(String(e)) })
    return ()=>{ stale = true }
  },[])

  useEffect(()=>{
    if (!manager) return
    let stale = false
    Call.ByName(`${service}.StorageLocations`,manager).then((items:Location[] | null)=>{
      if (stale) return
      setLocations(items ?? [])
      setKey(items?.find(item=>!item.issue)?.key ?? '')
    }).catch((e:unknown)=>{ if (!stale) setError(String(e)) })
    return ()=>{ stale = true }
  },[manager])

  function changeDestination(value:string) {
    setDestination(value)
    setPlan(undefined)
    setError('')
  }

  async function run(action:'pick'|'preview'|'queue') {
    if (!manager || !location || location.issue || busy) return
    if (action==='queue' && (!networkReady || !plan?.token)) return
    setBusy(action)
    setError('')
    try {
      if (action==='pick') {
        const folder = await Call.ByName(`${service}.PickStorageFolder`)
        if (folder) changeDestination(folder)
      } else if (action==='preview') {
        setPlan(await Call.ByName(`${service}.PreviewStorage`,manager,key,destination))
      } else if (plan) {
        setQueueing(true)
        const id:number = await Call.ByName(`${service}.QueueStorage`,manager,key,plan.destination,plan.token)
        window.dispatchEvent(new CustomEvent('toolshelf:queued',{detail:id}))
        close()
        window.dispatchEvent(new Event('toolshelf:show-tasks'))
      }
    } catch (e) {
      setError(String(e))
      setPlan(undefined)
    } finally {
      if (action==='queue') setQueueing(false)
      setBusy(undefined)
    }
  }

  return <section className="storage-move">
    <h3>{t('存储迁移','Move storage')}</h3>
    {!networkReady && <p role="alert">{t('请先保存或放弃「代理与镜像」中的更改。','Save or discard changes in Proxy & mirrors before queuing a move.')}</p>}
    {manager && <label className="prefs-row">{t('包管理器','Package manager')}
      <select value={manager} disabled={!!busy} onChange={e=>{
        setManager(e.target.value as Manager)
        setLocations(undefined)
        changeDestination('')
      }}>{installed?.map(id=><option key={id} value={id}>{info(id).title}</option>)}</select>
    </label>}
    {!error && !locations && <p role="status">{installed?.length===0 ? t('未找到已安装的包管理器。','No installed package managers found.') : t('读取目录中…','Loading folders…')}</p>}
    {locations?.length===0 && <p>{t('此管理器没有可迁移的目录。','No folders to move for this manager.')}</p>}
    {locations?.map(item=><label key={item.key} className="move-source">
      <input type="radio" name="storage-source" value={item.key} disabled={!!busy || !!item.issue} checked={key===item.key}
        onChange={()=>{setKey(item.key);changeDestination('')}}/>
      <span>{kinds[item.kind] ?? item.kind}<code>{item.path}</code>
        {item.logical && item.logical!==item.path && <code>{t('兼容入口：','Access path: ')}{item.logical}</code>}
        {item.issue && <small>{item.issue}</small>}
      </span>
    </label>)}
    {location && !location.issue && <>
      <div className="prefs-row">
        <input type="text" aria-label={t('目标目录','Destination folder')} placeholder={t('输入目标目录的绝对路径','Absolute destination path')}
          value={destination} spellCheck={false} disabled={!!busy} onChange={e=>changeDestination(e.target.value)}/>
        <button disabled={!!busy} onClick={()=>void run('pick')}>{t('浏览…','Browse…')}</button>
      </div>
      {plan ? <div className="move-plan" aria-live="polite">
        <code>{t('源目录：','From: ')}{plan.source}</code>
        <code>{t('目标目录：','To: ')}{plan.destination}</code>
        <strong>{t(`${plan.files} 个文件，目标磁盘至少需要 ${formatBytes(plan.bytes)} 可用空间。`,`${plan.files} files. Allow at least ${formatBytes(plan.bytes)} free on the destination drive.`)}</strong>
        <p>{t('原目录将保留为备份，旧路径将通过链接指向新目录。请关闭占用这些文件的程序，直到迁移完成。','The original folder stays as a backup. A link at the old path will point to the new folder. Close apps using these files until the move finishes.')}</p>
        <div className="prefs-row">
          <button disabled={!!busy} onClick={()=>setPlan(undefined)}>{t('取消','Cancel')}</button>
          <button className="primary" disabled={!!busy || !networkReady || !plan.token} onClick={()=>void run('queue')}>{t('确认迁移','Confirm move')}</button>
        </div>
      </div> : <button className="primary" disabled={!!busy || !destination.trim()} onClick={()=>void run('preview')}>
        {busy==='preview' ? t('扫描中…','Scanning…') : t('预览迁移','Preview move')}
      </button>}
    </>}
    {error && <div className="ts-error" role="alert">{error}</div>}
  </section>
}
