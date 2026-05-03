import React, { useEffect, useRef, useState } from 'react'
import { Activity, History, Loader2, Play, Plus, Power, RefreshCw, Search, Settings, Trash2 } from 'lucide-react'
import { api } from '../api'
import { CheckItem, ConfirmDialog, Empty, Field, FullInlineLoader, Modal, Page, Picker, SelectBox } from '../components/ui'

const emptyForm = {
  name: '',
  url: '',
  expected_content: '',
  enabled: true,
  interval_seconds: 60,
  timeout_seconds: 10,
  task_id: '',
  notification_config_ids: [],
  repeat_notify_interval_minutes: 30,
  notify_on_recovery: true,
}

function normalizeHealthPage(result, page, pageSize) {
  if (Array.isArray(result)) return {items: result, total: result.length, page, page_size: pageSize}
  return {
    items: Array.isArray(result?.items) ? result.items : [],
    total: Number(result?.total || 0),
    page: Number(result?.page || page),
    page_size: Number(result?.page_size || pageSize),
  }
}

export function HealthChecks() {
  const [rows, setRows] = useState([])
  const [tasks, setTasks] = useState([])
  const [notifications, setNotifications] = useState([])
  const [q, setQ] = useState('')
  const [enabledFilter, setEnabledFilter] = useState('')
  const [page, setPage] = useState(1)
  const [pageSize] = useState(10)
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [editor, setEditor] = useState(null)
  const [deleting, setDeleting] = useState(null)
  const [history, setHistory] = useState(null)
  const [runningId, setRunningId] = useState(null)
  const [menuRow, setMenuRow] = useState(null)
  const [menuPos, setMenuPos] = useState({left: 0, top: 0})
  const menuRef = useRef(null)

  async function load(targetPage = page) {
    setLoading(true); setError('')
    try {
      const params = new URLSearchParams({page:String(targetPage), page_size:String(pageSize)})
      if (q.trim()) params.set('q', q.trim())
      if (enabledFilter) params.set('enabled', enabledFilter)
      const [checks, taskPage, noticeRows] = await Promise.all([
        api(`/health-checks?${params}`),
        api('/tasks?page=1&page_size=200'),
        api('/notification-configs'),
      ])
      const normalized = normalizeHealthPage(checks, targetPage, pageSize)
      setRows(normalized.items)
      setTotal(normalized.total)
      setPage(normalized.page)
      setTasks(taskPage.items || [])
      setNotifications(noticeRows)
    } catch (e) {
      setError(e.message || String(e))
    } finally {
      setLoading(false)
    }
  }
  useEffect(() => { load(page) }, [])
  useEffect(() => {
    if (!menuRow) return
    function closeMenu(e) {
      if (!e?.target || !(e.target instanceof Node) || !menuRef.current?.contains(e.target)) setMenuRow(null)
    }
    document.addEventListener('pointerdown', closeMenu)
    window.addEventListener('resize', closeMenu)
    window.addEventListener('scroll', closeMenu, true)
    return () => {
      document.removeEventListener('pointerdown', closeMenu)
      window.removeEventListener('resize', closeMenu)
      window.removeEventListener('scroll', closeMenu, true)
    }
  }, [menuRow])

  function openEdit(row) {
    setEditor({
      ...emptyForm,
      ...row,
      task_id: row.task_id || '',
      repeat_notify_interval_minutes: secondsToMinutes(row.repeat_notify_interval_seconds),
      notification_config_ids: row.notification_configs?.map(n => n.id) || [],
    })
  }
  async function runNow(row) {
    setMenuRow(null)
    setRunningId(row.id); setError('')
    try {
      const next = await api(`/health-checks/${row.id}/run`, {method:'POST'})
      setRows(items => items.map(item => item.id === row.id ? next : item))
    } catch (e) {
      setError(e.message || String(e))
    } finally {
      setRunningId(null)
    }
  }
  async function showHistory(row) {
    setMenuRow(null)
    setError('')
    try {
      const records = await api(`/health-checks/${row.id}/records?limit=100`)
      setHistory({row, records})
    } catch (e) {
      setError(e.message || String(e))
    }
  }
  async function remove(row) {
    await api(`/health-checks/${row.id}`, {method:'DELETE'})
    setDeleting(null)
    load()
  }
  async function toggleEnabled(row) {
    setError('')
    const payload = {
      name: row.name,
      url: row.url,
      expected_content: row.expected_content || '',
      enabled: !row.enabled,
      interval_seconds: row.interval_seconds,
      timeout_seconds: row.timeout_seconds,
      task_id: row.task_id || null,
      notification_config_ids: row.notification_configs?.map(n => n.id) || [],
      repeat_notify_interval_seconds: secondsToMinutes(row.repeat_notify_interval_seconds) * 60,
      notify_on_recovery: row.notify_on_recovery,
    }
    try {
      const next = await api(`/health-checks/${row.id}`, {method:'PUT', body:JSON.stringify(payload)})
      setRows(items => items.map(item => item.id === row.id ? next : item))
    } catch (e) {
      setError(e.message || String(e))
    }
  }
  function search() {
    load(1)
  }
  function openMenu(e, row) {
    e.stopPropagation()
    if (menuRow?.id === row.id) { setMenuRow(null); return }
    const rect = e.currentTarget.getBoundingClientRect()
    const menuWidth = 142
    const menuHeight = 166
    const left = Math.max(10, Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 10))
    const below = rect.bottom + 6
    const top = below + menuHeight > window.innerHeight ? Math.max(10, rect.top - menuHeight - 6) : below
    setMenuPos({left, top})
    setMenuRow(row)
  }
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  return <Page title="健康检查" desc="定时检查 HTTP 服务状态，异常与恢复时发送钉钉通知。" actions={<button onClick={()=>setEditor({...emptyForm})}><Plus size={15}/>新增检查</button>}>
    <div className="card"><div className="card-body">
      <div className="health-filters"><div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} onKeyDown={e=>{if(e.key==='Enter') search()}} placeholder="搜索名称、URL、匹配内容..."/><button className="secondary" onClick={search}><RefreshCw size={15}/>查询</button></div><div className="field health-filter-status"><label>启用状态</label><SelectBox value={enabledFilter} placeholder="全部状态" onChange={v=>setEnabledFilter(v)} items={[{value:'1', label:'启用'}, {value:'0', label:'停用'}]}/></div></div>
      {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
      {loading ? <FullInlineLoader/> : rows.length ? <><div className="table-wrap"><table><thead><tr><th>名称</th><th>检查地址</th><th>状态</th><th>频率</th><th>超时</th><th>最近检查</th><th>关联任务</th><th>通知</th><th>操作</th></tr></thead><tbody>{rows.map(row=><tr key={row.id}>
        <td><strong>{row.name}</strong><div className="muted small">{row.enabled ? '启用中' : '已停用'}</div></td>
        <td><div className="health-url">{row.url}</div>{row.expected_content && <div className="muted small">内容匹配：{row.expected_content}</div>}{row.last_error && <div className="small danger-text">{row.last_error}</div>}</td>
        <td><StatusBadge status={row.status} enabled={row.enabled}/>{row.last_http_code ? <div className="muted small">HTTP {row.last_http_code} · {row.last_latency_ms || 0}ms</div> : null}</td>
        <td>{formatSeconds(row.interval_seconds)}</td>
        <td>{row.timeout_seconds || 10} 秒</td>
        <td>{row.last_checked_at || '-'}</td>
        <td>{row.task?.name || <span className="muted small">未关联</span>}</td>
        <td>{row.notification_configs?.length ? row.notification_configs.map(n=><span className="pill" key={n.id}>{n.name}</span>) : <span className="muted small">未选择</span>}</td>
        <td><div className="actions"><button className={row.enabled ? 'secondary' : 'success'} onClick={()=>toggleEnabled(row)}><Power size={15}/>{row.enabled ? '停用' : '启用'}</button><button className="icon-btn ghost" title="健康检查设置" onPointerDown={e=>e.stopPropagation()} onClick={e=>openMenu(e, row)}><Settings size={15}/></button></div></td>
      </tr>)}</tbody></table></div><div className="pagination"><span className="muted small">共 {total} 条，第 {page} / {totalPages} 页</span><div className="actions"><button className="secondary" disabled={page<=1} onClick={()=>load(page-1)}>上一页</button><button className="secondary" disabled={page>=totalPages} onClick={()=>load(page+1)}>下一页</button></div></div></> : <Empty text="暂无健康检查，点击右上角新增。"/>}
    </div></div>
    {menuRow && <div ref={menuRef} className="floating-task-menu" style={{left: menuPos.left, top: menuPos.top}} onPointerDown={e=>e.stopPropagation()}>
      <button className="ghost" disabled={runningId===menuRow.id} onClick={()=>runNow(menuRow)}>{runningId===menuRow.id ? <Loader2 size={15}/> : <Play size={15}/>}立即检查</button>
      <button className="ghost" onClick={()=>showHistory(menuRow)}><History size={15}/>检查历史</button>
      <button className="ghost" onClick={()=>{setMenuRow(null); openEdit(menuRow)}}><Settings size={15}/>配置</button>
      <button className="ghost danger-text" onClick={()=>{setMenuRow(null); setDeleting(menuRow)}}><Trash2 size={15}/>删除</button>
    </div>}
    {editor && <HealthCheckModal form={editor} setForm={setEditor} tasks={tasks} notifications={notifications} onClose={()=>setEditor(null)} onSaved={()=>{setEditor(null); load()}}/>}
    {history && <HealthHistoryModal data={history} onClose={()=>setHistory(null)}/>}
    {deleting && <ConfirmDialog title="删除健康检查" message={`确认删除健康检查「${deleting.name}」？`} detail="删除后会同时清理该检查的历史记录和通知关联。" confirmText="删除检查" onCancel={()=>setDeleting(null)} onConfirm={()=>remove(deleting)}/>}
  </Page>
}

