import { useEffect, useState } from 'react'
import { Call } from '@wailsio/runtime'
import { IconArrowLeft, IconLoader2, IconRefresh } from '@tabler/icons-react'
import { useSettings } from './i18n'
import { Mark, info } from './marks'
import './takeover.css'

const service = 'foundation/internal/shelf.Service'
const supported = new Set(['7zip','java','zig','ripgrep'])
const removable = (['scoop','winget'] as const).filter(id => !!info(id))
type Detected = {
  tool:string; manager:string; name:string; version:string; path:string; file:string; vendor:string
  active:boolean; linked:boolean; bytes:number
}
type Target = Detected & {alias:string; cleanup:boolean; reason:string}
type Plan = {tool:string; token:string; primary:string; items:Target[]; issue:string}
type Props = {back:()=>void; close:()=>void; onLock:(locked:boolean)=>void; selectFile:(file:string)=>void}

function size(bytes:number) {
  if (!(bytes>0)) return '—'
  const i=Math.min(4,Math.floor(Math.log2(bytes)/10))
  return `${(bytes/1024**i).toFixed(i?1:0)} ${['B','KiB','MiB','GiB','TiB'][i]}`
}

function groupInstalls(rows:Detected[]) {
  const groups=new Map<string,{items:Detected[]; bytes:number; versions:Map<string,number>}>()
  const counted=new Set<string>()
  for(const row of rows){
    const group=groups.get(row.tool) ?? {items:[],bytes:0,versions:new Map<string,number>()}
    group.items.push(row)
    const key=/^[a-z]:/i.test(row.path)?row.path.toLowerCase():row.path
    if(!row.linked && key && !counted.has(key)){
      counted.add(key)
      if(row.bytes>0)group.bytes+=row.bytes
      if(row.version && row.version!=='Unknown')group.versions.set(row.version,(group.versions.get(row.version)??0)+1)
    }
    groups.set(row.tool,group)
  }
  return [...groups].sort(([,a],[,b])=>b.items.length-a.items.length || b.bytes-a.bytes)
}

function Installation({row,duplicate,children}:{row:Detected; duplicate?:boolean; children:React.ReactNode}) {
  const {t}=useSettings()
  const manager=row.manager==='local' ? t('本地','Local') : row.manager==='scoop'||row.manager==='winget' ? info(row.manager).title : row.manager
  return <div className="take-row">
    <div className="take-line">
      <strong>{manager} · {row.version && row.version!=='Unknown'?row.version:t('版本未知','Version unknown')}</strong>
      {row.vendor && <span>{row.vendor}</span>}
      {row.active && <span className="ts-active">{row.manager==='winget'?t('已安装','Installed'):t('当前','Active')}</span>}
      {row.linked && <span className="ts-linked">{t('目录链接','Linked')}</span>}
      {duplicate && <span className="take-repeat">{t('同版本多份','Same version')}</span>}
      <span className="take-size">{row.linked?'—':size(row.bytes)}</span>
    </div>
    <code>{row.name} · {row.path}</code>
    {children}
  </div>
}

function Preview({plan,back,close,onLock}:{plan:Plan}&Omit<Props,'selectFile'>) {
  const {t}=useSettings()
  const [cleanup,setCleanup]=useState<string[]>([])
  const [confirmed,setConfirmed]=useState(false)
  const [busy,setBusy]=useState(false)
  const [error,setError]=useState('')
  const java=plan.tool==='java'
  const items=plan.items??[]
  const valid=!!plan.token && !plan.issue && items.length>0 && supported.has(plan.tool)
  const options=!valid||java ? [] : removable.filter(m=>items.some(i=>i.manager===m && i.cleanup))
  const selected=options.filter(m=>cleanup.includes(m))
  const deleting=selected.length>0
  const canQueue=valid && !busy && (!deleting||confirmed)
  const queue=async()=>{
    if(!canQueue)return
    onLock(true);setBusy(true);setError('')
    try {
      const id:number=await Call.ByName(`${service}.QueueTakeover`,plan.tool,plan.token,selected)
      window.dispatchEvent(new CustomEvent('toolshelf:queued',{detail:id}))
      close();window.dispatchEvent(new Event('toolshelf:show-tasks'))
    } catch(e){setError(String(e));setConfirmed(false)}
    finally {onLock(false);setBusy(false)}
  }
  return <>
    <div className="adopt-actions">
      <button autoFocus disabled={busy} onClick={back}><IconArrowLeft/>{t('扫描结果','Scan results')}</button>
      <strong className="ts-grow">{plan.tool} → mise · {t('迁移预览','Migration preview')}</strong>
    </div>
    <p>{t('将外部安装复制到 mise 并校验，已有目录链接可能被独立副本替换。默认保留原安装。','Copy external installations into mise and verify them. Directory links may be replaced with independent copies. Originals are kept by default.')}</p>
    {java && <p>{t('Java 保留所有版本，不卸载任何原安装。','All Java versions are retained. No original installation will be removed.')}</p>}
    {plan.primary && <div className="take-primary">{t('将设为 mise 全局版本','New mise global default')} · <strong>{plan.tool}@{plan.primary}</strong></div>}
    {!valid && <p className="ts-error" role="alert">{plan.issue || t('没有可执行的计划，请重新扫描。','No valid plan. Scan again.')}</p>}
    <div className="adopt-card">
      {items.map((item,i)=><Installation key={i} row={item}>
        <div className="take-line">
          {item.alias && <strong>→ mise · {plan.tool}@{item.alias}</strong>}
          {item.cleanup && selected.some(m=>m===item.manager) && <strong className="take-danger">{t('将卸载原安装','Original will be removed')}</strong>}
        </div>
        {item.reason && <small>{item.reason}</small>}
      </Installation>)}
    </div>
    {options.length>0 && <fieldset disabled={busy} className="take-clean">
      <legend>{t('迁移后清退旧安装（可选）','Remove previous installations after migration (optional)')}</legend>
      {options.map(manager=><label className="adopt-ack" key={manager}>
        <input type="checkbox" checked={selected.includes(manager)} onChange={e=>{
          const checked=e.target.checked
          setConfirmed(false)
          setCleanup(old=>checked?[...old,manager]:old.filter(m=>m!==manager))
        }}/>
          {info(manager).title} · {[...new Set(items.filter(i=>i.manager===manager && i.cleanup).map(i=>i.name))].join(', ')}
      </label>)}
      {deleting && <>
        <div className="ts-warning">{t('将删除所选来源中该软件的旧安装、所有历史版本和系统集成，可能需要管理员权限。不会卸载包管理器本身。','This removes the old installation, all historical versions and system integration for this software from the selected sources. Administrator privileges may be required. The package managers themselves stay installed.')}</div>
        <label className="adopt-ack"><input type="checkbox" checked={confirmed} onChange={e=>setConfirmed(e.target.checked)}/>
          {t('我已核对预览，确认卸载以上旧安装及全部历史版本。','I reviewed the preview and confirm removal of these installations and all their previous versions.')}
        </label>
      </>}
    </fieldset>}
    {error && <p className="ts-error" role="alert">{error}</p>}
    <footer><button disabled={busy} onClick={back}>{t('取消','Cancel')}</button>
      <button disabled={!canQueue} className={deleting?'destructive':'primary'} onClick={queue}>
        {busy && <IconLoader2 className="ts-spin"/>}{deleting?t('接管并清退旧安装','Migrate and remove originals'):t('一键接管到 mise','Migrate to mise')}
      </button>
    </footer>
  </>
}

