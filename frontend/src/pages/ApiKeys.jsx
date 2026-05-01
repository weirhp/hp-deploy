import React, { useEffect, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { api } from '../api'
import { ConfirmDialog, Empty, Field, Modal, Page, Picker, FullInlineLoader } from '../components/ui'

const emptyForm = { name:'', description:'', is_active:true, task_ids:[] }

export function ApiKeys() {
  const [rows, setRows] = useState([])
  const [tasks, setTasks] = useState([])
  const [editor, setEditor] = useState(null)
  const [createdKey, setCreatedKey] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [deleting, setDeleting] = useState(null)

  async function load() {
    setLoading(true); setError('')
    try {
      const [keys, taskPage] = await Promise.all([api('/api-keys'), api('/tasks?page=1&page_size=100')])
      setRows(keys)
      setTasks(taskPage.items || [])
    } catch (e) {
      setError(e.message || String(e))
    } finally {
      setLoading(false)
    }
  }
  useEffect(() => { load() }, [])
  async function remove(row) {
    await api(`/api-keys/${row.id}`, {method:'DELETE'})
    setDeleting(null)
    load()
  }

  return <Page title="安全 Key 管理" desc="为第三方系统创建调用 Key，并限制它可以查看、执行和读取历史的任务范围。" actions={<button onClick={()=>setEditor({...emptyForm})}><Plus size={16}/>新增 Key</button>}>
    {error && <div className="error">{error}</div>}
    <div className="card"><div className="card-body">{loading ? <FullInlineLoader/> : rows.length ? <div className="table-wrap"><table><thead><tr><th>名称</th><th>前缀</th><th>状态</th><th>授权任务</th><th>最后使用</th><th>操作</th></tr></thead><tbody>{rows.map(row=><tr key={row.id}><td><strong>{row.name}</strong><div className="muted small">{row.description || '无描述'}</div></td><td><code>{row.key_prefix}</code></td><td><span className={`badge ${row.is_active?'success':'danger'}`}>{row.is_active ? '启用' : '停用'}</span></td><td>{row.tasks?.map(t=><span className="pill" key={t.id}>{t.name}</span>)}</td><td>{row.last_used_at || ''}</td><td><div className="actions"><button className="secondary" onClick={()=>setEditor({...row, task_ids: row.tasks?.map(t=>t.id) || []})}>编辑</button><button className="danger" onClick={()=>setDeleting(row)}><Trash2 size={14}/>删除</button></div></td></tr>)}</tbody></table></div> : <Empty text="暂无安全 Key。"/>}</div></div>
    {editor && <ApiKeyModal form={editor} tasks={tasks} onClose={()=>{setEditor(null); load()}} onCreated={setCreatedKey}/>}
    {createdKey && <Modal title="请保存安全 Key" small onClose={()=>setCreatedKey('')} footer={<button onClick={()=>setCreatedKey('')}>我已保存</button>}><div className="notice">Key 只会显示这一次，请保存到第三方系统配置中。</div><pre className="key-box">{createdKey}</pre><div className="muted small">调用时在 HTTP Header 中传入：<code>X-API-Key: {createdKey}</code></div></Modal>}
    {deleting && <ConfirmDialog title="删除安全 Key" message={`确认删除安全 Key「${deleting.name}」？`} detail="删除后，正在使用该 Key 的第三方系统调用会立即失败。" confirmText="删除 Key" onCancel={()=>setDeleting(null)} onConfirm={()=>remove(deleting)}/>}
  </Page>
}

function ApiKeyModal({ form: initial, tasks, onClose, onCreated }) {
  const [form, setForm] = useState(initial)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const isEdit = Boolean(form.id)
  async function save() {
    if (!form.name.trim()) { setError('请填写名称'); return }
    setSaving(true); setError('')
    try {
      const payload = {name: form.name, description: form.description, is_active: form.is_active, task_ids: form.task_ids || []}
      if (isEdit) {
        await api(`/api-keys/${form.id}`, {method:'PUT', body:JSON.stringify(payload)})
      } else {
        const result = await api('/api-keys', {method:'POST', body:JSON.stringify(payload)})
        onCreated(result.key)
      }
      onClose()
    } catch (e) {
      setError(e.message || String(e))
    } finally {
      setSaving(false)
    }
  }
  return <Modal title={isEdit ? `编辑 Key：${form.name}` : '新增安全 Key'} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={save}>{saving ? '保存中...' : '保存'}</button></>}>
    {error && <div className="error">{error}</div>}
    <div className="grid two"><div><Field label="名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})}/></Field><Field label="描述"><textarea value={form.description || ''} onChange={e=>setForm({...form,description:e.target.value})}/></Field><label className="checkbox-pill"><input type="checkbox" checked={form.is_active} onChange={e=>setForm({...form,is_active:e.target.checked})}/>启用</label></div><div className="choice-panel"><Picker title="可操作任务" items={tasks} selected={form.task_ids || []} onChange={ids=>setForm({...form, task_ids:ids})}/></div></div>
  </Modal>
}
