import React, { useState } from 'react'
import { KeyRound, Loader2, Server, ShieldCheck, TerminalSquare } from 'lucide-react'
import { api, setToken } from '../api'
import { useAsync } from '../hooks/useAsync'

export function Login({ onLogin }) {
  const [form, setForm] = useState({ username: 'xadmin', password: 'admin123' })
  const { loading, error, run } = useAsync(async () => {
    const r = await api('/auth/login', { method: 'POST', body: JSON.stringify(form) })
    setToken(r.access_token); onLogin(r.user)
  })
  return <div className="login-page"><form className="login-card" onSubmit={(e) => { e.preventDefault(); run() }}>
    <div className="logo">HP</div>
    <h1>欢迎回来</h1>
    <p className="muted">登录后管理部署任务、主机终端和执行日志。</p>
    <div className="login-highlights">
      <span><Server size={15}/>主机</span>
      <span><TerminalSquare size={15}/>终端</span>
      <span><ShieldCheck size={15}/>审计</span>
    </div>
    <div className="field"><label htmlFor="username">用户名</label><input id="username" autoComplete="username" value={form.username} onChange={e => setForm({...form, username:e.target.value})}/></div>
    <div className="field"><label htmlFor="password">密码</label><input id="password" type="password" autoComplete="current-password" value={form.password} onChange={e => setForm({...form, password:e.target.value})}/></div>
    {error && <div className="error">{error}</div>}
    <button className="login-submit" disabled={loading}>{loading ? <Loader2 size={16}/> : <KeyRound size={16}/>}登录</button>
  </form></div>
}