function HealthCheckModal({ form, setForm, tasks, notifications, onClose, onSaved }) {
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const editing = Boolean(form.id)
  function set(key, value) { setForm({...form, [key]: value}) }
  async function save() {
    if (!form.name.trim()) { setError('请填写名称'); return }
    if (!form.url.trim()) { setError('请填写检查地址 URL'); return }
    setSaving(true); setError('')
    try {
      const payload = {
        ...form,
        name: form.name.trim(),
        url: form.url.trim(),
        task_id: form.task_id ? Number(form.task_id) : null,
        interval_seconds: Number(form.interval_seconds || 60),
        timeout_seconds: Number(form.timeout_seconds || 10),
        repeat_notify_interval_seconds: Number(form.repeat_notify_interval_minutes || 30) * 60,
      }
      await api(editing ? `/health-checks/${form.id}` : '/health-checks', {method: editing ? 'PUT' : 'POST', body: JSON.stringify(payload)})
      onSaved()
    } catch (e) {
      setError(e.message || String(e))
    } finally {
      setSaving(false)
    }
  }
  return <Modal title={editing ? `编辑健康检查：${form.name}` : '新增健康检查'} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={save}>{saving ? '保存中...' : '保存检查'}</button></>}>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <div className="grid two">
      <div>
        <Field label="名称"><input value={form.name} onChange={e=>set('name', e.target.value)} placeholder="如：生产 API 健康检查"/></Field>
        <Field label="检查地址 URL"><input value={form.url} onChange={e=>set('url', e.target.value)} placeholder="https://example.com/health"/></Field>
        <Field label="检查返回内容正常匹配"><textarea className="compact-textarea" value={form.expected_content || ''} onChange={e=>set('expected_content', e.target.value)} placeholder="非必填；为空时只检查 HTTP 2xx"/></Field>
        <div className="form-row">
          <Field label="检查频率（秒）"><input type="number" min="10" max="86400" value={form.interval_seconds} onChange={e=>set('interval_seconds', e.target.value)}/></Field>
          <Field label="请求超时（秒）"><input type="number" min="1" max="300" value={form.timeout_seconds} onChange={e=>set('timeout_seconds', e.target.value)}/></Field>
        </div>
        <div className="form-row">
          <div className="field"><label>关联任务</label><SelectBox value={form.task_id || ''} placeholder="不关联任务" onChange={v=>set('task_id', v)} items={tasks.map(t=>({value:t.id, label:`${t.id} - ${t.name}`}))}/></div>
          <Field label="异常重复通知间隔（分钟）"><input type="number" min="1" max="1440" value={form.repeat_notify_interval_minutes} onChange={e=>set('repeat_notify_interval_minutes', e.target.value)}/></Field>
        </div>
        <div className="health-rule-box">
          <div><Activity size={16}/><strong>异常与恢复判定</strong></div>
          <p>首次检查发现异常后，系统会等待 10 秒再复检一次；复检仍失败才切换为异常并通知。异常恢复同样需要 10 秒后复检确认。</p>
        </div>
        <div className="actions">
          <CheckItem checked={Boolean(form.enabled)} onCheckedChange={v=>set('enabled', Boolean(v))}>启用检查</CheckItem>
          <CheckItem checked={Boolean(form.notify_on_recovery)} onCheckedChange={v=>set('notify_on_recovery', Boolean(v))}>恢复正常时通知</CheckItem>
        </div>
      </div>
      <div className="choice-panel">
        <Picker title="钉钉通知配置" items={notifications} selected={form.notification_config_ids || []} onChange={ids=>set('notification_config_ids', ids)}/>
        {notifications.length === 0 && <div className="muted small">暂无通知配置，可先到通知管理中新增钉钉机器人。</div>}
      </div>
    </div>
  </Modal>
}

