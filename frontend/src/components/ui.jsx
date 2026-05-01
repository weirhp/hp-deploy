import React, { useId } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import * as Checkbox from '@radix-ui/react-checkbox'
import * as Select from '@radix-ui/react-select'
import { AlertTriangle, Check, ChevronDown, LayoutDashboard, Loader2, X } from 'lucide-react'

export function Page({ title, desc, actions, children }) {
  return <section className="page">
    <div className="page-head">
      <div className="page-copy">
        <h1 className="page-title">{title}</h1>
        <p className="page-desc">{desc}</p>
      </div>
      {actions && <div className="page-actions">{actions}</div>}
    </div>
    {children}
  </section>
}

export function Modal({ title, children, footer, onClose, small=false }) {
  return <Dialog.Root open onOpenChange={(open)=>{ if(!open) onClose?.() }}>
    <Dialog.Portal>
      <Dialog.Overlay className="modal-backdrop radix-overlay"/>
      <Dialog.Content className={`card modal radix-dialog ${small?'small-modal':''}`}>
        <div className="modal-head">
          <Dialog.Title asChild><h2>{title}</h2></Dialog.Title>
          <Dialog.Close asChild><button className="ghost icon-btn" aria-label="关闭"><X size={16}/></button></Dialog.Close>
        </div>
        <Dialog.Description className="sr-only">{title}</Dialog.Description>
        <div className="modal-body">{children}</div>
        {footer&&<div className="modal-foot">{footer}</div>}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}

export function ConfirmDialog({
  title = '确认操作',
  message,
  detail,
  confirmText = '确认',
  cancelText = '取消',
  danger = true,
  zIndex,
  onConfirm,
  onCancel,
}) {
  return <Dialog.Root open onOpenChange={(open)=>{ if(!open) onCancel?.() }}>
    <Dialog.Portal>
      <Dialog.Overlay className="confirm-backdrop radix-overlay" style={zIndex ? {zIndex} : undefined}/>
      <Dialog.Content className="confirm-dialog radix-dialog" style={zIndex ? {zIndex: zIndex + 1} : undefined}>
        <div className={`confirm-icon ${danger ? 'danger' : ''}`}><AlertTriangle size={20}/></div>
        <Dialog.Title asChild><h3>{title}</h3></Dialog.Title>
        <Dialog.Description asChild>
          <div className="confirm-copy">
            {message && <p>{message}</p>}
            {detail && <pre>{detail}</pre>}
          </div>
        </Dialog.Description>
        <div className="confirm-actions">
          <Dialog.Close asChild><button className="secondary" onClick={onCancel}>{cancelText}</button></Dialog.Close>
          <button className={danger ? 'danger' : ''} onClick={onConfirm}>{confirmText}</button>
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}

export function Field({ label, children }) {
  const id = useId()
  const child = React.Children.only(children)
  return <div className="field">
    <label htmlFor={id}>{label}</label>
    {React.cloneElement(child, { id: child.props.id || id })}
  </div>
}

export function Tabs({ value, onChange, items }) {
  return <TabsPrimitive.Root value={value} onValueChange={onChange}>
    <TabsPrimitive.List className="tabs radix-tabs">
      {items.map(([id,label])=><TabsPrimitive.Trigger key={id} value={id} className="radix-tab-trigger">{label}</TabsPrimitive.Trigger>)}
    </TabsPrimitive.List>
  </TabsPrimitive.Root>
}

export function CheckItem({ checked, onCheckedChange, disabled=false, children }) {
  return <label className="checkbox-pill radix-check-pill">
    <Checkbox.Root className="radix-checkbox" checked={checked} disabled={disabled} onCheckedChange={onCheckedChange}>
      <Checkbox.Indicator><Check size={13}/></Checkbox.Indicator>
    </Checkbox.Root>
    {children}
  </label>
}

export function SelectBox({ value, onChange, items, placeholder='请选择', disabled=false }) {
  const EMPTY_VALUE = '__hp_empty__'
  const current = value === '' || value == null ? EMPTY_VALUE : String(value)
  const renderItems = items.some(item => item.value === '' || item.value == null) ? items : [{value:'', label:placeholder}, ...items]
  return <Select.Root value={current} onValueChange={v=>onChange(v === EMPTY_VALUE ? '' : v)} disabled={disabled}>
    <Select.Trigger className="radix-select-trigger">
      <Select.Value placeholder={placeholder}/>
      <Select.Icon><ChevronDown size={15}/></Select.Icon>
    </Select.Trigger>
    <Select.Portal>
      <Select.Content className="radix-select-content" position="popper" sideOffset={6}>
        <Select.Viewport>
          {renderItems.map(item=><Select.Item className="radix-select-item" key={String(item.value)} value={item.value === '' || item.value == null ? EMPTY_VALUE : String(item.value)}><Select.ItemText>{item.label}</Select.ItemText></Select.Item>)}
        </Select.Viewport>
      </Select.Content>
    </Select.Portal>
  </Select.Root>
}

export function Picker({ title, items, selected, onChange, disabled=false }) {
  return <div>
    <h3 className="card-title">{title}</h3>
    <div className="checkbox-list">{items.map(item=><CheckItem key={item.id} disabled={disabled} checked={selected.includes(item.id)} onCheckedChange={checked=>onChange(checked ? [...selected,item.id] : selected.filter(x=>x!==item.id))}>{item.name}</CheckItem>)}</div>
    {items.length===0&&<div className="muted small">暂无数据</div>}
  </div>
}

export function Stats({ cards }) {
  return <div className="stats-grid">
    {cards.map(([label,value,Icon])=><div className="stat-card" key={label}>
      <div>
        <div className="muted small">{label}</div>
        <div className="stat-value">{value}</div>
      </div>
      <span className="stat-icon"><Icon size={22}/></span>
    </div>)}
  </div>
}

export function Info({ title, value }) {
  return <div className="card"><div className="card-body"><div className="muted small">{title}</div><div className="info-value">{value}</div></div></div>
}

export function Empty({ text }) { return <div className="empty"><LayoutDashboard size={34}/><div>{text}</div></div> }
export function FullLoader({ text }) { return <div className="login-page"><div className="notice"><Loader2 size={16}/> {text}</div></div> }
export function FullInlineLoader() { return <div className="empty"><Loader2 size={28}/>加载中...</div> }
export function Table({ rows, cols }) {
  if(!rows?.length) return <Empty text="暂无数据"/>
  return <div className="table-wrap"><table><thead><tr>{cols.map(c=><th key={c}>{c}</th>)}</tr></thead><tbody>{rows.map((r,i)=><tr key={r.id||i}>{cols.map(c=><td key={c}>{typeof r[c] === 'boolean' ? (r[c] ? '是' : '否') : String(r[c] ?? '')}</td>)}</tr>)}</tbody></table></div>
}
