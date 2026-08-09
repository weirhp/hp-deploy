import React, { useEffect, useRef, useState } from 'react'
import Editor from '@monaco-editor/react'
import { Activity, FileCode2, FileImage, FileText, Folder, FolderOpen, GripVertical, Loader2, Minus, Plus, RefreshCw, Save, Search, Settings, TerminalSquare, Trash2, Upload, X } from 'lucide-react'
import { Terminal } from 'xterm'
import { FitAddon } from '@xterm/addon-fit'
import { API_BASE, api, getToken, wsUrl } from '../api'
import { useAsync } from '../hooks/useAsync'
import { CheckItem, ConfirmDialog, Empty, Field, Modal, Page, FullInlineLoader, SelectBox } from '../components/ui'
import { isTouchNavigation } from '../utils/responsive'

export function Hosts({ onOpenFiles, onOpenTerminal }) {
  const emptyHost = {name:'',address:'',port:22,username:'',auth_type:'password',credential_id:'',password:'',private_key:'',is_bastion:false,bastion_host_id:'',description:''}
  const [rows,setRows]=useState([]), [keys,setKeys]=useState([]), [q,setQ]=useState(''), [form,setForm]=useState(emptyHost), [creating,setCreating]=useState(false), [editing,setEditing]=useState(null), [message,setMessage]=useState('')
  const [deleting,setDeleting]=useState(null)
  const { loading, error, run } = useAsync(async()=>{setRows(await api('/hosts')); setKeys(await api('/ssh-keys'))})
  useEffect(() => { run() }, [])
  const filtered = rows.filter(h => !q || [h.name,h.address,h.username,h.description].some(v => (v || '').toLowerCase().includes(q.toLowerCase())))
  async function saveHost(){
    if (form.auth_type === 'key' && !form.credential_id) { setMessage('请选择 SSH 密钥'); return }
    const payload = {
      ...form,
      credential_id: form.auth_type === 'key' && form.credential_id ? Number(form.credential_id) : null,
      bastion_host_id: form.is_bastion || !form.bastion_host_id ? null : Number(form.bastion_host_id),
    }
    if (editing && !payload.password) delete payload.password
    if (editing && !payload.private_key) delete payload.private_key
    await api(editing ? `/hosts/${editing.id}` : '/hosts',{method:editing ? 'PUT' : 'POST',body:JSON.stringify(payload)})
    setForm(emptyHost); setCreating(false); setEditing(null); run()
  }
  async function test(h){ setMessage(`正在测试 ${h.name}...`); const r=await api(`/hosts/${h.id}/test`,{method:'POST'}); setMessage(`${h.name}: ${r.ok ? '连接成功' : '连接失败'} ${r.stderr || r.stdout || ''}`) }
  async function deleteHost(h){
    try {
      await api(`/hosts/${h.id}`, {method:'DELETE'})
      setDeleting(null)
      setMessage(`主机「${h.name}」已删除`)
      await run()
    } catch(e) {
      setMessage(e.message || String(e))
    }
  }
  function startEdit(h){ setEditing(h); setForm({...emptyHost, ...h, credential_id:h.credential_id || '', bastion_host_id:h.bastion_host_id || '', password:'', private_key:''}) }
  return <Page title="主机管理" desc="搜索、管理 SSH 主机，打开 Web 终端并在线查看编辑系统文件。" actions={<button onClick={()=>setCreating(true)}><Plus size={15}/>新增主机</button>}>
    <div className="card"><div className="card-body">
      <div className="searchbar"><Search size={18} className="muted"/><input value={q} onChange={e=>setQ(e.target.value)} placeholder="搜索主机名称、地址、SSH 用户..."/><button className="secondary" onClick={run}><RefreshCw size={15}/>刷新</button></div>
      {message && <div className="notice" style={{marginBottom:12}}>{message}</div>}{error && <div className="error">{error}</div>}
      {loading ? <FullInlineLoader/> : filtered.length ? <div className="table-wrap"><table><thead><tr><th>主机</th><th>地址</th><th>认证</th><th>连接</th><th>操作</th></tr></thead><tbody>{filtered.map(h=><tr key={h.id}><td><strong>{h.name}</strong><div className="muted small">{h.description||'无描述'}</div></td><td>{h.username}@{h.address}:{h.port}</td><td><span className="badge">{h.auth_type === 'key' ? '密钥' : '密码'}</span>{h.credential && <div className="muted small">{h.credential.name}</div>}</td><td>{h.is_bastion ? <span className="badge success">堡垒机</span> : h.bastion_host ? <><span className="badge warning">经堡垒机</span><div className="muted small">{h.bastion_host.name}</div></> : <span className="muted small">直连</span>}</td><td><div className="actions"><button className="secondary" onClick={()=>test(h)}><Activity size={15}/>测试</button><button className="ghost" onClick={()=>startEdit(h)}><Settings size={15}/>编辑</button><button onClick={()=>onOpenTerminal(h)}><TerminalSquare size={15}/>打开终端</button><button className="ghost" onClick={()=>onOpenFiles(h)}><FileCode2 size={15}/>系统文件</button><button className="ghost danger-text" onClick={()=>setDeleting(h)}><Trash2 size={15}/>删除</button></div></td></tr>)}</tbody></table></div> : <Empty text="暂无主机，点击右上角新增主机。"/>}
    </div></div>
    {(creating || editing) && <HostEditModal form={form} setForm={setForm} keys={keys} hosts={rows} editing={Boolean(editing)} onSave={saveHost} onClose={()=>{setCreating(false); setEditing(null); setForm(emptyHost)}}/>}
    {deleting && <ConfirmDialog title="删除主机" message={`确认删除主机「${deleting.name}」？`} detail="主机的任务绑定和该主机的历史执行明细将一并移除，此操作无法撤销。" confirmText="删除主机" onCancel={()=>setDeleting(null)} onConfirm={()=>deleteHost(deleting)}/>}
  </Page>
}

