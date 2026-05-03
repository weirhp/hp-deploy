import React, { useEffect, useState } from 'react'
import { BellRing, Boxes, ClipboardList, FileCode2, Gauge, HeartPulse, History, KeyRound, LogOut, ScrollText, Server, Settings, ShieldCheck, SlidersHorizontal, TerminalSquare, UsersRound, X } from 'lucide-react'
import { api, clearToken, getToken } from './api'
import { ErrorBoundary } from './components/ErrorBoundary'
import { Field, FullLoader, Modal } from './components/ui'
import { Audit } from './pages/Audit'
import { ApiKeys } from './pages/ApiKeys'
import { Groups } from './pages/Groups'
import { HealthChecks } from './pages/HealthChecks'
import { HostFilesModal, Hosts, TerminalWindow } from './pages/Hosts'
import { Login } from './pages/Login'
import { Notifications } from './pages/Notifications'
import { Overview } from './pages/Overview'
import { SshKeys } from './pages/SshKeys'
import { SystemSettings } from './pages/SystemSettings'
import { TaskHistoryWindow, TaskLogsWindow, Tasks } from './pages/Tasks'
import { Users } from './pages/Users'

const ROUTES = {
  overview: '/overview',
  tasks: '/tasks',
  hosts: '/hosts',
  'health-checks': '/health-checks',
  'ssh-keys': '/ssh-keys',
  notifications: '/notifications',
  'api-keys': '/api-keys',
  users: '/users',
  groups: '/groups',
  audit: '/audit',
  settings: '/settings',
}

const PAGE_BY_ROUTE = Object.fromEntries(Object.entries(ROUTES).map(([page, path]) => [path, page]))

function normalizePath(pathname) {
  if (!pathname || pathname === '/' || pathname === '/index.html') return '/'
  return pathname.replace(/\/+$/, '') || '/'
}

function pageFromLocation() {
  const path = normalizePath(window.location.pathname)
  return path === '/' ? 'overview' : PAGE_BY_ROUTE[path] || null
}

function pathForPage(page) {
  return ROUTES[page] || ROUTES.overview
}

function labelResponsiveTables(root = document) {
  root.querySelectorAll('.table-wrap table').forEach(table => {
    const labels = Array.from(table.querySelectorAll('thead th')).map(th => th.textContent?.trim() || '')
    table.querySelectorAll('tbody tr').forEach(row => {
      Array.from(row.children).forEach((cell, index) => {
        if (labels[index]) cell.setAttribute('data-label', labels[index])
      })
    })
  })
}

