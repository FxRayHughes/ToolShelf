import { useEffect, useRef, useState } from 'react'
import { Call } from '@wailsio/runtime'
import { IconSettings, IconX, IconPalette, IconAdjustments, IconDatabase, IconRefresh, IconCheck, IconWorld, IconCloudDownload, IconFolderSymlink } from '@tabler/icons-react'
import AppUpdate from './AppUpdate'
import StorageMove from './StorageMove'
import Network from './Network'
import { enqueue, managers, type Manager, type Task } from './api'
import { info, available } from './marks'
import { useSettings, languages, sizes, themes, changeSettings, type Preferences } from './i18n'
import './settings.css'

type Space = { path:string; bytes:number; cleanable:boolean; note:string }
type Report = Partial<Record<Manager, Space | Error>>
function bytes(n:number) {
  const i = Math.max(0,Math.min(4,Math.floor(Math.log(Math.max(n,1)) / Math.log(1024))))
  return `${(n/1024**i).toFixed(i ? 1 : 0)} ${['B','KiB','MiB','GiB','TiB'][i]}`
}
function Storage() {
  const { t }=useSettings()
  const [sources,setSources]=useState<Manager[]>([])
  const [report,setReport]=useState<Report>({})
  const [error,setError]=useState('')
  const [scan,setScan]=useState(0)
  const [confirm,setConfirm]=useState<Manager>()
  const [sending,setSending]=useState(false)
  const [queued,setQueued]=useState<Manager[]>([])
  useEffect(()=>{
    const finished=(event:Event)=>{
      const completed=(event as CustomEvent<Task[]>).detail?.filter(task=>task.action==='clean')
      if(!completed?.length)return
      setQueued(current=>current.filter(id=>!completed.some(task=>task.manager===id)))
      setScan(v=>v+1)
    }
    window.addEventListener('toolshelf:finished',finished)
    return ()=>window.removeEventListener('toolshelf:finished',finished)
  },[])
  useEffect(()=>{
    let cancelled=false
    setReport({});setError('');setConfirm(undefined)
    managers().then(ids=>{
      if(cancelled)return
      const next=available(ids).filter(m=>ids.includes(m))
      setSources(next)
      for (const manager of next) {
        Call.ByName('foundation/internal/shelf.Service.Space',manager).then((response:Space)=>{
          if(!cancelled)setReport(old=>({...old,[manager]:response}))
        }).catch((e:unknown)=>{
          if(!cancelled)setReport(old=>({...old,[manager]:new Error(String(e))}))
        })
      }
    }).catch((e:unknown)=>{if(!cancelled)setError(String(e))})
    return ()=>{cancelled=true}
  },[scan])
  const clean=async(id:Manager)=>{
    setSending(true);setError('')
    try { await enqueue(id,'clean','','');setQueued(old=>[...old,id]);setConfirm(undefined) }
    catch(e){setError(String(e))}finally{setSending(false)}
  }
  const pending=sources.some(m=>!report[m])
  return <>
    <div className="prefs-row"><h3>{t('存储空间','Storage')}</h3>
      <button onClick={()=>setScan(v=>v+1)} disabled={pending||sending}><IconRefresh/>{t('重新扫描','Rescan')}</button></div>
    <p>{t('只清理所选管理器的缓存。下次安装可能需要重新下载文件。','Only the selected cache will be cleared. Future installs may download files again.')}</p>
    {error && <div role="alert" className="ts-error">{error}</div>}
    {sources.map(id=>{
      const item=report[id], title=info(id).title
      return <div className="prefs-space" key={id}>
        <div className="prefs-row"><b>{title}</b>
          {!item?t('扫描中…','Scanning…'):item instanceof Error?t('无法读取','Unavailable'): <>
            <strong>{item.path || item.bytes>0 ? bytes(item.bytes) : '—'}</strong>
            {item.cleanable && (queued.includes(id)?<span>{t('已入队','Queued')}</span>:<button disabled={sending || confirm===id} onClick={()=>setConfirm(id)}>{t('清理缓存','Clear cache')}</button>)}
          </>}
        </div>
        {item instanceof Error?<p>{item.message}</p>:item && <>{item.path && <code>{item.path}</code>}<p>{item.note}</p></>}
        {confirm===id && <div className="prefs-row" role="alert"><span>{t(`确认清理 ${title} 缓存？`,`Clear the ${title} cache?`)}</span>
          <button disabled={sending} onClick={()=>setConfirm(undefined)}>{t('取消','Cancel')}</button>
          <button disabled={sending} className="destructive" onClick={()=>void clean(id)}>{t('确认清理','Confirm')}</button></div>}
      </div>
    })}
  </>
}

