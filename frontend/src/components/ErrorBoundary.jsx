import React, { Component } from 'react'
import { AlertTriangle } from 'lucide-react'

export class ErrorBoundary extends Component {
  constructor(props) {
    super(props)
    this.state = { error: null }
  }
  static getDerivedStateFromError(error) {
    return { error }
  }
  componentDidUpdate(prevProps) {
    if (prevProps.resetKey !== this.props.resetKey && this.state.error) {
      this.setState({ error: null })
    }
  }
  render() {
    if (!this.state.error) return this.props.children
    return <div className="card"><div className="card-body">
      <div className="error"><AlertTriangle size={16}/> 页面渲染异常：{this.state.error.message || String(this.state.error)}</div>
      <button className="secondary" style={{marginTop: 12}} onClick={() => this.setState({ error: null })}>重试当前页面</button>
    </div></div>
  }
}
