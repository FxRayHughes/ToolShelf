import { useEffect, useLayoutEffect, useState } from 'react'
import { Call } from '@wailsio/runtime'
import { managers, type Manager } from './api'
import { available, info } from './marks'
import { useSettings } from './i18n'
import './network.css'
import { IconArrowUp, IconArrowDown, IconTrash } from '@tabler/icons-react'

type Mirror = { url: string; enabled: boolean }
type Options = {
  proxy: string; mirrors: Mirror[]; defaults: Mirror[]; proxyHint: string; mirrorHint: string
  proxyEnabled: boolean; mirrorEnabled: boolean
}
type Edit = Pick<Options, 'proxy' | 'mirrors'>
type Scope = Manager | 'default' | 'toolshelf'
const service = 'foundation/internal/shelf.Service'
function valid(text: string) {
  const value = text.trim()
  if (!value) return true
  if (!/^https?:\/\/[^/]/i.test(value) || /[?#\\\s]/.test(value) || value.split('/')[2]?.includes('@')) return false
  try { return !!new URL(value).hostname } catch { return false }
}

export default function Network({ visible, onState }: {
  visible: boolean; onState: (state: 'ready' | 'dirty' | 'saving') => void
}) {
  const { t } = useSettings()
  const [sources, setSources] = useState<Scope[]>([])
  const [id, setId] = useState<Scope>()
  const [saved, setSaved] = useState<Partial<Record<Scope, Options>>>({})
  const [drafts, setDrafts] = useState<Partial<Record<Scope, Edit>>>({})
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const [saving, setSaving] = useState(false)
  const [success, setSuccess] = useState(false)
  const base = id && saved[id]
  const values = (id && drafts[id]) ?? base
  const dirty = (m: Scope) => !!drafts[m] && (drafts[m]?.proxy !== saved[m]?.proxy || JSON.stringify(drafts[m]?.mirrors) !== JSON.stringify(saved[m]?.mirrors))
  const isDefault = id === 'default'
  const fallback = saved.default?.proxy
  const unsaved = sources.some(dirty)
  useLayoutEffect(() => { onState(saving ? 'saving' : unsaved ? 'dirty' : 'ready') }, [saving, unsaved, onState])
  useEffect(() => {
    if (!visible || base) return
    let stale = false
    const load = async () => {
      setError('')
      if (!id) {
        const [ids, defaults] = await Promise.all([managers(), Call.ByName(`${service}.Network`, 'default')])
        if (!stale) {
          setSaved({ default: defaults })
          setSources(['default', 'toolshelf', ...available(ids)])
          setId('default')
        }
        return
      }
      const options: Options = await Call.ByName(`${service}.Network`, id)
      if (!stale) setSaved(old => ({ ...old, [id]: options }))
    }
    void load().catch(reason => { if (!stale) setError(String(reason)) })
    return () => { stale = true }
  }, [visible, id, base, retry])

  function edit(next: Edit) {
    if (!id) return
    setDrafts(old => ({ ...old, [id]: next }))
    setSuccess(false); setError('')
  }
  const validProxy = valid(values?.proxy || '') && !values?.proxy.trim().replace(/^https?:\/\//i, '').replace(/\/$/,'').includes('/')
  const addresses = values?.mirrors.map(m => m.url.trim().replace(/\/+$/,'')) ?? []
  const validMirror = (m:Mirror,i:number) => !!m.url.trim() && valid(m.url) && addresses.indexOf(addresses[i]!)===i && ((id!=='cargo' && id!=='toolshelf')||m.url.trim().startsWith('https://'))
  const validDraft = values && validProxy && values.mirrors.every(validMirror)
  function move(i:number, dest:number) {
    if (!values || dest<0 || dest>=values.mirrors.length) return
    const mirrors = [...values.mirrors]
    const [m] = mirrors.splice(i, 1)
    mirrors.splice(dest,0,m!)
    edit({...values, mirrors})
  }
  async function save() {
    if (!id || !values || saving || !validDraft || !dirty(id)) return
    setSaving(true); setSuccess(false); setError('')
    try {
      const result: Options = await Call.ByName(`${service}.SaveMirrors`, id, values.proxy.trim(), values.mirrors.map(m=>({...m,url:m.url.trim()})))
      setSaved(old => ({ ...old, [id]: result }))
      setDrafts(old => ({ ...old, [id]: undefined }))
      setSuccess(true)
    } catch (reason) { setError(String(reason)) } finally { setSaving(false) }
  }
  return <form className="prefs-network" onSubmit={e => { e.preventDefault(); void save() }}>
    <div className="prefs-row">
      <h3>{t('代理与镜像','Proxy & mirrors')}</h3>
      {id && <select aria-label={t('包管理器','Package manager')} disabled={saving} value={id} onChange={e => {
        setError(''); setSuccess(false); setId(e.target.value as Scope)
      }}>{sources.map(m => <option value={m} key={m}>{m === 'default' ? t('默认代理', 'Default proxy') : m === 'toolshelf' ? t('ToolShelf 应用更新', 'ToolShelf updates') : info(m).title}{dirty(m) ? ' •' : ''}</option>)}</select>}
    </div>
    <p>{isDefault
      ? t('未设独立代理时，ToolShelf 会向命令传入默认代理。留空沿用原网络设置。系统服务和提权命令可能忽略代理。','ToolShelf passes this proxy to commands without a custom proxy. Leave blank to keep existing settings. System services and elevated commands may ignore it.')
      : t('独立代理优先。清空代理地址并保存即可恢复继承，镜像单独生效。','A custom proxy takes priority. Clear the field and save to inherit the default. Mirrors remain independent.')}</p>
    {id && base && values ? <>
      <label>{isDefault ? t('默认代理地址','Default proxy URL') : t('代理地址','Proxy URL')}
        <input autoComplete="off" spellCheck={false} inputMode="url" disabled={!base.proxyEnabled || saving}
          value={values.proxy} aria-invalid={!validProxy} onChange={e=>edit({...values,proxy:e.target.value})}
          placeholder={isDefault?'http://127.0.0.1:7890':base.proxyEnabled?base.proxyHint:t('此管理器不支持此项设置','Unavailable for this manager')} />
        {!isDefault && base.proxyEnabled && !values.proxy.trim() && <small>{fallback ? t(`继承默认代理 · ${fallback}`, `Default proxy · ${fallback}`) : t('沿用原网络设置', 'Using existing network settings')}</small>}
        {!base.proxyEnabled && <small>{t('此来源仅接收默认代理环境变量，系统服务和提权命令可能忽略它。','This source receives default proxy environment variables only. System services and elevated commands may ignore them.')}</small>}
      </label>
      {!isDefault && (base.mirrorEnabled ? <>
        <div className="prefs-row"><b>{t('镜像优先级','Mirror priority')}</b><button type="button" disabled={saving || values.mirrors.length>=20} onClick={()=>edit({...values,mirrors:[...values.mirrors,{url:'',enabled:true}]})}>{t('添加镜像','Add mirror')}</button></div>
        <small>{base.mirrorHint} · {t('按顺序尝试已启用的镜像，最后回退到官方或原始源。','Try enabled mirrors in order, then the official or original source.')}</small>
        {id === 'toolshelf' && <p>{t('更新包镜像仅支持 HTTPS 前缀，例如 https://gh-proxy.com/。只添加你信任的镜像。','Update mirrors require an HTTPS prefix, for example https://gh-proxy.com/. Only add trusted mirrors.')}</p>}
        {values.mirrors.map((m,i)=>{
          const update = (patch: Partial<Mirror>)=>edit({...values,mirrors:values.mirrors.map((item,j)=>i===j?{...item,...patch}:item)})
          return <div key={i} className="network-mirror">
            <input type="checkbox" aria-label={t(`启用镜像 ${i+1}`,`Enable mirror ${i+1}`)} disabled={saving} checked={m.enabled} onChange={e=>update({enabled:e.target.checked})}/>
            <input type="text" aria-label={t(`镜像地址 ${i+1}`,`Mirror URL ${i+1}`)} inputMode="url" spellCheck={false} disabled={saving} value={m.url} onChange={e=>update({url:e.target.value})} title={m.url} aria-invalid={!validMirror(m,i)} placeholder="https://…"/>
            <button type="button" aria-label={t('上移','Move up')} disabled={saving || i===0} onClick={()=>move(i,i-1)}><IconArrowUp/></button>
            <button type="button" aria-label={t('下移','Move down')} disabled={saving || i===values.mirrors.length-1} onClick={()=>move(i,i+1)}><IconArrowDown/></button>
            <button type="button" aria-label={t('删除','Delete')} disabled={saving} onClick={()=>edit({...values,mirrors:values.mirrors.filter((_,j)=>i!==j)})}><IconTrash/></button>
          </div>
        })}
        <button type="button" disabled={saving} onClick={()=>edit({...values,mirrors:base.defaults})}>{t('恢复内置镜像','Restore built-in mirrors')}</button>
      </>:<p>{t('此管理器不支持自定义镜像。','Custom mirrors are unavailable for this manager.')}</p>)}
      <p>{t('仅接受 HTTP(S) 地址，不能包含用户名、密码、查询参数或片段。','Use HTTP(S) URLs without credentials, query parameters or fragments.')}</p>
      <div className="prefs-network-actions">
        <span role="status">{success ? t('已保存','Saved') : dirty(id) ? t('未保存','Unsaved') : ''}</span>
        <button type="button" disabled={saving || !values.proxy} onClick={() => edit({ ...values, proxy: '' })}>{isDefault ? t('清空默认代理','Clear default proxy') : t('恢复继承','Inherit proxy')}</button>
        <button className="primary" disabled={saving || !dirty(id) || !validDraft}>{saving ? t('保存中…','Saving…') : t('保存','Save')}</button>
      </div>
      {!validDraft && <p role="alert">{t('请检查标红的地址。','Check the highlighted URL.')}</p>}
    </> : !error && <p role="status">{t('读取中…','Loading…')}</p>}
    {error && <p role="alert">{t('操作失败','Request failed')} · {error} {!base && <button type="button" onClick={() => setRetry(n => n+1)}>{t('重试','Retry')}</button>}</p>}
  </form>
}
