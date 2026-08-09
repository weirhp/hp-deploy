import React, { useEffect, useRef, useState } from 'react'
import { Boxes, ClipboardList, Copy, FileText, Folder, FolderOpen, History, Loader2, Minimize2, Play, Plus, RefreshCw, Search, Server, Settings, Trash2, X } from 'lucide-react'
import { API_BASE, api, getToken, wsUrl } from '../api'
import { useAsync } from '../hooks/useAsync'
import { ConfirmDialog, Empty, Field, Modal, Page, Picker, SelectBox, Tabs, FullInlineLoader } from '../components/ui'
import { isTouchNavigation } from '../utils/responsive'

const emptyTask = { name:'', description:'', script:'#!/usr/bin/env bash\nset -e\n', work_dir:'', timeout_sec:600, history_keep_count:200, host_ids:[], task_group_ids:[], notification_config_ids:[], params:[], log_paths:[] }
const dynamicParamPresets = [
  ['{{now}}', '当前时间（2026-04-30 21:30:00）'],
  ['{{date}}', '当前日期（2026-04-30）'],
  ['{{time}}', '当前时间（21:30:00）'],
  ['{{timestamp}}', 'Unix 秒级时间戳'],
  ['{{timestamp_ms}}', 'Unix 毫秒时间戳'],
  ['{{uuid}}', '随机 UUID'],
  ['{{user}}', '当前登录用户'],
  ['{{task_id}}', '任务 ID'],
  ['{{execution_id}}', '执行 ID'],
]

export function Tasks({ user, onOpenTaskLogs, onOpenTaskHistory }) {
  const admin = user.role === 'admin'
  const [rows, setRows] = useState([]), [hosts, setHosts] = useState([]), [groups, setGroups] = useState([]), [notifications, setNotifications] = useState([])
  const [q, setQ] = useState(''), [editor, setEditor] = useState(null), [runner, setRunner] = useState(null)
  const [deleting, setDeleting] = useState(null)
  const [descTask, setDescTask] = useState(null)
  const [page, setPage] = useState(1), [total, setTotal] = useState(0), [groupId, setGroupId] = useState('')
  const pageSize = 10
  const { loading, error, run, setError } = useAsync(async () => {
    const params = new URLSearchParams({page:String(page), page_size:String(pageSize)})
    if (q.trim()) params.set('q', q.trim())
    if (groupId) params.set('group_id', groupId)
    const result = await api(`/tasks?${params}`)
    const normalized = normalizeTaskPage(result, page, pageSize)
    setRows(normalized.items)
    setTotal(normalized.total)
  })
  async function loadMeta() { if (admin) { setHosts(await api('/hosts')); setGroups(await api('/task-groups')); setNotifications(await api('/notification-configs')) } }
  useEffect(() => {
    run()
    loadMeta()
  }, [page, groupId])
  const pages = Math.max(1, Math.ceil(total / pageSize))
  function search() {
    if (page !== 1) setPage(1)
    else run()
  }
  async function deleteTask(task) {
    setError('')
    try {
      await api(`/tasks/${task.id}`, {method:'DELETE'})
      setDeleting(null)
      if (rows.length === 1 && page > 1) setPage(page - 1)
      else await run()
    } catch(e) {
      setError(e.message || String(e))
    }
  }
  return <Page title="任务中心" desc="查看、执行和维护部署任务。普通用户只能查看与执行授权任务。" actions={admin && <button onClick={() => setEditor({...emptyTask})}><Plus size={16}/>新增任务</button>}>
    <div className="card"><div className="card-body"><div className="task-filters"><div className="searchbar"><Search size={18} className="muted"/><input placeholder="搜索任务名称或描述..." value={q} onChange={e=>setQ(e.target.value)} onKeyDown={e=>{if(e.key==='Enter') search()}}/><button className="secondary" onClick={search}><Search size={16}/>搜索</button></div>{admin && <div className="group-filter"><SelectBox value={groupId} onChange={v=>{setGroupId(v); setPage(1)}} placeholder="全部分组" items={[{value:'', label:'全部分组'}, ...groups.map(g=>({value:g.id, label:g.name}))]}/></div>}<button className="secondary" onClick={run}><RefreshCw size={16}/>刷新</button></div>{error && <div className="error">{error}</div>}{loading ? <FullInlineLoader/> : rows.length ? <><TaskTable rows={rows} admin={admin} onShowDescription={setDescTask} onRun={setRunner} onEdit={setEditor} onLogs={onOpenTaskLogs} onHistory={onOpenTaskHistory} onCopy={t=>setEditor(copyTaskDraft(t))} onDelete={setDeleting}/><div className="pagination"><span className="muted small">共 {total} 条，第 {page} / {pages} 页</span><div className="actions"><button className="secondary" disabled={page<=1} onClick={()=>setPage(page-1)}>上一页</button><button className="secondary" disabled={page>=pages} onClick={()=>setPage(page+1)}>下一页</button></div></div></> : <Empty text="暂无任务，点击右上角新增任务。"/>}</div></div>
    {editor && <TaskEditor task={editor} admin={admin} hosts={hosts} groups={groups} notifications={notifications} tasks={rows} onClose={() => { setEditor(null); run() }}/>} {runner && <RunModal task={runner} onClose={() => { setRunner(null); run() }}/>}
    {deleting && <ConfirmDialog title="删除任务" message={`确认删除任务「${deleting.name}」？`} detail="删除后将无法再执行该任务，相关配置、日志目录绑定和执行历史也会被移除。" confirmText="删除任务" onCancel={()=>setDeleting(null)} onConfirm={()=>deleteTask(deleting)}/>}
    {descTask && <TaskDescriptionModal task={descTask} onClose={()=>setDescTask(null)}/>}
  </Page>
}