function HealthHistoryModal({ data, onClose }) {
  return <Modal title={`检查历史：${data.row.name}`} onClose={onClose} footer={<button className="secondary" onClick={onClose}>关闭</button>}>
    {data.records.length ? <div className="table-wrap"><table><thead><tr><th>时间</th><th>结果</th><th>HTTP Code</th><th>耗时</th><th>内容匹配</th><th>错误</th></tr></thead><tbody>{data.records.map(row=><tr key={row.id}><td>{row.checked_at}</td><td><StatusBadge status={row.status} enabled/></td><td>{row.http_code || '-'}</td><td>{row.latency_ms || 0}ms</td><td>{row.matched ? '是' : '否'}</td><td>{row.error_message || '-'}</td></tr>)}</tbody></table></div> : <Empty text="暂无检查历史。"/>}
  </Modal>
}

function StatusBadge({ status, enabled }) {
  if (!enabled) return <span className="badge">已停用</span>
  if (status === 'normal') return <span className="badge success">正常</span>
  if (status === 'abnormal') return <span className="badge danger">异常</span>
  return <span className="badge warning">未检查</span>
}

function formatSeconds(value) {
  const n = Number(value || 0)
  if (n >= 3600 && n % 3600 === 0) return `${n / 3600} 小时`
  if (n >= 60 && n % 60 === 0) return `${n / 60} 分钟`
  return `${n} 秒`
}

function secondsToMinutes(value) {
  return Math.max(1, Math.round(Number(value || 1800) / 60))
}
