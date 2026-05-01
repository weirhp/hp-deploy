import React, { useEffect, useState } from 'react'
import { BellRing, Plus, RefreshCw, Search, Trash2 } from 'lucide-react'
import { api } from '../api'
import { ConfirmDialog, Empty, Field, Modal, Page, FullInlineLoader, SelectBox } from '../components/ui'

const emptyConfig = {name:'', provider:'dingding', hook_url:'', secret:'', is_active:true, description:''}

export function Notifications() {
  const [rows,setRows]=useState([]), [q,setQ]=useState(''), [creating,setCreating]=useState(false), [editing,setEditing]=useState(null)
  const [form,setForm]=useState(emptyConfig), [loading,setLoading]=useState(false), [saving,setSaving]=useState(false), [error,setError]=useState(''), [deleting,setDeleting]=useState(null)
  async function load(){ setLoading(true); setError(''); try{ setRows(await api('/notification-configs')) } catch(e){ setError(e.message || String(e)) } finally{ setLoading(false) } }
  useEffect(()=>{load()},[])
  const filtered = rows.filter(row => !q || [row.name,row.provider,row.description].some(v => (v || '').toLowerCase().includes(q.toLowerCase())))
  async function save(){
    const target = editing || form
    if (!target.name.trim()) { setError('请填写配置名称'); return }
    if (!editing && !target.hook_url.trim()) { setError('请填写 hookUrl'); return }
    setSaving(true); setError('')
    try {
      const payload = {...target, name:target.name.trim()}
      if (editing && !payload.hook_url) delete payload.hook_url
      if (editing && !payload.secret) delete payload.secret
      await api(editing ? `/notification-configs/${editing.id}` : '/notification-configs', {method:editing ? 'PUT' : 'POST', body:JSON.stringify(payload)})
      setCreating(false); setEditing(null); setForm(emptyConfig); await load()
    } catch(e) { setError(e.message || String(e)) }
    finally { setSaving(false) }
  }
  async function remove(row){ await api(`/notification-configs/${row.id}`,{method:'DELETE'}); setDeleting(null); load() }
  async function test(row){
    setError('')
    try { await api(`/notification-configs/${row.id}/test`,{method:'POST'}); setError(`${row.name} 测试消息已发送`) }
    catch(e){ setError(e.message || String(e)) }
  }
  return <Page title="通知管理" desc="维护外部通知渠道配置。当前支持钉钉机器人，后续可扩展邮件、Webhook 等渠道。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增通知</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索配置名称、渠道..."/><button className="secondary" onClick={load}><RefreshCw size={15}/>刷新</button></div>
      {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
      {loading ? <FullInlineLoader/> : filtered.length ? <div className="table-wrap"><table><thead><tr><th>名称</th><th>渠道</th><th>Hook</th><th>Secret</th><th>状态</th><th>说明</th><th>操作</th></tr></thead><tbody>{filtered.map(row=><tr key={row.id}><td><strong>{row.name}</strong></td><td><span className="badge">{row.provider}</span></td><td>{row.hook_url_masked}</td><td>{row.secret_set ? '已配置' : '未配置'}</td><td>{row.is_active ? <span className="badge success">启用</span> : <span className="badge danger">禁用</span>}</td><td>{row.description || '-'}</td><td><div className="actions"><button className="secondary" onClick={()=>test(row)}>测试</button><button className="secondary" onClick={()=>setEditing({...row, hook_url:'', secret:''})}>编辑</button><button className="danger" onClick={()=>setDeleting(row)}><Trash2 size={14}/>删除</button></div></td></tr>)}</tbody></table></div> : <Empty text="暂无通知配置，点击右上角新增。"/>}
    </div></div>
    {(creating || editing) && <NotificationModal form={editing || form} setForm={editing ? setEditing : setForm} editing={Boolean(editing)} error={error} saving={saving} onSave={save} onClose={()=>{setCreating(false); setEditing(null); setError('')}}/>}
    {deleting && <ConfirmDialog title="删除通知配置" message={`确认删除通知配置「${deleting.name}」？`} detail="删除后，关联任务将无法继续使用这个通知渠道。" confirmText="删除配置" onCancel={()=>setDeleting(null)} onConfirm={()=>remove(deleting)}/>}
  </Page>
}

function NotificationModal({ form, setForm, editing, error, saving, onSave, onClose }) {
  return <Modal title={editing ? `编辑通知：${form.name}` : '新增通知'} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={onSave}>{saving ? '保存中...' : '保存通知'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <Field label="配置名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})} placeholder="如：部署通知群"/></Field>
    <div className="field"><label>渠道类型</label><SelectBox value={form.provider} onChange={v=>setForm({...form,provider:v})} items={[{value:'dingding', label:'钉钉机器人'}]}/></div>
    <Field label="hookUrl"><textarea className="compact-textarea" value={form.hook_url || ''} onChange={e=>setForm({...form,hook_url:e.target.value})} placeholder={editing ? '留空表示不修改' : 'https://oapi.dingtalk.com/robot/send?...'}/></Field>
    <Field label="secret"><input type="password" value={form.secret || ''} onChange={e=>setForm({...form,secret:e.target.value})} placeholder={editing ? '留空表示不修改' : '可选'}/></Field>
    <div className="field"><label>状态</label><SelectBox value={form.is_active ? '1' : '0'} onChange={v=>setForm({...form,is_active:v==='1'})} items={[{value:'1', label:'启用'}, {value:'0', label:'禁用'}]}/></div>
    <Field label="说明"><textarea className="compact-textarea" value={form.description || ''} onChange={e=>setForm({...form,description:e.target.value})}/></Field>
  </Modal>
}