function normalizeTaskPage(result, page, pageSize) {
  if (Array.isArray(result)) return {items: result, total: result.length, page, page_size: pageSize}
  return {items: Array.isArray(result?.items) ? result.items : [], total: Number(result?.total || 0), page: Number(result?.page || page), page_size: Number(result?.page_size || pageSize)}
}

function copyTaskDraft(task) {
  return {...task, id: undefined, name: `${task.name} - Copy`, host_ids: task.hosts?.map(h=>h.id) || [], task_group_ids: task.task_groups?.map(g=>g.id) || [], notification_config_ids: task.notification_configs?.map(n=>n.id) || [], log_paths: (task.log_paths || []).map(({id, ...x}) => x), params: (task.params || []).map(({id, ...x}) => ({...x, options:x.options || [], options_text:(x.options || []).join('\n')}))}
}

function TaskTable({ rows, admin, onShowDescription, onRun, onEdit, onLogs, onHistory, onCopy, onDelete }) {
  const [menuTask, setMenuTask] = useState(null)
  const [menuPos, setMenuPos] = useState({left: 0, top: 0})
  const menuRef = useRef(null)
  useEffect(() => {
    if (!menuTask) return
    function closeMenu(e) {
      if (!e?.target || !(e.target instanceof Node) || !menuRef.current?.contains(e.target)) setMenuTask(null)
    }
    document.addEventListener('pointerdown', closeMenu)
    window.addEventListener('resize', closeMenu)
    window.addEventListener('scroll', closeMenu, true)
    return () => {
      document.removeEventListener('pointerdown', closeMenu)
      window.removeEventListener('resize', closeMenu)
      window.removeEventListener('scroll', closeMenu, true)
    }
  }, [menuTask])
  function openTaskMenu(e, task) {
    e.stopPropagation()
    if (menuTask?.id === task.id) { setMenuTask(null); return }
    const rect = e.currentTarget.getBoundingClientRect()
    const menuWidth = 132
    const menuHeight = 126
    const left = Math.max(10, Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 10))
    const below = rect.bottom + 6
    const top = below + menuHeight > window.innerHeight ? Math.max(10, rect.top - menuHeight - 6) : below
    setMenuPos({left, top})
    setMenuTask(task)
  }
  return <>
    <div className="table-wrap"><table><thead><tr><th>任务</th><th>分组</th><th>目标主机</th><th>最后执行时间</th><th className="execution-cell">最后执行</th><th>参数</th><th>操作</th></tr></thead><tbody>{rows.map(t => <tr key={t.id}>
      <td><strong>{t.name}</strong><TaskDescriptionSummary task={t} onShow={onShowDescription}/></td>
      <td>{t.task_groups?.map(g => <span className="pill" key={g.id}>{g.name}</span>)}</td>
      <td>{t.hosts?.map(h => <span className="pill" key={h.id}>{h.name}</span>)}</td>
      <td>{t.last_execution ? <span className="small">{formatExecutionTime(t.last_execution)}</span> : <span className="muted small">暂无</span>}</td>
      <td className="execution-cell">{t.last_execution ? <><div className="muted small">#{t.last_execution.id}</div><span className={`badge ${t.last_execution.status==='success'?'success':t.last_execution.status==='failed'?'danger':'warning'}`}>{t.last_execution.status}</span></> : <span className="muted small">暂无</span>}</td>
      <td><span className="badge">{t.params?.length || 0} 个</span></td>
      <td><div className="actions">{t.active_execution ? <><button className="secondary" disabled><Loader2 size={15}/>{t.active_execution.status === 'queued' ? '排队中' : '执行中'}</button><button className="success" onClick={() => onHistory(t, t.active_execution.id)}><History size={15}/>控制台</button></> : <button className="success" onClick={() => onRun(t)}><Play size={15}/>执行</button>}<button className="secondary" onClick={() => onHistory(t)}><History size={15}/>执行历史</button><button className="ghost" onClick={() => onLogs(t)}>日志</button>{admin && <button className="icon-btn ghost" title="任务设置" onPointerDown={e=>e.stopPropagation()} onClick={e=>openTaskMenu(e, t)}><Settings size={15}/></button>}{!admin && <button className="ghost" onClick={() => onEdit(t)}><Settings size={15}/>查看</button>}</div></td>
    </tr>)}</tbody></table></div>
    {menuTask && <div ref={menuRef} className="floating-task-menu" style={{left: menuPos.left, top: menuPos.top}} onPointerDown={e=>e.stopPropagation()}>
      <button className="ghost" onClick={()=>{setMenuTask(null); onEdit(menuTask)}}><Settings size={15}/>配置</button>
      <button className="ghost" onClick={()=>{setMenuTask(null); onCopy(menuTask)}}><Copy size={15}/>复制</button>
      <button className="ghost danger-text" onClick={()=>{setMenuTask(null); onDelete(menuTask)}}><Trash2 size={15}/>删除</button>
    </div>}
  </>
}