export function App() {
  const [user, setUser] = useState(null)
  const [page, setPage] = useState(() => pageFromLocation() || 'overview')
  const [booting, setBooting] = useState(true)
  const [fileWindows, setFileWindows] = useState([])
  const [terminalWindows, setTerminalWindows] = useState([])
  const [taskLogWindows, setTaskLogWindows] = useState([])
  const [taskHistoryWindows, setTaskHistoryWindows] = useState([])
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const zIndexRef = React.useRef(100)
  const settingsRef = React.useRef(null)
  useEffect(() => {
    if (!getToken()) { setBooting(false); return }
    api('/auth/me').then(setUser).catch(() => clearToken()).finally(() => setBooting(false))
  }, [])
  useEffect(() => {
    function syncRoute() {
      setPage(pageFromLocation() || 'overview')
    }
    window.addEventListener('popstate', syncRoute)
    return () => window.removeEventListener('popstate', syncRoute)
  }, [])
  useEffect(() => {
    labelResponsiveTables()
    const observer = new MutationObserver(() => labelResponsiveTables())
    observer.observe(document.body, {childList:true, subtree:true})
    return () => observer.disconnect()
  }, [])
  useEffect(() => {
    if (!settingsOpen) return
    function closeMenu(e) {
      if (!settingsRef.current?.contains(e.target)) setSettingsOpen(false)
    }
    document.addEventListener('pointerdown', closeMenu)
    return () => document.removeEventListener('pointerdown', closeMenu)
  }, [settingsOpen])
  const admin = user?.role === 'admin'
  const nav = [
    ['overview', '系统概览', Gauge, true],
    ['tasks', '任务中心', ClipboardList, true],
    ['hosts', '主机终端', Server, admin],
    ['health-checks', '健康检查', HeartPulse, admin],
    ['ssh-keys', '密钥管理', KeyRound, admin],
    ['notifications', '通知管理', BellRing, admin],
    ['api-keys', '安全Key', ShieldCheck, admin],
    ['users', '用户管理', UsersRound, admin],
    ['groups', '任务分组', Boxes, admin],
    ['audit', '审计日志', ShieldCheck, admin],
    ['settings', '系统设置', SlidersHorizontal, admin],
  ].filter(x => x[3])
  function writeRoute(nextPage, replace = false) {
    const nextPath = pathForPage(nextPage)
    if (normalizePath(window.location.pathname) === nextPath) return
    window.history[replace ? 'replaceState' : 'pushState']({page: nextPage}, '', nextPath)
  }
  function navigate(nextPage, replace = false) {
    writeRoute(nextPage, replace)
    setPage(nextPage)
  }
  useEffect(() => {
    if (!user || !nav.length) return
    const allowed = nav.some(([id]) => id === page)
    if (!allowed) {
      navigate(nav[0][0], true)
      return
    }
    writeRoute(page, true)
  }, [user, page])
  if (booting) return <FullLoader text="正在进入 HP-Deploy..." />
  if (!user) return <Login onLogin={setUser} />
  function nextZ(){ zIndexRef.current += 1; return zIndexRef.current }
  function openFiles(host){ const zIndex = nextZ(); setFileWindows(windows => windows.some(w => w.host.id === host.id) ? windows.map(w => w.host.id === host.id ? {...w,minimized:false,zIndex} : {...w,minimized:true}) : [...windows.map(w => ({...w,minimized:true})), {host,minimized:false,zIndex}]) }
  function minimizeFiles(hostId){ setFileWindows(windows => windows.map(w => w.host.id === hostId ? {...w,minimized:true} : w)) }
  function restoreFiles(hostId){ const zIndex = nextZ(); setFileWindows(windows => windows.map(w => w.host.id === hostId ? {...w,minimized:false,zIndex} : w)) }
  function closeFiles(hostId){ setFileWindows(windows => windows.filter(w => w.host.id !== hostId)) }
  function openTerminal(host){ const zIndex = nextZ(); setTerminalWindows(windows => windows.some(w => w.host.id === host.id) ? windows.map(w => w.host.id === host.id ? {...w,minimized:false,zIndex} : {...w,minimized:true}) : [...windows.map(w => ({...w,minimized:true})), {host,minimized:false,zIndex}]) }
  function minimizeTerminal(hostId){ setTerminalWindows(windows => windows.map(w => w.host.id === hostId ? {...w,minimized:true} : w)) }
  function restoreTerminal(hostId){ const zIndex = nextZ(); setTerminalWindows(windows => windows.map(w => w.host.id === hostId ? {...w,minimized:false,zIndex} : w)) }
  function closeTerminal(hostId){ setTerminalWindows(windows => windows.filter(w => w.host.id !== hostId)) }
  function openTaskLogs(task){ const zIndex = nextZ(); setTaskLogWindows(windows => windows.some(w => w.task.id === task.id) ? windows.map(w => w.task.id === task.id ? {...w,minimized:false,zIndex} : {...w,minimized:true}) : [...windows.map(w => ({...w,minimized:true})), {task,minimized:false,zIndex}]) }
  function minimizeTaskLogs(taskId){ setTaskLogWindows(windows => windows.map(w => w.task.id === taskId ? {...w,minimized:true} : w)) }
  function restoreTaskLogs(taskId){ const zIndex = nextZ(); setTaskLogWindows(windows => windows.map(w => w.task.id === taskId ? {...w,minimized:false,zIndex} : w)) }
  function closeTaskLogs(taskId){ setTaskLogWindows(windows => windows.filter(w => w.task.id !== taskId)) }
  function openTaskHistory(task, executionId=null){ const zIndex = nextZ(); setTaskHistoryWindows(windows => windows.some(w => w.task.id === task.id) ? windows.map(w => w.task.id === task.id ? {...w,minimized:false,zIndex,executionId:executionId ?? w.executionId} : {...w,minimized:true}) : [...windows.map(w => ({...w,minimized:true})), {task,executionId,minimized:false,zIndex}]) }
  function minimizeTaskHistory(taskId){ setTaskHistoryWindows(windows => windows.map(w => w.task.id === taskId ? {...w,minimized:true} : w)) }
  function restoreTaskHistory(taskId){ const zIndex = nextZ(); setTaskHistoryWindows(windows => windows.map(w => w.task.id === taskId ? {...w,minimized:false,zIndex} : w)) }
  function closeTaskHistory(taskId){ setTaskHistoryWindows(windows => windows.filter(w => w.task.id !== taskId)) }
  function logout(){ clearToken(); location.reload() }
  const topZ = Math.max(0, ...fileWindows.filter(w=>!w.minimized).map(w=>w.zIndex||80), ...terminalWindows.filter(w=>!w.minimized).map(w=>w.zIndex||80), ...taskLogWindows.filter(w=>!w.minimized).map(w=>w.zIndex||80), ...taskHistoryWindows.filter(w=>!w.minimized).map(w=>w.zIndex||80))
  function openNav(e, id) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    navigate(id)
  }
  return <div className="shell">
    <div className="workspace">
    <aside className="sidebar">
      <div className="brand"><div className="brand-mark">HP</div><div><div className="brand-title">HP-Deploy</div><div className="muted small">运维部署控制台</div></div></div>
      <div className="side-user"><div><div className="badge success">{user.role === 'admin' ? '超级管理员' : '普通用户'}</div><div className="side-username">{user.username}</div></div><div className="settings-wrap" ref={settingsRef}><button className="ghost icon-btn" onClick={() => setSettingsOpen(v => !v)}><Settings size={16}/></button>{settingsOpen && <div className="settings-menu"><button className="ghost" onClick={() => { setPasswordOpen(true); setSettingsOpen(false) }}><KeyRound size={15}/>修改密码</button><button className="ghost" onClick={logout}><LogOut size={15}/>退出登录</button></div>}</div></div>
      <div className="nav">{nav.map(([id, label, Icon]) => <a key={id} href={pathForPage(id)} className={page === id ? 'active' : ''} onClick={e => openNav(e, id)}><Icon size={17}/>{label}</a>)}</div>
    </aside>
    <main className="main">
      <ErrorBoundary resetKey={page}>
        {page === 'overview' && <Overview/>}
        {page === 'tasks' && <Tasks user={user} onOpenTaskLogs={openTaskLogs} onOpenTaskHistory={openTaskHistory}/>}
        {page === 'hosts' && <Hosts onOpenFiles={openFiles} onOpenTerminal={openTerminal}/>}
        {page === 'health-checks' && <HealthChecks/>}
        {page === 'ssh-keys' && <SshKeys/>}
        {page === 'notifications' && <Notifications/>}
        {page === 'api-keys' && <ApiKeys/>}
        {page === 'users' && <Users currentUser={user}/>}
        {page === 'groups' && <Groups/>}
        {page === 'audit' && <Audit/>}
        {page === 'settings' && <SystemSettings/>}
        {!nav.some(([id]) => id === page) && <Tasks user={user} onOpenTaskLogs={openTaskLogs} onOpenTaskHistory={openTaskHistory}/>}
      </ErrorBoundary>
    </main>
    </div>
    {fileWindows.map(w=><HostFilesModal key={w.host.id} host={w.host} minimized={w.minimized} zIndex={w.zIndex || 80} onClose={()=>closeFiles(w.host.id)} onMinimize={()=>minimizeFiles(w.host.id)}/>)}
    {terminalWindows.map(w=><TerminalWindow key={w.host.id} host={w.host} minimized={w.minimized} zIndex={w.zIndex || 80} onClose={()=>closeTerminal(w.host.id)} onMinimize={()=>minimizeTerminal(w.host.id)}/>)}
    {taskLogWindows.map(w=><TaskLogsWindow key={w.task.id} task={w.task} admin={admin} minimized={w.minimized} zIndex={w.zIndex || 80} onClose={()=>closeTaskLogs(w.task.id)} onMinimize={()=>minimizeTaskLogs(w.task.id)}/>)}
    {taskHistoryWindows.map(w=><TaskHistoryWindow key={w.task.id} task={w.task} initialExecutionId={w.executionId} minimized={w.minimized} zIndex={w.zIndex || 80} onClose={()=>closeTaskHistory(w.task.id)} onMinimize={()=>minimizeTaskHistory(w.task.id)}/>)}
    <div className={`mini-taskbar ${fileWindows.length || terminalWindows.length || taskLogWindows.length || taskHistoryWindows.length ? '' : 'empty'}`}>{fileWindows.length || terminalWindows.length || taskLogWindows.length || taskHistoryWindows.length ? <>{terminalWindows.map(w=><TaskbarItem key={`terminal-${w.host.id}`} active={!w.minimized} Icon={TerminalSquare} label={`终端 - ${w.host.name}`} onToggle={()=>w.zIndex===topZ&&!w.minimized?minimizeTerminal(w.host.id):restoreTerminal(w.host.id)} onClose={()=>closeTerminal(w.host.id)}/>)}{fileWindows.map(w=><TaskbarItem key={`files-${w.host.id}`} active={!w.minimized} Icon={FileCode2} label={`系统文件 - ${w.host.name}`} onToggle={()=>w.zIndex===topZ&&!w.minimized?minimizeFiles(w.host.id):restoreFiles(w.host.id)} onClose={()=>closeFiles(w.host.id)}/>)}{taskLogWindows.map(w=><TaskbarItem key={`task-log-${w.task.id}`} active={!w.minimized} Icon={ScrollText} label={`任务日志 - ${w.task.name}`} onToggle={()=>w.zIndex===topZ&&!w.minimized?minimizeTaskLogs(w.task.id):restoreTaskLogs(w.task.id)} onClose={()=>closeTaskLogs(w.task.id)}/>)}{taskHistoryWindows.map(w=><TaskbarItem key={`task-history-${w.task.id}`} active={!w.minimized} Icon={History} label={`执行历史 - ${w.task.name}`} onToggle={()=>w.zIndex===topZ&&!w.minimized?minimizeTaskHistory(w.task.id):restoreTaskHistory(w.task.id)} onClose={()=>closeTaskHistory(w.task.id)}/>)}</> : <span className="muted small">暂无后台窗口</span>}</div>
    {passwordOpen && <ChangePasswordModal onClose={()=>setPasswordOpen(false)}/>}
  </div>
}

