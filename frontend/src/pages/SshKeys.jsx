import React, { useEffect, useState } from 'react'
import { Check, Copy, Plus, RefreshCw, Search, Sparkles, Trash2 } from 'lucide-react'
import { api } from '../api'
import { ConfirmDialog, Empty, Field, Modal, Page, FullInlineLoader, SelectBox } from '../components/ui'

const emptyKey = {name:'', private_key:'', passphrase:'', description:''}

export function SshKeys() {
  const [rows,setRows]=useState([]), [q,setQ]=useState(''), [creating,setCreating]=useState(false), [form,setForm]=useState(emptyKey)
  const [loading,setLoading]=useState(false), [error,setError]=useState(''), [saving,setSaving]=useState(false), [deleting,setDeleting]=useState(null)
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
  async function remove(row){ await api(`/ssh-keys/${row.id}`,{method:'DELETE'}); setDeleting(null); load() }
  return <Page title="密钥管理" desc="集中维护 SSH 私钥，主机可以选择已保存的密钥进行登录。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增密钥</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索密钥名称、指纹..."/><button className="secondary" onClick={load}><RefreshCw size={15}/>刷新</button></div>
      {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
      {loading ? <FullInlineLoader/> : filtered.length ? <div className="table-wrap"><table><thead><tr><th>名称</th><th>公钥</th><th>指纹</th><th>说明</th><th>操作</th></tr></thead><tbody>{filtered.map(row=><tr key={row.id}><td><strong>{row.name}</strong></td><td><PublicKeyCell value={row.public_key}/></td><td>{row.fingerprint || '-'}</td><td>{row.description || '-'}</td><td><button className="danger" onClick={()=>setDeleting(row)}><Trash2 size={14}/>删除</button></td></tr>)}</tbody></table></div> : <Empty text="暂无密钥，点击右上角新增。"/>}
    </div></div>
    {creating && <SshKeyModal form={form} setForm={setForm} error={error} saving={saving} onSave={save} onClose={()=>{setCreating(false); setError('')}}/>}
    {deleting && <ConfirmDialog title="删除 SSH 密钥" message={`确认删除密钥「${deleting.name}」？`} detail="删除后，使用该密钥的主机将无法继续通过它登录。" confirmText="删除密钥" onCancel={()=>setDeleting(null)} onConfirm={()=>remove(deleting)}/>}
  </Page>
}

function PublicKeyCell({ value }) {
  return <div className="public-key-cell"><code className="inline-code public-key-short" title={value}>{shortPublicKey(value)}</code><CopyButton text={value}/></div>
}

function shortPublicKey(value = '') {
  if (!value) return '-'
  if (value.length <= 72) return value
  return `${value.slice(0, 34)}...${value.slice(-24)}`
}

function CopyButton({ text }) {
  const [done, setDone] = useState(false)
  const [failed, setFailed] = useState(false)
  async function copy() {
    const ok = await copyText(text || '')
    setFailed(!ok)
    if (!ok) return
    setDone(true)
    setTimeout(() => setDone(false), 1200)
  }
  return <button className="ghost icon-btn" title={failed ? '复制失败，请手动选择公钥复制' : '复制公钥'} onClick={copy}>{done ? <Check size={15}/> : <Copy size={15}/>}</button>
}

async function copyText(text) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {}
  try {
    const textarea = document.createElement('textarea')
    textarea.value = text
    textarea.setAttribute('readonly', '')
    textarea.style.position = 'fixed'
    textarea.style.top = '-9999px'
    textarea.style.left = '-9999px'
    document.body.appendChild(textarea)
    textarea.focus()
    textarea.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(textarea)
    return ok
  } catch {
    return false
  }
}

function SshKeyModal({ form, setForm, error, saving, onSave, onClose }) {
  const [generated, setGenerated] = useState(null)
  const [keyType, setKeyType] = useState('ed25519')
  async function generate(){
    const row = await api(`/ssh-keys/generate?key_type=${keyType}`, {method:'POST'})
    setForm({...form, private_key: row.private_key})
    setGenerated(row)
  }
  return <Modal title="新增 SSH 密钥" onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button disabled={saving} onClick={onSave}>{saving ? '保存中...' : '保存密钥'}</button></>} small>
    {error && <div className="error" style={{marginBottom:12}}>{error}</div>}
    <Field label="密钥名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})} placeholder="如：生产环境部署密钥"/></Field>
    <div className="toolbar compact-toolbar"><div><strong>私钥内容</strong><div className="muted small">可以粘贴已有私钥，也可以直接生成一对新密钥。</div></div><div className="actions"><div style={{width:150}}><SelectBox value={keyType} onChange={setKeyType} items={[{value:'ed25519', label:'Ed25519'}, {value:'rsa', label:'RSA'}]}/></div><button className="secondary" onClick={generate}><Sparkles size={15}/>生成密钥</button></div></div>
    <Field label="私钥内容"><textarea className="compact-textarea" value={form.private_key} onChange={e=>setForm({...form,private_key:e.target.value})} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"/></Field>
    {generated && <div className="notice" style={{marginBottom:12}}><div style={{width:'100%'}}><div className="toolbar compact-toolbar"><strong>生成的公钥（{generated.type === 'rsa' ? 'RSA' : 'Ed25519'}）</strong><CopyButton text={generated.public_key}/></div><div className="small" style={{overflowWrap:'anywhere'}}>{generated.public_key}</div><div className="muted small">{generated.fingerprint}</div></div></div>}
    <Field label="私钥密码"><input type="password" value={form.passphrase} onChange={e=>setForm({...form,passphrase:e.target.value})} placeholder="没有可留空"/></Field>
    <Field label="说明"><textarea className="compact-textarea" value={form.description} onChange={e=>setForm({...form,description:e.target.value})}/></Field>
  </Modal>
}
