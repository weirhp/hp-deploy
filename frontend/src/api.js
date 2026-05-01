const runtimeConfig = window.__HP_DEPLOY_CONFIG__ || {}

export const API_BASE = runtimeConfig.API_BASE || import.meta.env.VITE_API_BASE || 'http://localhost:8000/api'
const WS_BASE = runtimeConfig.WS_BASE || import.meta.env.VITE_WS_BASE || 'ws://localhost:8000'

export function getToken() { return localStorage.getItem('hp_token') }
export function setToken(t) { localStorage.setItem('hp_token', t) }
export function clearToken() { localStorage.removeItem('hp_token') }

export async function api(path, options = {}) {
  const isFormData = options.body instanceof FormData
  const headers = { ...(isFormData ? {} : {'Content-Type': 'application/json'}), ...(options.headers || {}) }
  const token = getToken()
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(`${API_BASE}${path}`, { ...options, headers })
  if (!res.ok) {
    let detail = await res.text()
    try { detail = JSON.parse(detail).detail || detail } catch {}
    throw new Error(detail || `HTTP ${res.status}`)
  }
  const ct = res.headers.get('content-type') || ''
  return ct.includes('application/json') ? res.json() : res.text()
}

export function wsUrl(path) {
  const token = encodeURIComponent(getToken() || '')
  return `${WS_BASE}${path}${path.includes('?') ? '&' : '?'}token=${token}`
}
