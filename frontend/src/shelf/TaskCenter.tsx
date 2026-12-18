import { useEffect, useRef, useState } from 'react'
import { IconAlertTriangle, IconBan, IconCircleCheck, IconClock, IconListCheck, IconLoader2, IconX } from '@tabler/icons-react'
import { cancelTask, tasks, type Task } from './api'
import { useSettings } from './i18n'
import { info } from './marks'
import './tasks.css'

const pending = (item: Task) => item.status === 'running' || item.status === 'queued' || item.status === 'stopping'

function Controls({item}: {item: Task}) {
  const { t } = useSettings()
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState('')
  const { status, progress } = item
  const value = Number.isFinite(progress) && progress >= 0 && progress <= 100 ? progress : undefined
  const queued = status === 'queued'
  const stopping = status === 'stopping'
  const request = async () => {
    if (busy || (status !== 'queued' && status !== 'running')) return
    setBusy(true); setFailure('')
    try { await cancelTask(item.id, status) }
    catch (reason) { setFailure(String(reason)); setBusy(false); setConfirm(false) }
    finally { window.dispatchEvent(new Event('toolshelf:tasks')) }
  }
  return <div className="ts-task-control">
    <div className="ts-task-line">
      {queued ? <small>{t('尚未开始', 'Not started')}</small> : <>
        <progress max={100} value={value} aria-label={t(`任务 ${item.id} 的进度`, `Task ${item.id} progress`)} />
        {value !== undefined && <small>{value}%</small>}
      </>}
      {!stopping && !confirm && <button type="button" disabled={busy} onClick={() => queued ? void request() : setConfirm(true)}>
        {queued ? t('撤回', 'Withdraw') : t('终止', 'Stop')}
      </button>}
    </div>
    {confirm && !stopping && <div className="ts-task-confirm">
      <p>{t('终止不会撤销已完成的更改，可能留下不完整的文件。', 'Stopping does not undo changes and may leave incomplete files.')}</p>
      <button type="button" disabled={busy} onClick={() => setConfirm(false)}>{t('继续执行', 'Keep running')}</button>
      <button type="button" disabled={busy} className="destructive" onClick={request}>{t('确认终止', 'Confirm stop')}</button>
    </div>}
    {failure && <p role="alert">{failure}</p>}
  </div>
}

