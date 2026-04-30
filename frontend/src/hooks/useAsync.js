import { useState } from 'react'

export function useAsync(fn) {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  async function run(...args) {
    setLoading(true); setError('')
    try { return await fn(...args) } catch (e) { setError(e.message || String(e)); return null } finally { setLoading(false) }
  }
  return { loading, error, run, setError }
}
