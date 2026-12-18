import { useEffect, useRef, useState } from 'react'
import { IconArrowUp, IconBrandGithub, IconCheck, IconFolderOpen, IconLoader2, IconPlus, IconRefresh, IconScan, IconX } from '@tabler/icons-react'
import { adopt, adoptionLatest, pickAdoptionFile, previewAdoption, queueAdoption, releaseAdoption, type Adoption } from './api'
import { useSettings } from './i18n'
import { info, Mark } from './marks'
import { ReleaseAdopt, ReleaseRisk } from './ReleaseAdopt'
import Takeover from './Takeover'
import './adopt.css'

type Decision = {action: 'adopt' | 'release' | 'update'; plan: Adoption; latest?: string}
type Result = {latest?: string; error?: string}
type Props = {
  initial: string; records: Adoption[]; pending: boolean; loadError: string
  reload: () => void; changed: (record?:Adoption) => void; close: () => void
}

function Summary({plan}: {plan: Adoption}) {
  const {t} = useSettings()
  const release=plan.manager==='toolshelf'
  const mode=plan.mode==='jar' ? 'GitHub · JAR' : plan.mode==='zip' ? t('GitHub · ZIP 目录','GitHub · ZIP folder') :
    plan.mode==='portable' ? t('单文件覆盖','Portable file') : t('原来源更新','Native update')
  return <div className="adopt-summary">
    <Mark name={release?'gh':plan.manager} size={31}/>
    <div><strong>{plan.manager==='toolshelf' ? 'ToolShelf' : info(plan.manager)?.title ?? plan.manager} · {plan.name}</strong>
      <small>{mode} · {plan.version === 'Unknown' ? t('版本未知','Version unknown') : plan.version}</small>
      {plan.source && <code>{plan.source}</code>}
    </div>
  </div>
}