export default function TaskCenter() {
  const { t } = useSettings()
  const [items, setItems] = useState<Task[]>([])
  const [open, setOpen] = useState(false)
  const [lastSeen, setLastSeen] = useState(0)
  const [error, setError] = useState('')
  const panel = useRef<HTMLDivElement>(null)
  const toggle = useRef<HTMLButtonElement>(null)
  const opened = useRef(false)
  const active = items.filter(pending).length
  const failed = items.some(item => item.status === 'error' && item.id > lastSeen)
  const title = t('任务中心', 'Task center')
  const status = {
    queued: t('排队中', 'Queued'), running: t('执行中', 'Running'),
    stopping: t('终止中', 'Stopping'), cancelled: t('已取消', 'Cancelled'),
    done: t('已完成', 'Completed'), error: t('失败', 'Failed'),
  }
  const verbs = {
    relocate: t('迁移存储', 'Move storage'),
    takeover: t('迁移至 mise', 'Move to mise'),
    share: t('提取为全局工具', 'Share globally'),
    install: t('安装', 'Install'), use: t('设为全局', 'Set global'),
    update: t('更新', 'Update'), remove: t('移除', 'Remove'),
    download: t('下载', 'Download'), clean: t('清理', 'Clean up'),
  }

  useEffect(() => {
    let disposed = false
    let fetching = false
    let again = false
    let timer = 0
    let previous: Map<number, Task['status']> | undefined
    const submitted = new Set<number>()
    // Serialize reads. A task can finish before the very first poll sees it.
    const poll = async () => {
      if (disposed) return
      clearTimeout(timer)
      if (fetching) { again = true; return }
      fetching = true
      let delay = 0
      try {
        const rows = await tasks()
        if (disposed) return
        const finished = rows.filter(item => !pending(item) &&
          (submitted.has(item.id) || previous && previous.get(item.id) !== item.status))
        for (const item of rows) submitted.delete(item.id)
        previous = new Map(rows.map(item => [item.id, item.status]))
        setItems([...rows.filter(pending), ...rows.filter(item => !pending(item)).reverse()])
        setError('')
        if (finished.length) window.dispatchEvent(new CustomEvent('toolshelf:finished', {detail: finished}))
        if (rows.some(pending)) delay = rows.some(item => pending(item) && item.action === 'share') ? 200 : opened.current ? 450 : 1000
      } catch (reason) {
        if (!disposed) setError(String(reason))
        delay = 5000
      } finally {
        fetching = false
        if (!disposed && (again || delay)) timer = window.setTimeout(poll, again ? 0 : delay)
        again = false
      }
    }
    const wake = (event: Event) => {
      if (event instanceof CustomEvent && typeof event.detail === 'number') submitted.add(event.detail)
      void poll()
    }
    window.addEventListener('toolshelf:queued', wake)
    window.addEventListener('toolshelf:tasks', wake)
    const showTasks = () => setOpen(true)
    window.addEventListener('toolshelf:show-tasks', showTasks)
    void poll()
    return () => {
      disposed = true
      clearTimeout(timer)
      window.removeEventListener('toolshelf:queued', wake)
      window.removeEventListener('toolshelf:tasks', wake)
      window.removeEventListener('toolshelf:show-tasks', showTasks)
    }
  }, [])
  useEffect(() => {
    opened.current = open
    if (!open) return
    window.dispatchEvent(new Event('toolshelf:tasks'))
    function outside(e: PointerEvent) {
      if (!panel.current?.contains(e.target as Node)) setOpen(false)
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { setOpen(false); toggle.current?.focus() }
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])
  useEffect(() => {
    if (open) setLastSeen(items.find(item => item.status === 'error')?.id ?? 0)
  }, [open, items])
  return <div className="ts-tasks" ref={panel}>
    <button ref={toggle} type="button" className="ts-icon" aria-label={title} title={title} aria-expanded={open}
      aria-controls={open ? 'ts-task-list' : undefined} onClick={() => setOpen(v => !v)}>
      {active ? <IconLoader2 className="ts-spin" /> : <IconListCheck />}
      {(active > 0 || failed || error) && <span className={failed || error ? 'is-failed' : ''}>{active || '!'}</span>}
    </button>
    {open && <div role="region" aria-label={title} id="ts-task-list">
      <header><strong>{title}</strong><span role="status">{active ? t(`${active} 项待完成`, `${active} pending`) : t('空闲', 'Idle')}</span>
        <button className="ts-icon" aria-label={t('关闭', 'Close')} onClick={() => { setOpen(false); toggle.current?.focus() }}><IconX /></button></header>
      {error && <p role="alert">{t('读取任务失败', 'Unable to load tasks')} · {error}</p>}
      {active > 0 && <p>{t('关闭窗口后，应用会等待所有任务完成再退出。','If you close the window, the app will wait for all tasks to finish before quitting.')}</p>}
      {!items.length && !error && <p>{t('暂无后台任务', 'No background tasks')}</p>}
      {items.map(item => <div key={item.id}>
        <details>
        <summary data-state={item.status}>
          {item.status === 'running' || item.status === 'stopping' ? <IconLoader2 className="ts-spin" /> : item.status === 'queued' ? <IconClock /> : item.status === 'done' ? <IconCircleCheck /> : item.status === 'cancelled' ? <IconBan /> : <IconAlertTriangle />}
          <div className="ts-grow"><strong>{verbs[item.action]} {item.name}</strong>
            <small>#{item.id} · {item.manager === 'toolshelf' ? t('应用更新','App updates') : info(item.manager)?.title ?? item.manager} {item.version}</small></div>
          <span>{status[item.status]}</span>
        </summary>
        <pre tabIndex={0}>{item.output || (pending(item) ? t('正在等待输出…', 'Waiting for output…') : t('没有命令输出', 'No output'))}</pre>
        </details>
        {pending(item) && <Controls item={item} key={item.status} />}
      </div>)}
    </div>}
  </div>
}