function TaskbarItem({ active, Icon, label, onToggle, onClose }) {
  return <div className={`taskbar-item ${active ? 'active' : ''}`}>
    <button className={active ? 'secondary taskbar-main' : 'taskbar-main'} title={label} onClick={onToggle}><Icon size={15}/><span>{label}</span></button>
    <button className="ghost taskbar-close" title="关闭" onClick={onClose}><X size={14}/></button>
  </div>
}

function ChangePasswordModal({ onClose }) {
  const [form,setForm]=useState({old_password:'',new_password:'',confirm:''})
  const [message,setMessage]=useState('')
  async function save(){
    if(form.new_password !== form.confirm){ setMessage('两次输入的新密码不一致'); return }
    await api('/auth/change-password',{method:'POST',body:JSON.stringify({old_password:form.old_password,new_password:form.new_password})})
    setMessage('密码修改成功')
    setTimeout(onClose, 600)
  }
  return <Modal title="修改密码" onClose={onClose} footer={<><button className="secondary" onClick={onClose}>取消</button><button onClick={save}>保存</button></>} small>
    {message && <div className="notice" style={{marginBottom:12}}>{message}</div>}
    <Field label="当前密码"><input type="password" value={form.old_password} onChange={e=>setForm({...form,old_password:e.target.value})}/></Field>
    <Field label="新密码"><input type="password" value={form.new_password} onChange={e=>setForm({...form,new_password:e.target.value})}/></Field>
    <Field label="确认新密码"><input type="password" value={form.confirm} onChange={e=>setForm({...form,confirm:e.target.value})}/></Field>
  </Modal>
}