function TaskDescriptionSummary({ task, onShow }) {
  const desc = task.description || ''
  if (!desc.trim()) return <div className="muted small">无描述</div>
  return <button className="task-desc-summary" title="查看完整描述" onClick={()=>onShow(task)}>{truncateText(desc, 20)}</button>
}

function TaskDescriptionModal({ task, onClose }) {
  return <Modal title={`任务描述 - ${task.name}`} onClose={onClose} footer={<button onClick={onClose}>关闭</button>} small>
    <div className="task-desc-full">{task.description || '无描述'}</div>
  </Modal>
}

function truncateText(text, max) {
  const chars = Array.from(text || '')
  return chars.length > max ? `${chars.slice(0, max).join('')}...` : text
}

function formatExecutionTime(execution) {
  const value = execution.finished_at || execution.started_at
  if (!value) return ''
  if (typeof value === 'string') return value.slice(0, 16)
  return String(value)
}

function TaskEditor({ task, admin, hosts, groups, notifications, tasks, onClose }) {
  const [tab, setTab] = useState('base')
  const [form, setForm] = useState(() => ({...emptyTask, ...task, host_ids: task.hosts?.map(h=>h.id) || task.host_ids || [], task_group_ids: task.task_groups?.map(g=>g.id) || task.task_group_ids || [], notification_config_ids: task.notification_configs?.map(n=>n.id) || task.notification_config_ids || [], log_paths: task.log_paths || [], params: (task.params || []).map(p => ({...p, options:p.options || [], options_text:(p.options || []).join('\n')})) }))
  const { loading, error, run, setError } = useAsync(async () => {
    if (!admin) return onClose()
    if (!form.name.trim()) { setError('请填写任务名称'); return }
    if (!form.host_ids.length) { setError('请选择目标主机'); return }
    if (!form.task_group_ids.length) { setError('请选择任务分组'); return }
    if ((form.log_paths || []).some(lp => !lp.host_id && !form.host_ids[0])) { setError('日志目录必须绑定主机，请先选择目标主机'); return }
    await api(form.id ? `/tasks/${form.id}` : '/tasks', { method: form.id ? 'PUT' : 'POST', body: JSON.stringify(taskPayload(form)) })
    onClose()
  })
  const set = (k,v) => setForm({...form, [k]: v})
  function setTargetHost(value) {
    const hostId = value ? +value : null
    setForm(f => ({
      ...f,
      host_ids: hostId ? [hostId] : [],
      log_paths: (f.log_paths || []).map(lp => ({...lp, host_id: hostId})),
    }))
  }
  return <Modal title={form.id ? `任务配置：${form.name}` : '新增部署任务'} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button>{admin && <button disabled={loading} onClick={run}>{loading ? <Loader2 size={15}/> : null}保存任务</button>}</>}>
    <Tabs value={tab} onChange={setTab} items={[['base','基础信息'], ['target','主机与分组'], ['params','执行参数'], ['logs','日志目录'], ['notify','结果通知']]}/>{error && <div className="error">{error}</div>}
    {tab === 'base' && <div className="grid two"><div><Field label="任务名称（全局唯一）"><input disabled={!admin} value={form.name} onChange={e=>set('name', e.target.value)} placeholder="如：发布订单服务"/></Field><Field label="任务描述"><textarea disabled={!admin} value={form.description || ''} onChange={e=>set('description', e.target.value)} placeholder="说明用途、风险、回滚方式等"/></Field><div className="form-row"><Field label="工作目录"><input disabled={!admin} value={form.work_dir || ''} onChange={e=>set('work_dir', e.target.value)} placeholder="$HOME"/></Field><Field label="超时秒数"><input disabled={!admin} type="number" value={form.timeout_sec} onChange={e=>set('timeout_sec', +e.target.value)}/></Field></div><Field label="保留历史记录数量"><input disabled={!admin} type="number" min="0" value={form.history_keep_count ?? 200} onChange={e=>set('history_keep_count', +e.target.value)}/></Field></div><Field label="执行脚本"><textarea style={{minHeight:330, fontFamily:'ui-monospace, Consolas, monospace'}} disabled={!admin} value={form.script} onChange={e=>set('script', e.target.value)}/></Field></div>}
    {tab === 'target' && <div className="grid two"><div><h3 className="card-title">目标主机</h3><div className="muted small" style={{marginBottom:10}}>每个任务选择一个默认执行目标。</div><SelectBox disabled={!admin} value={form.host_ids[0] || ''} onChange={setTargetHost} placeholder="请选择目标主机" items={hosts.map(h=>({value:h.id, label:`${h.name} (${h.username}@${h.address})`}))}/></div><div className="choice-panel"><Picker title="任务分组" items={groups} selected={form.task_group_ids} disabled={!admin} onChange={ids=>set('task_group_ids', ids)}/></div></div>}
    {tab === 'params' && <ParamsEditor disabled={!admin} params={form.params} tasks={tasks} onChange={v=>set('params', v)}/>} {tab === 'logs' && <LogPathEditor disabled={!admin} hosts={hosts} selectedHostId={form.host_ids[0] || null} value={form.log_paths} onChange={v=>set('log_paths', v)}/>} 
    {tab === 'notify' && <div className="choice-panel"><Picker title="任务执行结果通知" items={notifications} selected={form.notification_config_ids} disabled={!admin} onChange={ids=>set('notification_config_ids', ids)}/>{notifications.length === 0 && <div className="muted small">暂无通知配置，可先到通知管理中新增通知渠道。</div>}</div>}
  </Modal>
}

