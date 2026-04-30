import React, { useEffect, useState } from 'react'
import { ClipboardList, Loader2, PlayCircle, TimerReset } from 'lucide-react'
import { api } from '../api'
import { Empty, FullInlineLoader, Page, Stats } from '../components/ui'

export function Overview() {
  const [data, setData] = useState(null)
  const [error, setError] = useState('')
  async function load() {
    setError('')
    try { setData(await api('/system/overview')) }
    catch (e) { setError(e.message || String(e)) }
  }
  useEffect(() => {
    load()
    const timer = setInterval(load, 5000)
    return () => clearInterval(timer)
  }, [])
  const queue = data?.queue || {}
  return <Page title="系统概览" desc="查看任务规模、并发执行状态和当前排队情况。">
    {error && <div className="error">{error}</div>}
    {!data ? <FullInlineLoader/> : <>
      <Stats cards={[
        ['任务总数', data.tasks?.total || 0, ClipboardList],
        ['执行中', queue.running || 0, PlayCircle],
        ['排队中', queue.queued || 0, TimerReset],
      ]}/>
      <div className="card"><div className="card-body">
        <div className="toolbar">
          <div><strong>执行队列</strong><div className="muted small">并发上限 {queue.max_concurrent_executions || 0}，可用槽位 {queue.available_slots || 0}</div></div>
          <button className="secondary" onClick={load}><Loader2 size={15}/>刷新</button>
        </div>
        {queue.items?.length ? <div className="table-wrap"><table><thead><tr><th>执行 ID</th><th>任务</th><th>状态</th></tr></thead><tbody>{queue.items.map(item=><tr key={item.id}><td>{item.id}</td><td>{item.task_name}</td><td><span className="badge warning">{item.status}</span></td></tr>)}</tbody></table></div> : <Empty text="暂无排队任务。"/>}
      </div></div>
    </>}
  </Page>
}