function HostEditModal({ form, setForm, keys, hosts, editing, onSave, onClose }) {
  const bastionOptions = hosts.filter(h => h.is_bastion && h.id !== form.id && !h.bastion_host_id).map(h=>({value:h.id, label:`${h.name} (${h.username}@${h.address})`}))
  return <Modal title={editing ? `编辑主机：${form.name}` : '新增主机'} onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button onClick={onSave}>保存主机</button></>} small>
    <div className="form-row"><Field label="主机名称"><input value={form.name} onChange={e=>setForm({...form,name:e.target.value})}/></Field><Field label="IP / 域名"><input value={form.address} onChange={e=>setForm({...form,address:e.target.value})}/></Field></div>
    <div className="form-row"><Field label="端口"><input type="number" value={form.port} onChange={e=>setForm({...form,port:+e.target.value})}/></Field><Field label="SSH 用户"><input value={form.username} onChange={e=>setForm({...form,username:e.target.value})}/></Field></div>
    <div className="field"><label>认证方式</label><SelectBox value={form.auth_type} onChange={v=>setForm({...form,auth_type:v})} items={[{value:'password', label:'密码'}, {value:'key', label:'密钥'}]}/></div>
    {form.auth_type === 'password' ? <Field label="密码"><textarea value={form.password} onChange={e=>setForm({...form,password:e.target.value})} placeholder={editing ? '留空表示不修改' : ''}/></Field> : <div className="field"><label>SSH 密钥</label><SelectBox value={form.credential_id || ''} onChange={v=>setForm({...form,credential_id:v ? +v : ''})} placeholder="请选择密钥" items={keys.map(k=>({value:k.id, label:k.name}))}/></div>}
    <div className="choice-panel host-route-panel">
      <CheckItem checked={Boolean(form.is_bastion)} onCheckedChange={checked=>setForm({...form,is_bastion:Boolean(checked),bastion_host_id:''})}>这台主机可作为堡垒机</CheckItem>
      {!form.is_bastion && <div className="field"><label>通过堡垒机连接</label><SelectBox value={form.bastion_host_id || ''} onChange={v=>setForm({...form,bastion_host_id:v ? +v : ''})} placeholder="不使用堡垒机" items={bastionOptions}/></div>}
      {form.is_bastion && <div className="muted small">堡垒机作为连接入口，第一版不支持再配置上级堡垒机。</div>}
    </div>
    <Field label="描述"><textarea value={form.description} onChange={e=>setForm({...form,description:e.target.value})}/></Field>
  </Modal>
}

