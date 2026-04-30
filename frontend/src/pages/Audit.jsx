import React, { useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { api } from '../api'
import { FullInlineLoader, Page, Table } from '../components/ui'

export function Audit(){
  const limit = 50
  const [rows,setRows]=useState([]), [page,setPage]=useState(0), [loading,setLoading]=useState(false), [error,setError]=useState('')
  async function load(nextPage = page){
    setLoading(true); setError('')
    try { setRows(await api(`/audit-logs?offset=${nextPage * limit}&limit=${limit}`)) }
    catch(e){ setError(e.message || String(e)) }
    finally { setLoading(false) }
  }
  useEffect(()=>{load(0)},[])
  function gotoPage(nextPage){ setPage(nextPage); load(nextPage) }
  return <Page title="审计日志" desc="记录登录、主机、任务、执行等关键操作。当前按每页 50 条分页加载。">
    <div className="card"><div className="card-body">
      <div className="toolbar"><div><strong>第 {page + 1} 页</strong><div className="muted small">后端使用 offset/limit 分页，暂无总数统计。</div></div><div className="actions"><button className="secondary" disabled={page===0 || loading} onClick={()=>gotoPage(page-1)}>上一页</button><button className="secondary" disabled={rows.length < limit || loading} onClick={()=>gotoPage(page+1)}>下一页</button><button className="ghost" disabled={loading} onClick={()=>load(page)}><RefreshCw size={15}/>刷新</button></div></div>
      {error && <div className="error">{error}</div>}{loading ? <FullInlineLoader/> : <Table rows={rows} cols={['id','user_id','action','target','detail','created_at']}/>}    
    </div></div>
  </Page>
}