function ParamsEditor({ params, onChange, disabled, tasks }) {
  function upd(i, patch){ const a=[...params]; a[i]={...a[i], ...patch}; onChange(a) }
  return <div><div className="toolbar"><div><h3 className="card-title">任务参数</h3><div className="muted small">默认值支持动态模板；执行 ID 参数会在执行时从来源任务历史中选择。</div></div>{!disabled && <button className="secondary" onClick={()=>onChange([...params,{key:'VERSION',label:'版本号',type:'text',source_task_id:null,required:false,default_value:'',options:[],options_text:'',multiple:false,sort_order:params.length}])}><Plus size={15}/>添加参数</button>}</div>{params.length === 0 && <Empty text="当前任务没有参数。"/>}{params.map((p,i)=><div className="param-card compact-param" key={i}><div className="param-index">{i + 1}</div><div className="param-fields"><div className="grid three"><Field label="变量名"><input disabled={disabled} value={p.key} onChange={e=>upd(i,{key:e.target.value})}/></Field><Field label="显示名"><input disabled={disabled} value={p.label} onChange={e=>upd(i,{label:e.target.value})}/></Field><div className="field"><label>类型</label><SelectBox disabled={disabled} value={p.type} onChange={v=>upd(i,{type:v, multiple:false})} items={[{value:'text', label:'文本输入'}, {value:'select', label:'下拉选择'}, {value:'execution_id', label:'任务执行ID'}]}/></div></div><div className="form-row"><Field label="默认值 / 动态模板"><input disabled={disabled} value={p.default_value || ''} placeholder="{{now}}" onChange={e=>upd(i,{default_value:e.target.value})}/></Field><div className="field"><label>{p.type === 'execution_id' ? '来源任务' : '常用动态值'}</label>{p.type === 'execution_id' ? <SelectBox disabled={disabled} value={p.source_task_id || ''} placeholder="选择来源任务" onChange={v=>upd(i,{source_task_id:v ? +v : null})} items={(tasks || []).map(t=>({value:t.id, label:`${t.id} - ${t.name}`}))}/> : <SelectBox disabled={disabled} value="" placeholder="选择后填入默认值" onChange={v=>v&&upd(i,{default_value:v})} items={dynamicParamPresets.map(([value,label])=>({value,label}))}/>}</div></div>{p.type === 'select' && <div className="form-row"><Field label="选项（一行一个）"><textarea disabled={disabled} className="compact-textarea" value={p.options_text ?? (p.options||[]).join('\n')} onChange={e=>upd(i,{options_text:e.target.value, options:parseOptionLines(e.target.value)})}/></Field><label className="checkbox-pill param-check"><input disabled={disabled} type="checkbox" checked={p.multiple} onChange={e=>upd(i,{multiple:e.target.checked})}/>允许多选</label></div>}<div className="actions"><label className="checkbox-pill"><input disabled={disabled} type="checkbox" checked={p.required} onChange={e=>upd(i,{required:e.target.checked})}/>必填</label>{!disabled && <button className="danger" onClick={()=>onChange(params.filter((_,x)=>x!==i))}><Trash2 size={14}/>删除</button>}</div></div></div>)}</div>
}

function parseOptionLines(text) {
  return String(text || '').split(/\r?\n/).map(x => x.trim()).filter(Boolean)
}

function taskPayload(form) {
  const targetHostId = form.host_ids?.[0] || null
  return {
    ...form,
    log_paths: (form.log_paths || []).map(lp => ({...lp, host_id: lp.host_id || targetHostId})),
    params: (form.params || []).map(({options_text, ...param}) => ({
      ...param,
      options: param.type === 'select' ? parseOptionLines(options_text ?? (param.options || []).join('\n')) : [],
    })),
  }
}

function LogPathEditor({ value, onChange, hosts, selectedHostId, disabled }) {
  function upd(i, patch){ const a=[...value]; a[i]={...a[i], ...patch}; onChange(a) }
  const selectedHost = hosts.find(h => h.id === selectedHostId)
  function addRow(){ if (!selectedHostId) return; onChange([...value,{path:'/var/log',alias:`应用日志 ${value.length + 1}`,host_id:selectedHostId}]) }
  return <div><div className="toolbar compact-toolbar"><div><h3 className="card-title">业务日志目录</h3><div className="muted small">新增目录默认绑定脚本目标主机：{selectedHost?.name || value[0]?.host?.name || '请先选择目标主机'}，也可以按行修改。</div></div>{!disabled && <button className="secondary" disabled={!selectedHostId} onClick={addRow}><Plus size={15}/>添加目录</button>}</div>{value.length === 0 ? <Empty text="尚未配置日志目录。"/> : <div className="table-wrap log-path-table"><table><thead><tr><th>序号</th><th>别名</th><th>远程绝对路径</th><th>绑定主机</th><th>操作</th></tr></thead><tbody>{value.map((lp,i)=><tr key={i}><td>{i + 1}</td><td><input disabled={disabled} value={lp.alias || ''} onChange={e=>upd(i,{alias:e.target.value})}/></td><td><input disabled={disabled} value={lp.path} onChange={e=>upd(i,{path:e.target.value})}/></td><td><SelectBox disabled={disabled} value={lp.host_id || selectedHostId || ''} onChange={v=>upd(i,{host_id:v ? +v : null})} placeholder="绑定主机" items={hosts.map(h=>({value:h.id, label:h.name}))}/></td><td>{!disabled && <button className="danger" onClick={()=>onChange(value.filter((_,x)=>x!==i))}><Trash2 size={14}/>删除</button>}</td></tr>)}</tbody></table></div>}</div>
}