export function HostFilesModal({ host, minimized, zIndex, onClose, onMinimize }) {
  const [itemsByPath,setItemsByPath]=useState({}), [collapsedPaths,setCollapsedPaths]=useState(new Set()), [selected,setSelected]=useState(null), [content,setContent]=useState(''), [previewUrl,setPreviewUrl]=useState(''), [viewMode,setViewMode]=useState('text'), [message,setMessage]=useState(''), [dirLoadingPath,setDirLoadingPath]=useState(''), [fileLoading,setFileLoading]=useState(false), [uploading,setUploading]=useState(false), [pathInput,setPathInput]=useState('/'), [currentDir,setCurrentDir]=useState('/'), [fileMenuOpen,setFileMenuOpen]=useState(false), [confirmDelete,setConfirmDelete]=useState(false)
  const editorRef = useRef(null)
  const fileMenuRef = useRef(null)
  const uploadInputRef = useRef(null)
  useEffect(()=>{loadDir('/')},[])
  useEffect(()=>{
    return () => { if(previewUrl?.startsWith('blob:')) URL.revokeObjectURL(previewUrl) }
  },[previewUrl])
  useEffect(()=>{
    if(!fileMenuOpen) return
    function closeMenu(e){ if(!fileMenuRef.current?.contains(e.target)) setFileMenuOpen(false) }
    document.addEventListener('pointerdown', closeMenu)
    return ()=>document.removeEventListener('pointerdown', closeMenu)
  },[fileMenuOpen])
  async function loadDir(path){ const target = path || '/'; setDirLoadingPath(target); setMessage(''); try{ const rows = await api(`/hosts/${host.id}/files/list?path=${encodeURIComponent(target)}`); setItemsByPath(v=>({...v,[target]:rows})); setCollapsedPaths(v=>{ const next = new Set(v); next.delete(target); return next }); setPathInput(target); setCurrentDir(target) } catch(e){ setMessage(e.message || String(e)) } finally{ setDirLoadingPath('') } }
  async function openPath(){ const path = pathInput.trim() || '/'; if(isImagePath(path)){ await openImage({name:path.split('/').pop() || '/', path, type:'file'}); return } setFileLoading(true); try{ const r = await api(`/hosts/${host.id}/files/read?path=${encodeURIComponent(path)}`); setSelected({name:path.split('/').pop() || '/', path, type:'file', size:r.size}); setViewMode('text'); setPreviewUrl(''); setContent(r.content); editorRef.current?.setScrollTop(0); editorRef.current?.setPosition({lineNumber:1,column:1}) } catch { await loadDir(path) } finally { setFileLoading(false) } }
  async function toggleDir(item){ setPathInput(item.path); if(itemsByPath[item.path] && !collapsedPaths.has(item.path)){ setCollapsedPaths(v=>new Set(v).add(item.path)); return } setCollapsedPaths(v=>{ const next = new Set(v); next.delete(item.path); return next }); await loadDir(item.path) }
  async function openItem(item){ if(item.type === 'dir'){ setPathInput(item.path); if(isTouchNavigation()) await toggleDir(item); return } if(item.type !== 'file'){ setMessage('该类型文件暂不支持在线查看'); return } if(isImagePath(item.path)){ await openImage(item); return } setSelected(item); setPathInput(item.path); setMessage(''); setFileLoading(true); try{ const r = await api(`/hosts/${host.id}/files/read?path=${encodeURIComponent(item.path)}`); setViewMode('text'); setPreviewUrl(''); setContent(r.content); editorRef.current?.setScrollTop(0); editorRef.current?.setPosition({lineNumber:1,column:1}) } catch(e){ setContent(''); setPreviewUrl(''); setMessage(e.message || String(e)) } finally { setFileLoading(false) } }
  async function saveFile(){ if(!selected) return; await api(`/hosts/${host.id}/files/write?path=${encodeURIComponent(selected.path)}`,{method:'PUT',body:JSON.stringify({content})}); setMessage('保存成功') }
  async function deleteFile(){ if(!selected) return; await api(`/hosts/${host.id}/files?path=${encodeURIComponent(selected.path)}`,{method:'DELETE'}); setConfirmDelete(false); setMessage('删除成功'); const parent = parentPath(selected.path); setSelected(null); setContent(''); setPreviewUrl(''); setViewMode('text'); setPathInput(parent); await loadDir(parent) }
  async function uploadFiles(e){
    const files = Array.from(e.target.files || [])
    e.target.value = ''
    if(!files.length) return
    const target = currentDir || '/'
    const form = new FormData()
    files.forEach(file => form.append('files', file))
    setUploading(true)
    setMessage(`正在上传 ${files.length} 个文件到 ${target}...`)
    try {
      const r = await api(`/hosts/${host.id}/files/upload?path=${encodeURIComponent(target)}`, {method:'POST', body:form})
      setMessage(`已上传 ${r.files?.length || files.length} 个文件到 ${target}`)
      await loadDir(target)
    } catch(e) {
      setMessage(e.message || String(e))
    } finally {
      setUploading(false)
    }
  }
  async function openImage(item){
    setSelected(item)
    setPathInput(item.path)
    setContent('')
    setViewMode('image')
    setMessage('')
    setPreviewUrl('')
    setFileLoading(true)
    try {
      const res = await fetch(`${API_BASE}/hosts/${host.id}/files/image?path=${encodeURIComponent(item.path)}`, {headers:{Authorization:`Bearer ${getToken()}`}})
      if(!res.ok) {
        let detail = await res.text()
        try { detail = JSON.parse(detail).detail || detail } catch {}
        throw new Error(detail || `HTTP ${res.status}`)
      }
      const blob = await res.blob()
      setPreviewUrl(URL.createObjectURL(blob))
    } catch(e) {
      setMessage(e.message || String(e))
    } finally {
      setFileLoading(false)
    }
  }
  function parentPath(path){ const parts = path.split('/').filter(Boolean); parts.pop(); return '/' + parts.join('/') }
  function isImagePath(path){ return /\.(apng|avif|bmp|gif|ico|jpe?g|png|svg|webp)$/i.test(path || '') }
  function language(path){ const ext = path?.split('.').pop()?.toLowerCase(); return ({js:'javascript',jsx:'javascript',ts:'typescript',tsx:'typescript',sh:'shell',bash:'shell',json:'json',yml:'yaml',yaml:'yaml',html:'html',css:'css',md:'markdown',xml:'xml',sql:'sql'}[ext] || 'plaintext') }
  function renderTree(path='/') {
    const rows = itemsByPath[path] || []
    return <div className="tree-list">{rows.map(item=>{
      const dirOpen = item.type === 'dir' && itemsByPath[item.path] && !collapsedPaths.has(item.path)
      return <div key={item.path}><button className={`tree-item ${selected?.path===item.path?'active':''}`} onClick={()=>openItem(item)} onDoubleClick={()=>item.type==='dir'&&!isTouchNavigation()&&toggleDir(item)}><span className="tree-name">{item.type==='dir' ? (dirOpen ? <FolderOpen size={15}/> : <Folder size={15}/>) : isImagePath(item.path) ? <FileImage size={15}/> : <FileText size={15}/>}<span>{item.name}</span>{dirLoadingPath===item.path && <Loader2 className="tree-spinner" size={13}/>}</span><span className="muted small">{item.type==='file'?`${item.size} bytes`:''}</span></button>{dirOpen && <div className="tree-child">{renderTree(item.path)}</div>}</div>
    })}</div>
  }
  const busy = Boolean(dirLoadingPath) || fileLoading || uploading
  return <>
    <div className={`fullscreen-window ${minimized ? 'minimized' : ''}`} style={{zIndex}}>
      <div className="fullscreen-titlebar"><div><strong>系统文件 - {host.name}</strong><div className="muted small">{selected?.path || '浏览远程主机文件系统'}</div></div><div className="actions"><button className="ghost icon-btn" title="最小化" onClick={onMinimize}><Minus size={16}/></button><button className="ghost icon-btn" title="关闭" onClick={onClose}><X size={16}/></button></div></div>
      <div className="file-manager fullscreen-file-manager">
        <aside className="file-tree"><div className="sticky-tools"><div className="path-row"><input value={pathInput} onChange={e=>setPathInput(e.target.value)} onKeyDown={e=>{if(e.key==='Enter')openPath()}} placeholder="输入文件或目录路径，如 /etc/hosts"/><button className="icon-btn" title="打开路径" disabled={busy} onClick={openPath}>{fileLoading ? <Loader2 className="tree-spinner" size={15}/> : <FolderOpen size={15}/>}</button><button className="icon-btn ghost" title="刷新目录" disabled={Boolean(dirLoadingPath)} onClick={()=>loadDir(pathInput || '/')}>{dirLoadingPath ? <Loader2 className="tree-spinner" size={14}/> : <RefreshCw size={14}/>}</button></div></div><div className="tree-scroll">{renderTree('/')}</div></aside>
        <section className="file-editor"><div className="editor-toolbar"><div className="path-row"><input value={pathInput} onChange={e=>setPathInput(e.target.value)} onKeyDown={e=>{if(e.key==='Enter')openPath()}} placeholder="手动输入文件路径后回车打开"/></div><div className="file-action-row"><input ref={uploadInputRef} className="sr-only" type="file" multiple onChange={uploadFiles}/><button className="icon-btn" title={`上传文件到 ${currentDir}`} disabled={busy} onClick={()=>uploadInputRef.current?.click()}>{uploading ? <Loader2 className="tree-spinner" size={15}/> : <Upload size={15}/>}</button><button className="icon-btn" title="打开" disabled={busy} onClick={openPath}>{fileLoading ? <Loader2 className="tree-spinner" size={15}/> : <FolderOpen size={15}/>}</button><button className="icon-btn" title="保存" disabled={!selected || viewMode !== 'text' || fileLoading || uploading} onClick={saveFile}><Save size={15}/></button><div className="file-menu-wrap" ref={fileMenuRef}><button className="icon-btn ghost" title="文件设置" disabled={fileLoading || uploading} onClick={()=>setFileMenuOpen(v=>!v)}><Settings size={15}/></button>{fileMenuOpen && <div className="file-menu"><button className="ghost danger-text" disabled={!selected} onClick={()=>{setConfirmDelete(true); setFileMenuOpen(false)}}><Trash2 size={15}/>删除文件</button></div>}</div></div></div>{message && <div className="notice file-notice">{message}</div>}{viewMode === 'image' ? <div className="image-preview-wrap">{fileLoading && <div className="editor-loading"><Loader2 className="tree-spinner" size={18}/>正在打开图片...</div>}{previewUrl ? <img className="image-preview" src={previewUrl} alt={selected?.name || '图片预览'} onError={()=>setMessage('图片加载失败，可能文件过大、格式不支持或权限不足。')}/> : <Empty text="请选择图片文件。"/>}</div> : <div className="monaco-wrap fullscreen-monaco">{fileLoading && <div className="editor-loading"><Loader2 className="tree-spinner" size={18}/>正在打开文件...</div>}<Editor theme="vs-dark" language={language(selected?.path)} value={content} onMount={editor=>{editorRef.current=editor}} onChange={v=>setContent(v || '')} options={{fontSize:14,minimap:{enabled:false},wordWrap:'on',automaticLayout:true,scrollBeyondLastLine:false}}/></div>}</section>
      </div>
    </div>
    {confirmDelete && <ConfirmDialog zIndex={(zIndex || 80) + 1} title="删除文件" message="确认删除这个远程文件？" detail={selected?.path} confirmText="删除文件" onCancel={()=>setConfirmDelete(false)} onConfirm={deleteFile}/>}
  </>
}

