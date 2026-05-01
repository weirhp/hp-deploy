import React, { useEffect, useState } from 'react'
import { Plus, RefreshCw, Search, Trash2 } from 'lucide-react'
import { api } from '../api'
import { ConfirmDialog, Empty, Field, Modal, Page, Picker, SelectBox } from '../components/ui'

export function Users({ currentUser }){
  const emptyUser = {username:'',password:'',role:'user',is_active:true,task_group_ids:[]}
  const [rows,setRows]=useState([]),[groups,setGroups]=useState([]),[q,setQ]=useState(''),[form,setForm]=useState(emptyUser),[creating,setCreating]=useState(false),[editing,setEditing]=useState(null),[resetting,setResetting]=useState(null)
  const [error,setError]=useState(''), [saving,setSaving]=useState(false), [deleting,setDeleting]=useState(null)
  const load=async()=>{setRows(await api('/users'));setGroups(await api('/task-groups'))}
  useEffect(()=>{load()},[])
  const filtered = rows.filter(u => !q || [u.username,u.role].some(v => (v || '').toLowerCase().includes(q.toLowerCase())))
  async function add(){
    if (!form.username.trim()) { setError('请填写用户名'); return }
    if (form.password.length < 8) { setError('初始密码至少 8 位'); return }
    await submit(async()=>{await api('/users',{method:'POST',body:JSON.stringify({...form, username:form.username.trim()})}); setForm(emptyUser); setCreating(false); await load()})
  }
  async function updateUser(payload){await submit(async()=>{await api(`/users/${editing.id}`,{method:'PUT',body:JSON.stringify(payload)}); setEditing(null); await load()})}
  async function deleteUser(user){await submit(async()=>{await api(`/users/${user.id}`,{method:'DELETE'}); setDeleting(null); await load()})}
  async function resetPassword(password){
    if (password.length < 8) { setError('新密码至少 8 位'); return }
    await submit(async()=>{await api(`/users/${resetting.id}/reset-password`,{method:'POST',body:JSON.stringify({password})}); setResetting(null)})
  }
  async function submit(fn){
    setSaving(true); setError('')
    try { await fn() }
    catch(e){ setError(e.message || String(e)) }
    finally { setSaving(false) }
  }
  return <Page title="用户管理" desc="搜索用户、编辑角色和任务组，支持删除与重置密码。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增用户</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索用户名或角色..."/><button className="secondary" onClick={load}><RefreshCw size={15}/>刷新</button></div>
      {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
      {filtered.length ? <UserTable rows={filtered} currentUser={currentUser} onEdit={u=>setEditing(toUserForm(u))} onReset={setResetting} onDelete={setDeleting}/> : <Empty text="暂无用户，点击右上角新增用户。"/>}
    </div></div>
    {creating && <UserCreateModal form={form} setForm={setForm} groups={groups} saving={saving} error={error} onSave={add} onClose={()=>{setCreating(false); setError('')}}/>} 
    {editing && <UserEditModal form={editing} setForm={setEditing} groups={groups} saving={saving} error={error} onSave={()=>updateUser({role:editing.role,is_active:editing.is_active,task_group_ids:editing.task_group_ids})} onClose={()=>{setEditing(null); setError('')}}/>} 
    {resetting && <ResetPasswordModal user={resetting} saving={saving} error={error} onSave={resetPassword} onClose={()=>{setResetting(null); setError('')}}/>} 
    {deleting && <ConfirmDialog title="删除用户" message={`确认删除用户「${deleting.username}」？`} detail="删除后该用户将无法登录，相关审计记录仍会保留。" confirmText="删除用户" onCancel={()=>setDeleting(null)} onConfirm={()=>deleteUser(deleting)}/>}
  </Page>
}

function toUserForm(user){ return {...user, task_group_ids: user.task_groups?.map(g=>g.id) || []} }

function UserTable({ rows, currentUser, onEdit, onReset, onDelete }) {
  return <div className="table-wrap"><table><thead><tr><th>ID</th><th>用户</th><th>角色</th><th>状态</th><th>任务分组</th><th>操作</th></tr></thead><tbody>{rows.map(u=>{
    const isSelf = currentUser?.id === u.id
    return <tr key={u.id}><td>{u.id}</td><td><strong>{u.username}</strong>{isSelf && <span className="pill">当前用户</span>}</td><td><span className="badge">{u.role}</span></td><td>{u.is_active ? <span className="badge success">启用</span> : <span className="badge danger">禁用</span>}</td><td>{u.task_groups?.map(g=><span className="pill" key={g.id}>{g.name}</span>)}</td><td><div className="actions"><button className="secondary" onClick={()=>onEdit(u)}>编辑</button><button className="ghost" onClick={()=>onReset(u)}>重置密码</button><button className="danger" disabled={isSelf} title={isSelf ? '不可以删除当前登录用户' : '删除用户'} onClick={()=>!isSelf && onDelete(u)}><Trash2 size={14}/>删除</button></div></td></tr>
  })}</tbody></table></div>
}

function UserCreateModal({ form, setForm, groups, saving, error, onSave, onClose }) {
  return <Modal title="新增用户" onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={onSave}>{saving ? '创建中...' : '创建用户'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <Field label="用户名"><input value={form.username} onChange={e=>setForm({...form,username:e.target.value})}/></Field>
    <Field label="初始密码"><input type="password" value={form.password} onChange={e=>setForm({...form,password:e.target.value})} placeholder="至少 8 位"/></Field>
    <UserEditableFields form={form} setForm={setForm} groups={groups}/>
  </Modal>
}

function UserEditModal({ form, setForm, groups, saving, error, onSave, onClose }) {
  return <Modal title={`编辑用户：${form.username}`} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={onSave}>{saving ? '保存中...' : '保存'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <UserEditableFields form={form} setForm={setForm} groups={groups}/>
  </Modal>
}

function UserEditableFields({ form, setForm, groups }) {
  return <>
    <div className="field"><label>角色</label><SelectBox value={form.role} onChange={v=>setForm({...form,role:v})} items={[{value:'user', label:'普通用户'}, {value:'admin', label:'超级管理员'}]}/></div>
    <div className="field"><label>状态</label><SelectBox value={form.is_active ? '1' : '0'} onChange={v=>setForm({...form,is_active:v==='1'})} items={[{value:'1', label:'启用'}, {value:'0', label:'禁用'}]}/></div>
    <Picker title="授权任务分组" items={groups} selected={form.task_group_ids} onChange={ids=>setForm({...form,task_group_ids:ids})}/>
  </>
}

function ResetPasswordModal({ user, saving, error, onSave, onClose }) {
  const [password,setPassword]=useState('')
  return <Modal title={`重置密码：${user.username}`} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={()=>onSave(password)}>{saving ? '重置中...' : '确认重置'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <Field label="新密码"><input type="password" value={password} onChange={e=>setPassword(e.target.value)} placeholder="至少 8 位"/></Field>
    <div className="notice">重置后用户下次登录需要修改密码。</div>
  </Modal>
}
