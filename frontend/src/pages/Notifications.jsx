import React, { useEffect, useState } from 'react'
import { BellRing, Plus, RefreshCw, Search, Trash2 } from 'lucide-react'
import { api } from '../api'
import { ConfirmDialog, Empty, Field, Modal, Page, FullInlineLoader, SelectBox } from '../components/ui'

const providerItems = [
  {value:'dingding', label:'钉钉机器人'},
  {value:'feishu', label:'飞书机器人'},
  {value:'email', label:'Email 通知'},
]
const tlsItems = [
  {value:'starttls', label:'STARTTLS（587）'},
  {value:'ssl', label:'SSL/TLS（465）'},
  {value:'none', label:'不加密'},
]
const emptyEmail = {smtp_host:'', smtp_port:587, username:'', from:'', to:'', tls_mode:'starttls'}
const emptyConfig = {name:'', provider:'dingding', hook_url:'', secret:'', is_active:true, description:'', email:{...emptyEmail}}

export function Notifications() {
  const [rows,setRows]=useState([]), [q,setQ]=useState(''), [creating,setCreating]=useState(false), [editing,setEditing]=useState(null)
  const [form,setForm]=useState(emptyConfig), [loading,setLoading]=useState(false), [saving,setSaving]=useState(false), [error,setError]=useState(''), [deleting,setDeleting]=useState(null)
  async function load(){ setLoading(true); setError(''); try{ setRows(await api('/notification-configs')) } catch(e){ setError(e.message || String(e)) } finally{ setLoading(false) } }
  useEffect(()=>{load()},[])
  const filtered = rows.filter(row => !q || [row.name,row.provider,row.description].some(v => (v || '').toLowerCase().includes(q.toLowerCase())))
  async function save(){
    const target = editing || form
    if (!target.name.trim()) { setError('请填写配置名称'); return }
    const providerChanged = editing && target.original_provider && target.provider !== target.original_provider
    if (target.provider === 'email') {
      if (!target.email?.smtp_host?.trim()) { setError('请填写 SMTP 主机'); return }
      if (!target.email?.from?.trim()) { setError('请填写发件人'); return }
      if (!target.email?.to?.trim()) { setError('请填写收件人'); return }
    } else if ((!editing || providerChanged) && !target.hook_url.trim()) {
      setError('请填写 hookUrl'); return
    }
    setSaving(true); setError('')
    try {
      const payload = {...target, name:target.name.trim()}
      if (payload.provider === 'email') {
        payload.email = {...emptyEmail, ...payload.email, smtp_port:Number(payload.email?.smtp_port || 587)}
        delete payload.hook_url
      } else {
        delete payload.email
        if (editing && !payload.hook_url) delete payload.hook_url
      }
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
  return <Page title="通知管理" desc="维护外部通知渠道配置，支持钉钉机器人、飞书机器人和 Email 通知。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增通知</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索配置名称、渠道..."/><button className="secondary" onClick={load}><RefreshCw size={15}/>刷新</button></div>
      {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
      {loading ? <FullInlineLoader/> : filtered.length ? <div className="table-wrap"><table><thead><tr><th>名称</th><th>渠道</th><th>目标</th><th>Secret/密码</th><th>状态</th><th>说明</th><th>操作</th></tr></thead><tbody>{filtered.map(row=><tr key={row.id}><td><strong>{row.name}</strong></td><td><span className="badge">{providerLabel(row.provider)}</span></td><td>{row.hook_url_masked}</td><td>{row.secret_set ? '已配置' : '未配置'}</td><td>{row.is_active ? <span className="badge success">启用</span> : <span className="badge danger">禁用</span>}</td><td>{row.description || '-'}</td><td><div className="actions"><button className="secondary" onClick={()=>test(row)}>测试</button><button className="secondary" onClick={()=>setEditing({...emptyConfig, ...row, original_provider: row.provider, hook_url:'', secret:'', email:{...emptyEmail, ...(row.email || {})}})}>编辑</button><button className="danger" onClick={()=>setDeleting(row)}><Trash2 size={14}/>删除</button></div></td></tr>)}</tbody></table></div> : <Empty text="暂无通知配置，点击右上角新增。"/>}
    </div></div>
    {(creating || editing) && <NotificationModal form={editing || form} setForm={editing ? setEditing : setForm} editing={Boolean(editing)} error={error} saving={saving} onSave={save} onClose={()=>{setCreating(false); setEditing(null); setError('')}}/>}
    {deleting && <ConfirmDialog title="删除通知配置" message={`确认删除通知配置「${deleting.name}」？`} detail="删除后，关联任务将无法继续使用这个通知渠道。" confirmText="删除配置" onCancel={()=>setDeleting(null)} onConfirm={()=>remove(deleting)}/>}
  </Page>
}

function NotificationModal({ form, setForm, editing, error, saving, onSave, onClose }) {
  const isEmail = form.provider === 'email'
  const isFeishu = form.provider === 'feishu'
  const email = {...emptyEmail, ...(form.email || {})}
  function setProvider(provider) {
    setForm({...form, provider, email: provider === 'email' ? email : form.email})
  }
  function setEmail(key, value) {
    setForm({...form, email:{...email, [key]: value}})
  }
  return <Modal title={editing ? `编辑通知：${form.name}` : '新增通知'} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={onSave}>{saving ? '保存中...' : '保存通知'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <Field label="配置名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})} placeholder="如：部署通知群"/></Field>
    <div className="field"><label>渠道类型</label><SelectBox value={form.provider} onChange={setProvider} items={providerItems}/></div>
    {!isEmail && <Field label="hookUrl"><textarea className="compact-textarea" value={form.hook_url || ''} onChange={e=>setForm({...form,hook_url:e.target.value})} placeholder={editing ? '留空表示不修改' : (isFeishu ? 'https://open.feishu.cn/open-apis/bot/v2/hook/...' : 'https://oapi.dingtalk.com/robot/send?...')}/></Field>}
    {isEmail && <>
      <div className="form-row">
        <Field label="SMTP 主机"><input value={email.smtp_host} onChange={e=>setEmail('smtp_host', e.target.value)} placeholder="smtp.example.com"/></Field>
        <Field label="SMTP 端口"><input type="number" min="1" max="65535" value={email.smtp_port} onChange={e=>setEmail('smtp_port', e.target.value)}/></Field>
      </div>
      <div className="field"><label>加密方式</label><SelectBox value={email.tls_mode} onChange={v=>setEmail('tls_mode', v)} items={tlsItems}/></div>
      <Field label="SMTP 账号"><input value={email.username} onChange={e=>setEmail('username', e.target.value)} placeholder="通常是邮箱账号，可留空"/></Field>
      <Field label="发件人"><input value={email.from} onChange={e=>setEmail('from', e.target.value)} placeholder="deploy@example.com"/></Field>
      <Field label="收件人"><textarea className="compact-textarea" value={email.to} onChange={e=>setEmail('to', e.target.value)} placeholder="一行一个，也支持逗号或分号分隔"/></Field>
    </>}
    <Field label={isEmail ? 'SMTP 密码' : 'secret'}><input type="password" value={form.secret || ''} onChange={e=>setForm({...form,secret:e.target.value})} placeholder={editing ? '留空表示不修改' : (isEmail ? 'SMTP 授权码或密码，可留空' : '可选')}/></Field>
    <div className="field"><label>状态</label><SelectBox value={form.is_active ? '1' : '0'} onChange={v=>setForm({...form,is_active:v==='1'})} items={[{value:'1', label:'启用'}, {value:'0', label:'禁用'}]}/></div>
    <Field label="说明"><textarea className="compact-textarea" value={form.description || ''} onChange={e=>setForm({...form,description:e.target.value})}/></Field>
  </Modal>
}

function providerLabel(provider) {
  return providerItems.find(item => item.value === provider)?.label || provider || '-'
}
