import React, { useEffect, useState } from 'react'
import { Plus, RefreshCw, Search, Trash2 } from 'lucide-react'
import { api } from '../api'
import { ConfirmDialog, Empty, Field, Modal, Page } from '../components/ui'

export function Groups(){
  const emptyGroup = {name:'',description:''}
  const [rows,setRows]=useState([]),[form,setForm]=useState(emptyGroup),[q,setQ]=useState(''),[creating,setCreating]=useState(false),[editing,setEditing]=useState(null),[deleting,setDeleting]=useState(null)
  const load=()=>api('/task-groups').then(setRows)
  useEffect(()=>{load()},[])
  const filtered = rows.filter(g => !q || [g.name,g.description].some(v => (v || '').toLowerCase().includes(q.toLowerCase())))
  async function add(){await api('/task-groups',{method:'POST',body:JSON.stringify(form)}); setForm(emptyGroup); setCreating(false); load()}
  async function update(){await api(`/task-groups/${editing.id}`,{method:'PUT',body:JSON.stringify({name:editing.name,description:editing.description})}); setEditing(null); load()}
  async function remove(group){await api(`/task-groups/${group.id}`,{method:'DELETE'}); setDeleting(null); load()}
  return <Page title="任务分组" desc="默认展示分组列表，可搜索，支持新增、编辑和删除。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增分组</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索分组名称或描述..."/><button className="secondary" onClick={load}><RefreshCw size={15}/>刷新</button></div>
      {filtered.length ? <GroupTable rows={filtered} onEdit={setEditing} onDelete={setDeleting}/> : <Empty text="暂无任务分组，点击右上角新增分组。"/>}
    </div></div>
    {creating && <GroupModal title="新增任务分组" form={form} setForm={setForm} onSave={add} onClose={()=>setCreating(false)}/>} 
    {editing && <GroupModal title={`编辑任务分组：${editing.name}`} form={editing} setForm={setEditing} onSave={update} onClose={()=>setEditing(null)}/>} 
    {deleting && <ConfirmDialog title="删除任务分组" message={`确认删除任务分组「${deleting.name}」？`} detail="删除分组可能影响用户授权和任务可见范围。" confirmText="删除分组" onCancel={()=>setDeleting(null)} onConfirm={()=>remove(deleting)}/>}
  </Page>
}

function GroupTable({ rows, onEdit, onDelete }) {
  return <div className="table-wrap"><table><thead><tr><th>ID</th><th>分组名称</th><th>描述</th><th>操作</th></tr></thead><tbody>{rows.map(g=><tr key={g.id}><td>{g.id}</td><td><strong>{g.name}</strong></td><td>{g.description || ''}</td><td><div className="actions"><button className="secondary" onClick={()=>onEdit({...g})}>编辑</button><button className="danger" onClick={()=>onDelete(g)}><Trash2 size={14}/>删除</button></div></td></tr>)}</tbody></table></div>
}

function GroupModal({ title, form, setForm, onSave, onClose }) {
  return <Modal title={title} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button onClick={onSave}>保存分组</button></>} small>
    <Field label="分组名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})}/></Field>
    <Field label="描述"><textarea value={form.description || ''} onChange={e=>setForm({...form,description:e.target.value})}/></Field>
  </Modal>
}