export function TerminalWindow({ host, minimized, zIndex, onClose, onMinimize }) {
  const ref = useRef(null)
  const termRef = useRef(null)
  const wsRef = useRef(null)
  const [state, setState] = useState('connecting')
  useEffect(()=>{
    let term, fit, ws, resizeObserver, resizeFrame=0, disposed=false
    const timer=setTimeout(()=>{
      if(disposed) return
      if(!ref.current){ setState('error'); return }
      term=new Terminal({cursorBlink:true, fontSize:isTouchNavigation()?13:14, theme:{background:'#000000', foreground:'#d1fae5'}})
      fit=new FitAddon()
      term.loadAddon(fit)
      term.open(ref.current)
      term.focus()
      fit.fit()
      termRef.current = term
      ws=new WebSocket(wsUrl(`/ws/hosts/${host.id}/terminal`))
      wsRef.current = ws
      const resize=()=> {
        if(!fit || !term || disposed) return
        try { fit.fit() } catch { return }
        if(ws?.readyState===1 && term.cols > 0 && term.rows > 0) {
          ws.send(JSON.stringify({type:'resize',cols:term.cols,rows:term.rows}))
        }
      }
      const scheduleResize=()=> {
        if(resizeFrame) cancelAnimationFrame(resizeFrame)
        resizeFrame=requestAnimationFrame(()=> {
          resizeFrame=0
          resize()
        })
      }
      ws.onopen=()=>{
        setState('connected')
        scheduleResize()
      }
      ws.onclose=()=>setState('closed')
      ws.onerror=()=>setState('error')
      ws.onmessage=e=>term.write(e.data)
      term.onData(d=>ws.readyState===1&&ws.send(JSON.stringify({type:'input',data:d})))
      window.addEventListener('resize',scheduleResize)
      if(window.ResizeObserver) {
        resizeObserver=new ResizeObserver(scheduleResize)
        resizeObserver.observe(ref.current)
      }
      setTimeout(scheduleResize,100)
      setTimeout(scheduleResize,300)
      term._hpResize=scheduleResize
    },0)
    return()=>{
      disposed=true
      clearTimeout(timer)
      if(resizeFrame) cancelAnimationFrame(resizeFrame)
      if(resizeObserver) resizeObserver.disconnect()
      if(term?._hpResize) window.removeEventListener('resize',term._hpResize)
      if(ws) ws.close()
      if(term) term.dispose()
      termRef.current = null
      wsRef.current = null
    }
  },[host.id])
  function sendKey(data) {
    const ws = wsRef.current
    if (ws?.readyState === 1) ws.send(JSON.stringify({type:'input', data}))
    termRef.current?.focus()
  }
  return <div className={`fullscreen-window ${minimized ? 'minimized' : ''}`} style={{zIndex}}>
    <div className="fullscreen-titlebar"><div><strong>SSH 终端 - {host.name}</strong><div className="muted small">{host.username}@{host.address}:{host.port}</div></div><div className="actions"><span className={`badge ${state==='connected'?'success':state==='error'?'danger':'warning'}`}>{state}</span><button className="ghost icon-btn" title="最小化" onClick={onMinimize}><Minus size={16}/></button><button className="ghost icon-btn" title="关闭" onClick={onClose}><X size={16}/></button></div></div>
    <div className="terminal-fullscreen-wrap">
      <div className="terminal-fit-area" ref={ref}/>
    </div>
    <ShellVirtualKeyboard disabled={state !== 'connected'} onSend={sendKey}/>
  </div>
}