function RunModal({ task, onClose }) {
  const [vals, setVals] = useState(() => Object.fromEntries((task.params || []).map(p => [p.key, resolveClientDynamicValue(p.default_value || '')])))
  const [eid, setEid] = useState(null), [out, setOut] = useState(''), [status, setStatus] = useState('ready')
  const [starting, setStarting] = useState(false), [error, setError] = useState('')
  const consoleRef = useRef(null)
  useEffect(()=>{ if(consoleRef.current) consoleRef.current.scrollTop = consoleRef.current.scrollHeight }, [out])
  async function run(){
    const missing = (task.params || []).filter(p => p.required && !vals[p.key])
    if (missing.length) { setError(`请填写必填参数：${missing.map(p=>p.label).join('、')}`); return }
    setStarting(true); setError(''); setStatus('running'); setOut('')
    try {
      const r = await api(`/tasks/${task.id}/run`, { method:'POST', body: JSON.stringify({params: vals}) })
      setEid(r.execution_id)
      setStatus(r.status === 'queued' ? 'queued' : 'running')
      setOut(r.status === 'queued' ? '[HP-Deploy] 任务已进入队列，等待执行...\n' : '')
      const ws = new WebSocket(wsUrl(`/ws/executions/${r.execution_id}`))
      ws.onmessage = e => { const m=JSON.parse(e.data); if(m.type==='line') setOut(o=>o+`[host:${m.host_id}][${m.stream}] ${m.content}`); if(m.type==='status'){ setStatus(m.status); setOut(o=>o+`\n[HP-Deploy] execution ${m.status}\n`) } }
      ws.onerror=()=>setStatus('ws-error')
    } catch (e) {
      setStatus('ready'); setError(e.message || String(e))
    } finally {
      setStarting(false)
    }
  }
  return <Modal title={`执行任务：${task.name}`} onClose={onClose} footer={<><span className={`badge ${status==='success'?'success':status==='running'||status==='queued'?'warning':status==='failed'?'danger':''}`}>状态：{status}</span><button className="secondary" onClick={onClose}>关闭</button>{!eid && <button className="success" disabled={starting} onClick={run}>{starting ? <Loader2 size={15}/> : <Play size={15}/>}开始执行</button>}</>}>
    {error && <div className="error">{error}</div>}
    {!eid && <div className="run-param-list">{(task.params||[]).length ? task.params.map(p=><div className="run-param" key={p.key}><Field label={`${p.label}${p.required?' *':''}`}>{p.type === 'execution_id' ? <ExecutionIdParamInput param={p} value={vals[p.key] || ''} onChange={v=>setVals({...vals,[p.key]:v})}/> : p.type === 'select' && !p.multiple ? <SelectBox value={vals[p.key] || ''} onChange={v=>setVals({...vals,[p.key]:v})} placeholder="请选择" items={(p.options||[]).map(o=>({value:o,label:o}))}/> : p.type === 'select' ? <div className="checkbox-list">{(p.options||[]).map(o=><label className="checkbox-pill" key={o}><input type="checkbox" checked={(vals[p.key] || []).includes(o)} onChange={e=>{const prev=vals[p.key] || []; setVals({...vals,[p.key]: e.target.checked ? [...prev,o] : prev.filter(x=>x!==o)})}}/>{o}</label>)}</div> : <input value={vals[p.key] || ''} placeholder={p.default_value || ''} onChange={e=>setVals({...vals,[p.key]:e.target.value})}/>}</Field></div>) : <div className="notice">该任务没有参数，点击开始执行即可。</div>}</div>}
    <div ref={consoleRef} className="console">{out || '控制台输出将在这里实时显示...'}</div>
  </Modal>
}

function ExecutionIdParamInput({ param, value, onChange }) {
  const [items, setItems] = useState([])
  const [error, setError] = useState('')
  useEffect(() => {
    if (!param.source_task_id) return
    api(`/tasks/${param.source_task_id}/executions?page=1&page_size=50`)
      .then(r => setItems((r.items || []).map(x => ({value:x.id, label:`#${x.id} ${x.status} ${x.started_at || ''}`}))))
      .catch(e => setError(e.message || String(e)))
  }, [param.source_task_id])
  if (!param.source_task_id) return <input value={value} placeholder="未配置来源任务，手动输入执行ID" onChange={e=>onChange(e.target.value)}/>
  if (error) return <input value={value} placeholder={`读取来源任务失败：${error}`} onChange={e=>onChange(e.target.value)}/>
  return <SelectBox value={value} onChange={onChange} placeholder="选择执行ID" items={items}/>
}

function resolveClientDynamicValue(value) {
  if (!value || typeof value !== 'string') return value
  const now = new Date()
  const pad = n => String(n).padStart(2, '0')
  const date = `${now.getFullYear()}-${pad(now.getMonth()+1)}-${pad(now.getDate())}`
  const time = `${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`
  return value
    .replaceAll('{{now}}', `${date} ${time}`)
    .replaceAll('{{date}}', date)
    .replaceAll('{{time}}', time)
    .replaceAll('{{timestamp}}', String(Math.floor(now.getTime() / 1000)))
    .replaceAll('{{timestamp_ms}}', String(now.getTime()))
    .replaceAll('{{uuid}}', crypto.randomUUID?.() || String(now.getTime()))
}

