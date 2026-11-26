import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { X } from 'lucide-react'

export function Button({ children, className = '', variant = 'default', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'default' | 'primary' | 'danger' | 'ghost' }) {
  return <button className={`button button-${variant} ${className}`} {...props}>{children}</button>
}

export function Badge({ children, tone = 'neutral' }: { children: ReactNode; tone?: 'neutral' | 'success' | 'warning' | 'danger' | 'blue' }) {
  return <span className={`badge badge-${tone}`}>{children}</span>
}

export function PageTitle({ title, description, actions }: { title: string; description: string; actions?: ReactNode }) {
  return <div className="page-title"><div><h1>{title}</h1><p>{description}</p></div>{actions && <div className="title-actions">{actions}</div>}</div>
}

export function StatCard({ label, value, detail, tone = 'blue', icon }: { label: string; value: string | number; detail?: string; tone?: string; icon?: ReactNode }) {
  return <div className="stat-card"><div className={`stat-icon tone-${tone}`}>{icon}</div><div><span>{label}</span><strong>{value}</strong>{detail && <small>{detail}</small>}</div></div>
}

export function Drawer({ open, onClose, children }: { open: boolean; onClose: () => void; children: ReactNode }) {
  if (!open) return null
  return <><div className="drawer-backdrop" onClick={onClose} /><aside className="drawer"><Button variant="ghost" className="drawer-close" onClick={onClose} aria-label="关闭"><X size={17} /></Button>{children}</aside></>
}

export function EmptyState({ title, detail }: { title: string; detail: string }) {
  return <div className="empty-state"><div className="empty-radar"><span /></div><h3>{title}</h3><p>{detail}</p></div>
}