function ShellVirtualKeyboard({ disabled, onSend }) {
  const [open, setOpen] = useState(false)
  const dragRef = useRef(null)
  const [pos, setPos] = useState(() => readShellKeyboardPos())
  const keys = [
    ['Esc', '\x1b'], ['Tab', '\t'], ['Ctrl+C', '\x03'], ['Ctrl+D', '\x04'],
    ['Home', '\x1b[H'], ['End', '\x1b[F'], ['PgUp', '\x1b[5~'], ['PgDn', '\x1b[6~'],
    ['←', '\x1b[D'], ['↑', '\x1b[A'], ['↓', '\x1b[B'], ['→', '\x1b[C'],
    ['Backspace', '\x7f'], ['Enter', '\r'], ['/', '/'], ['~', '~'],
  ]
  useEffect(() => {
    setPos(p => clampShellKeyboardPos(p))
  }, [open])
  function startDrag(e) {
    e.preventDefault()
    const start = {x:e.clientX, y:e.clientY, pos}
    dragRef.current = start
    function move(ev) {
      const next = clampShellKeyboardPos({x:start.pos.x + ev.clientX - start.x, y:start.pos.y + ev.clientY - start.y})
      setPos(next)
    }
    function up(ev) {
      move(ev)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      dragRef.current = null
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }
  useEffect(() => {
    localStorage.setItem('hp_shell_keyboard_pos', JSON.stringify(pos))
  }, [pos])
  return <div className={`mobile-shell-keys ${open ? 'open' : ''}`} style={{left:pos.x, top:pos.y}} aria-label="Shell 虚拟功能键">
    {!open && <button className="shell-key-toggle" type="button" onClick={()=>setOpen(true)}>功能键</button>}
    {open && <div className="shell-key-panel">
      <div className="shell-key-head"><button className="ghost icon-btn shell-key-drag" type="button" title="拖动位置" onPointerDown={startDrag}><GripVertical size={15}/></button><strong>Shell 功能键</strong><button className="ghost" type="button" onClick={()=>setOpen(false)}>收起</button></div>
      {keys.map(([label, value]) => <button key={label} className="secondary shell-key" disabled={disabled} onPointerDown={e=>{ e.preventDefault(); if (!disabled) onSend(value) }}>{label}</button>)}
    </div>}
  </div>
}

function readShellKeyboardPos() {
  try {
    const saved = JSON.parse(localStorage.getItem('hp_shell_keyboard_pos') || 'null')
    if (saved && Number.isFinite(saved.x) && Number.isFinite(saved.y)) return clampShellKeyboardPos(saved)
  } catch {}
  return clampShellKeyboardPos({x: window.innerWidth - 112, y: window.innerHeight - 130})
}

function clampShellKeyboardPos(pos) {
  const panelWidth = Math.min(360, Math.max(240, window.innerWidth - 20))
  const width = panelWidth
  const height = 172
  return {
    x: Math.max(10, Math.min(pos.x, window.innerWidth - width - 10)),
    y: Math.max(10, Math.min(pos.y, window.innerHeight - height - 10)),
  }
}