export function TaskHistoryWindow({ task, initialExecutionId, minimized, zIndex, onClose, onMinimize }) {
  const [page, setPage] = useState(1)
  const [data, setData] = useState({items:[], total:0, page:1, page_size:20})
  const [active, setActive] = useState(null)
  const [execution, setExecution] = useState(null)
  const [hostId, setHostId] = useState('')
  const [output, setOutput] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => { if (!minimized) load() }, [task.id, page, minimized])
  useEffect(() => { if (!minimized && initialExecutionId) openExecution({id: initialExecutionId}) }, [initialExecutionId, minimized])
  async function load(){
    setLoading(true)
    setError('')
    try {
      const result = await api(`/tasks/${task.id}/executions?page=${page}&page_size=20`)
      setData(normalizeExecutionPage(result, page))
    } catch (e) {
      setError(e.message || String(e))
      setData({items:[], total:0, page, page_size:20})
    } finally {
      setLoading(false)
    }
  }
  async function openExecution(row){
    setActive(row); setOutput('')
    const detail = await api(`/executions/${row.id}`)
    setExecution(detail)
    const first = detail.hosts?.[0]?.host_id || ''
    setHostId(first)
    if (first) {
      try { setOutput(await api(`/executions/${row.id}/log/${first}/preview?lines=1000`)) }
      catch { setOutput('控制台日志尚未生成，任务可能仍在排队或刚开始执行。') }
    }
  }
  async function loadHost(id){ setHostId(id); if (!active) { setOutput(''); return } try { setOutput(await api(`/executions/${active.id}/log/${id}/preview?lines=1000`)) } catch { setOutput('控制台日志尚未生成，任务可能仍在排队或刚开始执行。') } }
  const rows = Array.isArray(data.items) ? data.items : []
  const pageSize = data.page_size || 20
  const pages = Math.max(1, Math.ceil((data.total || rows.length || 0) / pageSize))
  return <div className={`fullscreen-window ${minimized?'minimized':''}`} style={{zIndex}}>
    <div className="fullscreen-titlebar"><div><h2 style={{margin:0}}>执行历史：{task.name}</h2><div className="muted small">共 {data.total || 0} 条执行记录</div></div><div className="actions"><button className="secondary" onClick={onMinimize}><Minimize2 size={15}/>最小化</button><button className="ghost" onClick={onClose}><X size={15}/>关闭</button></div></div>
    <div className="history-window">
      <section className="history-list"><div className="toolbar"><strong>执行记录</strong><div className="actions"><button className="secondary" disabled={page<=1 || loading} onClick={()=>setPage(page-1)}>上一页</button><span className="muted small">{page} / {pages}</span><button className="secondary" disabled={page>=pages || loading} onClick={()=>setPage(page+1)}>下一页</button></div></div>{error && <div className="error">{error}</div>}{loading ? <FullInlineLoader/> : rows.length ? <div className="table-wrap"><table><thead><tr><th>ID</th><th>状态</th><th>开始时间</th><th>结束时间</th><th>摘要</th></tr></thead><tbody>{rows.map(row=><tr key={row.id} onClick={()=>openExecution(row)} className={active?.id===row.id?'active-row':''}><td>{row.id}</td><td><span className={`badge ${row.status==='success'?'success':row.status==='failed'?'danger':'warning'}`}>{row.status}</span></td><td>{row.started_at || ''}</td><td>{row.finished_at || ''}</td><td>{row.summary || ''}</td></tr>)}</tbody></table></div> : <Empty text="暂无执行历史。"/>}</section>
      <section className="history-output"><div className="toolbar"><div><strong>{active ? `执行 #${active.id} 控制台输出` : '请选择执行记录'}</strong><div className="muted small">按主机查看当时的控制台输出</div></div>{execution?.hosts?.length ? <div className="host-select"><SelectBox value={hostId} onChange={v=>loadHost(+v)} items={execution.hosts.map(h=>({value:h.host_id, label:h.host?.name || `Host ${h.host_id}`}))}/></div> : null}</div><pre className="console fullscreen-console">{output || '点击左侧执行记录查看输出。'}</pre></section>
    </div>
  </div>
}

function normalizeExecutionPage(result, page) {
  if (Array.isArray(result)) return {items: result, total: result.length, page, page_size: Math.max(result.length, 20)}
  return {
    items: Array.isArray(result?.items) ? result.items : [],
    total: Number(result?.total || result?.items?.length || 0),
    page: Number(result?.page || page),
    page_size: Number(result?.page_size || 20),
  }
}