export default function Takeover({back,close,onLock,selectFile}:Props) {
  const {t}=useSettings()
  const [groups,setGroups]=useState<ReturnType<typeof groupInstalls>>()
  const [revision,setRevision]=useState(0)
  const [busy,setBusy]=useState('')
  const [error,setError]=useState('')
  const [failedTool,setFailedTool]=useState('')
  const [plan,setPlan]=useState<Plan>()
  useEffect(()=>{
    let ignore=false
    const scan=async()=>{
      try {
        const items:Detected[]=await Call.ByName(`${service}.ScanInstalls`)
        if(!ignore)setGroups(groupInstalls(items??[]))
      } catch(e){if(!ignore)setError(String(e))}
    }
    void scan()
    return ()=>{ignore=true}
  },[revision])
  const preview=async(tool:string)=>{
    setBusy(tool);setError('');setFailedTool('')
    try {
      const next:Plan=await Call.ByName(`${service}.PlanTakeover`,tool)
      if(next.tool!==tool)throw new Error(t('计划不匹配，请重新扫描。','Plan mismatch. Scan again.'))
      setPlan(next)
    } catch(e){setError(String(e));setFailedTool(tool)}finally{setBusy('')}
  }
  if(plan)return <Preview plan={plan} back={()=>setPlan(undefined)} close={close} onLock={onLock}/>
  const scanning=!groups&&!error
  return <>
    <div className="adopt-actions">
      <button onClick={back}><IconArrowLeft/>{t('返回列表','Back to list')}</button>
      <strong role="status" className="ts-grow">{scanning?t('正在扫描…','Scanning…'):groups && t(`${groups.length} 组工具`,`${groups.length} tool groups`)}</strong>
      <button disabled={scanning||!!busy} onClick={()=>{setGroups(undefined);setError('');setRevision(n=>n+1)}}><IconRefresh className={scanning?'ts-spin':''}/>{t('重新扫描','Rescan')}</button>
    </div>
    {groups?.length===0 ? <p role="status">{t('未发现可识别的安装。','No recognized installations found.')}</p> : groups &&
      <p>{t('按工具分组。占用为已知目录大小之和，不含链接，不等于可释放空间。单独接管沿用原来源；整组迁移请先预览。','Grouped by tool. Sizes exclude links and unknown sizes, and do not represent reclaimable space. Manage individual files with their original source or preview a group migration.')}</p>}
    {!groups && error && <p role="alert" className="ts-error">{error}</p>}
    {groups?.map(([tool,{items,versions,bytes}])=><section className="adopt-card take-group" key={tool}>
      <div className="adopt-actions">
        <Mark name={tool} size={28}/><strong className="ts-grow">{tool} · {items.length} · {size(bytes)}</strong>
        {supported.has(tool) && items.some(i=>i.manager!=='mise') &&
          <button className="primary" disabled={!!busy} onClick={()=>preview(tool)}>{busy===tool && <IconLoader2 className="ts-spin"/>}{t('预览接管到 mise','Preview move to mise')}</button>}
      </div>
      {failedTool===tool && error && <p role="alert" className="ts-error">{error}</p>}
      {items.map((item,i)=><Installation key={i} row={item} duplicate={!item.linked && (versions.get(item.version)??0)>1}>
        {item.file && <div className="adopt-actions"><button disabled={!!busy} title={item.file} onClick={()=>selectFile(item.file)}>{t('单独接管文件','Manage this file')}</button></div>}
      </Installation>)}
    </section>)}
  </>
}
