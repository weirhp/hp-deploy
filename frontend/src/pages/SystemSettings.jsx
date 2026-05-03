import React, { useEffect, useState } from 'react'
import { Loader2, Save } from 'lucide-react'
import { api } from '../api'
import { Field, FullInlineLoader, Page } from '../components/ui'

export function SystemSettings() {
  const [settings, setSettings] = useState(null)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  async function load() {
    setError('')
    try { setSettings(await api('/system/settings')) }
    catch (e) { setError(e.message || String(e)) }
  }
  useEffect(() => { load() }, [])
  async function save() {
    setSaving(true); setError(''); setMessage('')
    try {
      const payload = {
        max_concurrent_executions: Number(settings.max_concurrent_executions || 1),
        health_check_history_retention_days: Number(settings.health_check_history_retention_days || 3),
        audit_log_retention_days: Number(settings.audit_log_retention_days || 30),
      }
      setSettings(await api('/system/settings', {method:'PUT', body: JSON.stringify(payload)}))
      setMessage('系统设置已保存')
    } catch (e) {
      setError(e.message || String(e))
    } finally {
      setSaving(false)
    }
  }
  return <Page title="系统设置" desc="配置执行队列与系统级运行参数。">
    {!settings ? <FullInlineLoader/> : <div className="card settings-card"><div className="card-body">
      {message && <div className="notice">{message}</div>}
      {error && <div className="error">{error}</div>}
      <Field label="同时执行的任务数量">
        <input type="number" min="1" max="100" value={settings.max_concurrent_executions} onChange={e=>setSettings({...settings, max_concurrent_executions:e.target.value})}/>
      </Field>
      <p className="muted small">超过该数量的新任务会自动进入队列，系统概览会显示当前排队情况。</p>
      <Field label="健康检查历史保留天数">
        <input type="number" min="1" max="365" value={settings.health_check_history_retention_days} onChange={e=>setSettings({...settings, health_check_history_retention_days:e.target.value})}/>
      </Field>
      <p className="muted small">系统会定期清理超过该天数的健康检查历史记录，清理时间不要求精确。</p>
      <Field label="审计日志保留天数">
        <input type="number" min="1" max="365" value={settings.audit_log_retention_days} onChange={e=>setSettings({...settings, audit_log_retention_days:e.target.value})}/>
      </Field>
      <p className="muted small">系统会定期清理超过该天数的审计日志，默认保留 30 天。</p>
      <div className="actions"><button disabled={saving} onClick={save}>{saving ? <Loader2 size={15}/> : <Save size={15}/>}保存设置</button></div>
    </div></div>}
  </Page>
}