export function TaskLogsWindow({ task, admin, minimized, zIndex, onClose, onMinimize }) {
  const [activeLp, setActiveLp] = useState(task.log_paths?.[0] || null)
  const [itemsByPath, setItemsByPath] = useState({})
  const [collapsedPaths, setCollapsedPaths] = useState(new Set())
  const [selected, setSelected] = useState(null)
  const [preview, setPreview] = useState('')
  const [range, setRange] = useState({ start: 1, end: 300 })
  const [tailing, setTailing] = useState(false)
  const [tailRunId, setTailRunId] = useState(0)
  const [tailStatus, setTailStatus] = useState('')
  const [message, setMessage] = useState('')
  const [dirLoadingPath, setDirLoadingPath] = useState('')
  const [fileLoading, setFileLoading] = useState(false)
  const [logMenuOpen, setLogMenuOpen] = useState(false)
  const [confirmLogAction, setConfirmLogAction] = useState(null)
  const logMenuRef = useRef(null)
  const logConsoleRef = useRef(null)
  const followBottomRef = useRef(true)
  const tailRunRef = useRef(0)
  useEffect(() => {
    if (!activeLp) return
    setItemsByPath({})
    setCollapsedPaths(new Set())
    setSelected(null)
    setPreview('')
    setTailing(false)
    setTailStatus('')
    loadDir('.')
  }, [activeLp?.id])
  useEffect(() => {
    if (!tailRunId || !tailing || !activeLp || !selected) return
    let intentionalClose = false
    const currentRun = tailRunId
    tailRunRef.current = currentRun
    setTailStatus('connecting')
    setMessage('正在连接动态跟踪...')
    const ws = new WebSocket(wsUrl(`/ws/tasks/${task.id}/log-paths/${activeLp.id}/tail?file=${encodeURIComponent(selected.path)}`))
    ws.onopen = () => {
      if (tailRunRef.current !== currentRun) return
      setMessage('动态跟踪已连接，等待日志追加...')
    }
    ws.onmessage = e => {
      if (tailRunRef.current !== currentRun) return
      let msg
      try { msg = JSON.parse(e.data) } catch { msg = {type:'data', content:e.data} }
      if (msg.type === 'status' && msg.status === 'connected') {
        setTailStatus('connected')
        setMessage('动态跟踪中')
      }
      if (msg.type === 'data') {
        setTailStatus('connected')
        setMessage('动态跟踪中')
        setPreview(v => v + msg.content)
      }
      if (msg.type === 'error') {
        setTailStatus('error')
        setMessage(`跟踪失败：${msg.message}`)
        setPreview(v => v + `\n[ERROR] ${msg.message}\n`)
      }
    }
    ws.onerror = () => {
      if (tailRunRef.current !== currentRun) return
      setTailStatus('error')
      setMessage('跟踪连接异常，请重试。')
    }
    ws.onclose = () => {
      if (intentionalClose || tailRunRef.current !== currentRun) return
      setTailing(false)
      setTailStatus('closed')
      setMessage('跟踪连接已断开，可重新点击跟踪。')
    }
    return () => {
      intentionalClose = true
      ws.close()
    }
  }, [tailRunId, tailing, activeLp?.id, selected?.path, task.id])
  useEffect(() => {
    if (!logMenuOpen) return
    function closeMenu(e) { if (!logMenuRef.current?.contains(e.target)) setLogMenuOpen(false) }
    document.addEventListener('pointerdown', closeMenu)
    return () => document.removeEventListener('pointerdown', closeMenu)
  }, [logMenuOpen])
  useEffect(() => {
    if (!tailing || !followBottomRef.current || !logConsoleRef.current) return
    logConsoleRef.current.scrollTop = logConsoleRef.current.scrollHeight
  }, [preview, tailing])
  function updateFollowBottom() {
    const el = logConsoleRef.current
    if (!el) return
    followBottomRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24
  }
  async function loadDir(path) {
    if (!activeLp) return
    const target = path || '.'
    setDirLoadingPath(target)
    try {
      const rows = await api(`/tasks/${task.id}/log-paths/${activeLp.id}/list?path=${encodeURIComponent(target)}`)
      setItemsByPath(v => ({...v, [target]: rows}))
      setCollapsedPaths(v => { const next = new Set(v); next.delete(target); return next })
    } finally {
      setDirLoadingPath('')
    }
  }
  async function toggleDir(item) {
    if (itemsByPath[item.path] && !collapsedPaths.has(item.path)) {
      setCollapsedPaths(v => new Set(v).add(item.path))
      return
    }
    setCollapsedPaths(v => { const next = new Set(v); next.delete(item.path); return next })
    await loadDir(item.path)
  }
  async function openItem(item) {
    if (item.type === 'dir') {
      if (isTouchNavigation()) await toggleDir(item)
      return
    }
    setSelected(item); setTailing(false); setTailStatus(''); setMessage(''); setFileLoading(true)
    if (item.size > 1024 * 1024) { setPreview(''); setMessage('文件较大，建议下载查看、指定行范围查看，或使用动态跟随。'); setFileLoading(false); return }
    try { setPreview(await api(`/tasks/${task.id}/log-paths/${activeLp.id}/preview?file=${encodeURIComponent(item.path)}&lines=300`)) }
    finally { setFileLoading(false) }
  }
  async function previewRange() { if (!selected) return; setTailing(false); setTailStatus(''); setFileLoading(true); try { setPreview(await api(`/tasks/${task.id}/log-paths/${activeLp.id}/preview?file=${encodeURIComponent(selected.path)}&start=${range.start}&end=${range.end}`)) } finally { setFileLoading(false) } }
  function startTail() {
    if (!selected || fileLoading) return
    followBottomRef.current = true
    setPreview('')
    setTailing(true)
    setTailRunId(v => v + 1)
  }
  async function clearLog() { if (!selected) return; await api(`/tasks/${task.id}/log-paths/${activeLp.id}/clear?file=${encodeURIComponent(selected.path)}`, {method:'POST'}); setConfirmLogAction(null); setPreview(''); setMessage('日志已清空') }
  async function deleteLog() { if (!selected) return; const path = selected.path; await api(`/tasks/${task.id}/log-paths/${activeLp.id}/file?file=${encodeURIComponent(path)}`, {method:'DELETE'}); setConfirmLogAction(null); setSelected(null); setPreview(''); setMessage('日志已删除'); await loadDir(parentPath(path)) }
  async function downloadLog() {
    if (!selected) return
    const res = await fetch(`${API_BASE}/tasks/${task.id}/log-paths/${activeLp.id}/download?file=${encodeURIComponent(selected.path)}`, {headers: {Authorization: `Bearer ${getToken()}`}})
    if (!res.ok) { setMessage(await res.text()); return }
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = selected.name
    a.click()
    URL.revokeObjectURL(url)
  }
  function parentPath(path) { const parts = path.split('/'); parts.pop(); return parts.join('/') || '.' }
  function renderTree(path = '.') {
    const rows = itemsByPath[path] || []
    return <div className="tree-list">{rows.map(item => {
      const dirOpen = item.type === 'dir' && itemsByPath[item.path] && !collapsedPaths.has(item.path)
      return <div key={item.path}><button className={`tree-item ${selected?.path===item.path?'active':''}`} onClick={()=>openItem(item)} onDoubleClick={()=>item.type==='dir'&&!isTouchNavigation()&&toggleDir(item)}><span className="tree-name">{item.type === 'dir' ? (dirOpen ? <FolderOpen size={15}/> : <Folder size={15}/>) : <FileText size={15}/>}<span>{item.name}</span>{dirLoadingPath===item.path && <Loader2 className="tree-spinner" size={13}/>}</span><span className="muted small">{item.type === 'file' ? `${item.size} bytes` : ''}</span></button>{dirOpen && <div className="tree-child">{renderTree(item.path)}</div>}</div>
    })}</div>
  }
  return <div className={`fullscreen-window ${minimized?'minimized':''}`} style={{zIndex}}>
    <div className="fullscreen-titlebar"><div><h2 style={{margin:0}}>任务日志：{task.name}</h2><div className="muted small">查看、下载和跟踪业务日志文件</div></div><div className="actions"><button className="secondary" onClick={onMinimize}><Minimize2 size={15}/>最小化</button><button className="ghost" onClick={onClose}><X size={15}/>关闭</button></div></div>
    {!task.log_paths?.length ? <Empty text="该任务未配置日志目录。"/> : <div className="log-browser fullscreen-log-browser">
      <aside className="log-tree"><div className="field"><label>日志目录</label><SelectBox value={activeLp?.id || ''} onChange={v=>setActiveLp(task.log_paths.find(lp=>lp.id===+v))} items={task.log_paths.map(lp=>({value:lp.id, label:lp.alias || lp.path}))}/></div>{renderTree('.')}</aside>
      <section className="log-viewer fullscreen-log-viewer"><div className="toolbar"><div><strong>{selected?.path || '请选择日志文件'}</strong><div className="muted small">{fileLoading ? '正在打开文件...' : message || (tailing ? '动态跟踪中' : '小文件默认预览最近 300 行')}</div></div><div className="actions">{selected && <><button className="secondary" disabled={fileLoading} onClick={previewRange}>{fileLoading ? <Loader2 size={15}/> : null}按行查看</button><button className="ghost" disabled={fileLoading || tailStatus==='connecting'} onClick={startTail}>{tailStatus==='connecting' ? <Loader2 size={15}/> : null}{tailing ? '重新跟踪' : '跟踪'}</button><button className="ghost" disabled={fileLoading} onClick={downloadLog}>下载</button>{admin && <div className="file-menu-wrap" ref={logMenuRef}><button className="icon-btn ghost" title="日志设置" disabled={fileLoading} onClick={()=>setLogMenuOpen(v=>!v)}><Settings size={15}/></button>{logMenuOpen && <div className="file-menu"><button className="ghost danger-text" disabled={!selected} onClick={()=>{setConfirmLogAction('clear'); setLogMenuOpen(false)}}>清空日志</button><button className="ghost danger-text" disabled={!selected} onClick={()=>{setConfirmLogAction('delete'); setLogMenuOpen(false)}}><Trash2 size={15}/>删除日志</button></div>}</div>}</>}</div></div><div className="form-row"><Field label="开始行"><input type="number" value={range.start} onChange={e=>setRange({...range,start:+e.target.value})}/></Field><Field label="结束行"><input type="number" value={range.end} onChange={e=>setRange({...range,end:+e.target.value})}/></Field></div><pre ref={logConsoleRef} onScroll={updateFollowBottom} className="console fullscreen-console">{fileLoading ? '正在加载日志内容...' : preview || (tailing ? '已进入动态跟踪，等待日志追加...' : '选择左侧文件查看日志内容。')}</pre></section>
    </div>}
    {confirmLogAction && <ConfirmDialog zIndex={(zIndex || 80) + 1} title={confirmLogAction === 'clear' ? '清空日志' : '删除日志'} message={confirmLogAction === 'clear' ? '确认清空这个日志文件？' : '确认删除这个日志文件？'} detail={selected?.path} confirmText={confirmLogAction === 'clear' ? '清空日志' : '删除日志'} onCancel={()=>setConfirmLogAction(null)} onConfirm={confirmLogAction === 'clear' ? clearLog : deleteLog}/>}
  </div>
}
