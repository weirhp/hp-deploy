import React, { useEffect, useState } from 'react'
import { KeyRound, Plus, RefreshCw, Search, Sparkles, Trash2 } from 'lucide-react'
import { api } from '../api'
import { Empty, Field, Modal, Page, FullInlineLoader } from '../components/ui'

const emptyKey = {name:'', private_key:'', passphrase:'', description:''}

export function SshKeys() {
  const [rows,setRows]=useState([]), [q,setQ]=useState(''), [creating,setCreating]=useState(false), [form,setForm]=useState(emptyKey)
  const [loading,setLoading]=useState(false), [error,setError]=useState(''), [saving,setSaving]=useState(false)
  async function load(){ setLoading(true); setError(''); try{ setRows(await api('/ssh-keys')) } catch(e){ setError(e.message || String(e)) } finally{ setLoading(false) } }
  useEffect(()=>{load()},[])
  const filtered = rows.filter(row => !q || [row.name,row.fingerprint,row.description].some(v => (v || '').toLowerCase().includes(q.toLowerCase())))
  async function save(){
    if (!form.name.trim()) { setError('请填写密钥名称'); return }
    if (!form.private_key.trim()) { setError('请填写私钥内容'); return }
    setSaving(true); setError('')
    try { await api('/ssh-keys',{method:'POST',body:JSON.stringify({...form,name:form.name.trim()})}); setForm(emptyKey); setCreating(false); await load() }
    catch(e){ setError(e.message || String(e)) }
    finally{ setSaving(false) }
  }
  async function remove(row){ if(!confirm(`确认删除密钥 ${row.name}？`)) return; await api(`/ssh-keys/${row.id}`,{method:'DELETE'}); load() }
  return <Page title="密钥管理" desc="集中维护 SSH 私钥，主机可以选择已保存的密钥进行登录。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增密钥</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索密钥名称、指纹..."/><button className="secondary" onClick={load}><RefreshCw size={15}/>刷新</button></div>
      {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
      {loading ? <FullInlineLoader/> : filtered.length ? <div className="table-wrap"><table><thead><tr><th>名称</th><th>公钥</th><th>指纹</th><th>说明</th><th>操作</th></tr></thead><tbody>{filtered.map(row=><tr key={row.id}><td><strong>{row.name}</strong></td><td><code className="inline-code">{row.public_key}</code></td><td>{row.fingerprint || '-'}</td><td>{row.description || '-'}</td><td><button className="danger" onClick={()=>remove(row)}><Trash2 size={14}/>删除</button></td></tr>)}</tbody></table></div> : <Empty text="暂无密钥，点击右上角新增。"/>}
    </div></div>
    {creating && <SshKeyModal form={form} setForm={setForm} error={error} saving={saving} onSave={save} onClose={()=>{setCreating(false); setError('')}}/>}
  </Page>
}

function SshKeyModal({ form, setForm, error, saving, onSave, onClose }) {
  const [generated, setGenerated] = useState(null)
  async function generate(){
    const row = await api('/ssh-keys/generate', {method:'POST'})
    setForm({...form, private_key: row.private_key})
    setGenerated(row)
  }
  return <Modal title="新增 SSH 密钥" onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={onSave}>{saving ? '保存中...' : '保存密钥'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <Field label="密钥名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})} placeholder="如：生产环境部署密钥"/></Field>
    <div className="toolbar compact-toolbar"><div><strong>私钥内容</strong><div className="muted small">可以粘贴已有私钥，也可以直接生成一对新密钥。</div></div><button className="secondary" onClick={generate}><Sparkles size={15}/>生成密钥</button></div>
    <Field label="私钥内容"><textarea className="compact-textarea" value={form.private_key} onChange={e=>setForm({...form,private_key:e.target.value})} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"/></Field>
    {generated && <div className="notice" style={{marginBottom:12}}><div><strong>生成的公钥</strong><div className="small" style={{overflowWrap:'anywhere'}}>{generated.public_key}</div><div className="muted small">{generated.fingerprint}</div></div></div>}
    <Field label="私钥密码"><input type="password" value={form.passphrase} onChange={e=>setForm({...form,passphrase:e.target.value})} placeholder="没有可留空"/></Field>
    <Field label="说明"><textarea className="compact-textarea" value={form.description} onChange={e=>setForm({...form,description:e.target.value})}/></Field>
  </Modal>
}