function PreferencesDialog({ close }:{close:()=>void}) {
  const {t,language,layout,theme,showPaths,showVersions,pageSize,saved}=useSettings()
  const [page,setPage]=useState(0)
  const [networkState,setNetworkState]=useState<'ready'|'dirty'|'saving'>('ready')
  const [discard,setDiscard]=useState(false)
  const [queueing,setQueueing]=useState(false)
  const requestClose=()=>{
    if(networkState==='saving'||queueing)return
    if(networkState==='dirty'){setDiscard(true);return}
    close()
  }
  const dialog=useRef<HTMLDialogElement>(null)
  useEffect(()=>{const el=dialog.current!;el.showModal();return ()=>el.close()},[])
  const sections=[t('外观与语言','Appearance'),t('功能设置','Features'),t('空间管理','Storage'),t('代理与镜像','Proxy & mirrors'),t('应用更新','App updates'),t('存储迁移','Move storage')]
  const layouts: [Preferences['layout'],string][]=[['normal',t('标准','Standard')],['compact',t('紧凑','Compact')],['wide',t('加宽列表','Wide list')]]
  return <dialog className="ts-prefs" ref={dialog} aria-labelledby="prefs-title" onCancel={e=>{e.preventDefault();if(discard)setDiscard(false);else requestClose()}}>
    <header><h2 id="prefs-title">{t('设置','Settings')}</h2>
      {discard ? <div className="prefs-network-discard" role="alert">
        {t('放弃未保存的网络设置？','Discard unsaved network changes?')}
        <button onClick={()=>{setPage(3);setDiscard(false)}}>{t('返回编辑','Keep editing')}</button>
        <button className="destructive" onClick={close}>{t('放弃','Discard')}</button>
      </div> : <button disabled={networkState==='saving'||queueing} className="ts-icon" aria-label={t('关闭','Close')} onClick={requestClose}><IconX/></button>}</header>
    <div className="prefs-body" inert={discard}>
      <div className="prefs-tabs">{[IconPalette,IconAdjustments,IconDatabase,IconWorld,IconCloudDownload,IconFolderSymlink].map((Icon,i)=><button key={i} disabled={queueing} aria-pressed={page===i} onClick={()=>setPage(i)}><Icon/>{sections[i]}</button>)}
        <small>ToolShelf · {__APP_VERSION__}</small></div>
      <div className="prefs-content" key={page} hidden={page===3}>
        {!saved && <p role="alert">{t('无法写入本地存储，更改仅本次生效。','Local storage unavailable. Changes apply to this session only.')}</p>}
        {page===0 && <>
          <h3>{t('主题','Theme')}</h3>
          <div className="prefs-themes">{[null,...themes].map((preset,i)=>{
            const name=preset?.name??'auto'
            const p=preset?.palette
            return <button key={name} aria-pressed={theme===name} onClick={()=>changeSettings({theme:name})}>
              <span style={{background:p?.bg.content || 'linear-gradient(120deg,#fff 50%,#232730 50%)',color:p?.accent || '#4385fe'}}>
                <i style={{background:p?.bg.sidebar}}/><i/><i/>{theme===name && <IconCheck size={16}/>}
              </span>{[t('跟随系统','System'),t('浅色','Light'),t('深色','Dark'),t('黑曜','Obsidian')][i]}
            </button>
          })}</div>
          <h3>{t('布局','Layout')}</h3>
          <div className="prefs-layouts">{layouts.map(([name,title])=><button key={name} aria-pressed={layout===name} onClick={()=>changeSettings({layout:name})}>{title}</button>)}</div>
          <label className="prefs-row">{t('显示语言','Language')}<select value={language} onChange={e=>changeSettings({language:e.target.value==='zh'?'zh':'en'})}>
            {Object.entries(languages).map(([k,l])=><option key={k} value={k}>{l.nativeName}</option>)}
          </select></label>
        </>}
        {page===1 && <>
          <h3>{t('软件包浏览','Package browser')}</h3>
          <label className="prefs-row">{t('默认展开安装路径','Expand installation paths')}<input type="checkbox" checked={showPaths} onChange={e=>changeSettings({showPaths:e.target.checked})}/></label>
          <label className="prefs-row">{t('在列表中显示版本号','Show versions in list')}<input type="checkbox" checked={showVersions} onChange={e=>changeSettings({showVersions:e.target.checked})}/></label>
          <label className="prefs-row">{t('每页软件包数量','Packages per page')}<select value={pageSize} onChange={e=>changeSettings({pageSize:Number(e.target.value)})}>{sizes.map(n=><option key={n}>{n}</option>)}</select></label>
        </>}
        {page===2 && <Storage/>}
        {page===4 && <AppUpdate networkReady={networkState==='ready'} close={requestClose}/>}
        {page===5 && <StorageMove networkReady={networkState==='ready'} close={close} setQueueing={setQueueing} formatBytes={bytes}/>}
      </div>
      <div className="prefs-content" hidden={page!==3}><Network visible={page===3} onState={setNetworkState}/></div>
    </div>
  </dialog>
}
export default function Settings(){
  const [open,setOpen]=useState(false)
  const { t }=useSettings()
  return <><button className="ts-settings" onClick={()=>setOpen(true)}><IconSettings/>{t('设置','Settings')}</button>{open && <PreferencesDialog close={()=>setOpen(false)}/>}</>
}