export default function AdoptFiles({initial,records,pending,loadError,reload,changed,close}:Props) {
  const {t}=useSettings()
  const dialog=useRef<HTMLDialogElement>(null)
  const [view,setView]=useState<'list'|'file'|'scan'|'github'>('list')
  const [path,setPath]=useState('')
  const [name,setName]=useState('')
  const [plans,setPlans]=useState<Adoption[]>()
  const [decision,setDecision]=useState<Decision>()
  const [ack,setAck]=useState(false)
  const [busy,setBusy]=useState('')
  const [error,setError]=useState('')
  const [results,setResults]=useState<Record<string,Result>>({})
  const ready=!busy && !pending && !loadError
  const portable=decision?.plan.mode==='portable' && decision.action!=='release'
  const releaseMode=decision?.action==='update' ? decision.plan.mode : undefined
  const needsAck=portable||releaseMode==='jar'||releaseMode==='zip'
  const sorted=initial ? [...records.filter(r=>r.id===initial),...records.filter(r=>r.id!==initial)] : records
  const confirmTitle=decision?.action==='release' ? t('确认解除接管','Stop managing') : decision?.action==='update' ? t('确认更新','Confirm update') : t('确认接管','Confirm adoption')
  useEffect(()=>{
    const el=dialog.current!
    el.showModal()
    return ()=>el.close()
  },[])
  useEffect(()=>{setResults({})},[records])
  const ask=(next?:Decision)=>{setDecision(next);setAck(false);setError('');dialog.current?.scrollTo(0,0)}
  const reset=()=>{setView('list');setPlans(undefined);setName('');setPath('');ask()}
  const lock=(locked:boolean)=>setBusy(locked?'save':'')
  const pick=async()=>{
    setBusy('pick');setError('')
    try {const file=await pickAdoptionFile();if(file){setPath(file);setPlans(undefined)}}
    catch(e){setError(String(e))}finally{setBusy('')}
  }
  const preview=async(file=path,tool=name)=>{
    if(!file.trim()||busy)return
    setBusy('preview');setError('');setPlans(undefined)
    try {setPlans(await previewAdoption(file.trim(),tool.trim()))}
    catch(e){setError(String(e))}finally{setBusy('')}
  }
  const check=async(id:string)=>{
    setBusy(id);setError('')
    try {const latest=await adoptionLatest(id);setResults(old=>({...old,[id]:{latest}}))}
    catch(e){setResults(old=>({...old,[id]:{error:String(e)}}))}finally{setBusy('')}
  }
  const save=async()=>{
    if(!decision||busy||(needsAck&&!ack))return
    const {plan,action}=decision
    setBusy('save');setError('')
    try {
      if(action==='update'){
        await queueAdoption(plan.id)
        close();window.dispatchEvent(new Event('toolshelf:show-tasks'));return
      }
      if(action==='release'){await releaseAdoption(plan.id);changed()}
      else changed(await adopt(plan))
      reset()
    }catch(e){setError(String(e))}finally{setBusy('')}
  }
  return <dialog className="ts-dialog ts-adopt" data-view={view} ref={dialog} aria-labelledby="adopt-title" onCancel={e=>{
    e.preventDefault();if(busy==='save'||busy==='pick')return
    if(decision)ask();else close()
  }}>
    <header><h2 id="adopt-title">{decision ? confirmTitle : view==='scan' ? t('扫描本机安装','Scan installations') : view==='github' ? 'GitHub Releases' : t('接管文件','Manage files')}</h2>
      <button className="ts-icon" disabled={busy==='save'||busy==='pick'} aria-label={t('关闭','Close')} onClick={close}><IconX/></button>
    </header>
    {decision ? <>
      <div className="adopt-card"><Summary plan={decision.plan}/><code>{decision.plan.path}</code></div>
      {decision.action==='release' ? <p>{t('只删除 ToolShelf 中的接管记录。原文件、已安装的软件包和备份均会保留。','Only remove this ToolShelf association. The original file, installed package and backups stay in place.')}</p> : <>
        {decision.action==='adopt' && <p>{t('现在只保存接管关系，不会下载或修改文件。以后更新时使用上方管理器。','This only records the association. No downloads or changes to the file until you update it.')}</p>}
        {decision.action==='update' && <p>{decision.latest ? t(`计划更新到 ${decision.latest}，最终版本以执行时为准。`,`Target: ${decision.latest}. The version is resolved again at execution.`) : t('将检查并更新到此来源的最新版本。','Check and update to the latest version from this source.')}</p>}
        {releaseMode==='jar'||releaseMode==='zip' ? <>
          <ReleaseRisk mode={releaseMode}/>
          <label className="adopt-ack"><input type="checkbox" checked={ack} onChange={e=>setAck(e.target.checked)}/>{t('我信任该仓库，已关闭程序，确认允许覆盖更新。','I trust this repository, closed the program and allow this update to overwrite files.')}</label>
        </> : portable ? <>
          <div className="ts-warning">{t('更新会用 mise 下载的同名程序覆盖上方文件，先备份原件，不切换全局版本。不会同步 DLL、插件或其他资源。','Updates replace this file with a matching program from mise after backing it up. Global versions, DLLs, plugins and other assets are not updated.')}</div>
          <label className="adopt-ack"><input type="checkbox" checked={ack} onChange={e=>setAck(e.target.checked)}/>{t('我已核对来源和路径，确认这是独立便携程序并允许更新时覆盖。','I verified the source and path. This is a standalone binary and I allow replacement on update.')}</label>
        </> : <div className="ts-warning">{t('将通过原包管理器升级整个软件包，而非只替换单个文件。请先核对安装位置。','The original manager upgrades the entire package, not just one file. Verify the installation path.')}</div>}
      </>}
      {error && <p role="alert" className="ts-error">{error}</p>}
      <footer><button disabled={!!busy} onClick={()=>ask()}>{t('取消','Cancel')}</button>
        <button className={decision.action==='release'?'destructive':'primary'} disabled={!!busy||(needsAck&&!ack)} onClick={save}>{busy&&<IconLoader2 className="ts-spin"/>}{confirmTitle}</button></footer>
    </> : view==='github' ? <ReleaseAdopt reload={changed} close={reset} onLock={lock}/> :
    view==='scan' ? <Takeover back={reset} close={close} onLock={lock} selectFile={file=>{
      setView('file');setPath(file);setName('');ask();void preview(file,'')
    }}/> : view==='file' ? <>
      <form onSubmit={e=>{e.preventDefault();void preview()}}>
        <label>{t('本地可执行文件','Local executable')}
          <span className="adopt-path"><input required autoFocus disabled={!!busy} spellCheck={false} placeholder={t('输入文件的绝对路径','Enter an absolute file path')} value={path} onChange={e=>{setPath(e.target.value);setPlans(undefined);setError('')}}/>
            <button type="button" disabled={!!busy} onClick={pick}><IconFolderOpen/>{t('浏览','Browse')}</button></span>
        </label>
        <label>{t('指定 mise 工具名（可选）','mise tool name (optional)')}<input disabled={!!busy} value={name} onChange={e=>{setName(e.target.value);setPlans(undefined);setError('')}} placeholder={t('例：rg 对应 ripgrep','Example: ripgrep for rg')} spellCheck={false}/></label>
        <p>{name.trim()?t('此方式仅适用于独立便携程序。预览只查询 mise 注册表，不安装软件。','Standalone files only. Preview checks the mise registry without installing anything.'):t('留空以自动识别。需要其他库或资源的程序，请始终使用原安装来源。','Leave blank to detect the original source. Programs with companion libraries or assets require their native installer.')}</p>
        <footer><button type="button" disabled={!!busy} onClick={reset}>{t('返回列表','Back to list')}</button><button type="submit" disabled={!!busy||!path.trim()} className="primary">{busy==='preview'&&<IconLoader2 className="ts-spin"/>}{t('预览来源','Preview sources')}</button></footer>
      </form>
      {error && <p className="ts-error" role="alert">{error}</p>}
      {plans?.length===0&&<p role="status">{t('未找到可接管的来源。独立便携程序可手动指定 mise 工具名。','No source found. For a standalone binary, specify its mise tool name.')}</p>}
      {plans?.map((plan,i)=><div key={i} className="adopt-card">
        <Summary plan={plan}/><code>{plan.path}</code>
        {plan.issue&&<p role="alert" className="ts-error">{plan.issue}</p>}
        <div className="adopt-actions"><button className="primary" disabled={!!busy||!!plan.issue} onClick={()=>ask({action:'adopt',plan})}><IconCheck/>{t('选择此来源','Select source')}</button></div>
      </div>)}
    </> : <>
      <div className="adopt-actions">
        <button className="primary" onClick={()=>setView('scan')} disabled={!!busy}><IconScan/>{t('扫描并接管','Scan & manage')}</button>
        <button onClick={()=>setView('file')} disabled={!ready}><IconPlus/>{t('添加文件','Add file')}</button>
        <button onClick={()=>setView('github')} disabled={!ready}><IconBrandGithub/>GitHub Releases</button>
      </div>
      <div className="adopt-actions"><strong className="ts-grow">{t('已接管','Managed')} · {records.length}</strong>
        <button className="ts-icon" aria-label={t('刷新文件','Refresh files')} onClick={reload} disabled={pending||!!busy}><IconRefresh className={pending?'ts-spin':''}/></button></div>
      {loadError&&<p role="alert" className="ts-error">{loadError}</p>}
      {ready && !records.length && <p>{t('添加本机文件，预览能管理它的来源，再决定是否接管。','Choose a file and review available sources before allowing one to manage updates.')}</p>}
      {sorted.map(plan=>{
        const result=results[plan.id]
        const current=result?.latest==='' && plan.version!=='Unknown'
        return <div key={plan.id} className="adopt-card" data-highlight={plan.id===initial}>
          <Summary plan={plan}/><code>{plan.path}</code>
          {(plan.issue||result?.error)&&<p role="alert" className="ts-error">{plan.issue||result?.error}</p>}
          <div className="adopt-actions">
            <button disabled={!!busy||pending} onClick={()=>ask({action:'release',plan})}>{t('解除接管','Stop managing')}</button>
            {!plan.issue && <>
              <button disabled={!!busy||!ready} onClick={()=>check(plan.id)}>{busy===plan.id?<IconLoader2 className="ts-spin"/>:<IconRefresh/>}{t('检查更新','Check updates')}</button>
              <button disabled={!!busy||!ready||current} className="primary" onClick={()=>ask({action:'update',plan,latest:result?.latest})}>
                {!current&&<IconArrowUp/>}{current?t('暂无更新','Up to date'):result?.latest?t(`更新到 ${result.latest}`,`Update to ${result.latest}`):t('更新','Update')}
              </button>
            </>}
          </div>
        </div>
      })}
    </>}
  </dialog>
}
