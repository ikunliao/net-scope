import { useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { Activity, Bell, ChevronLeft, ChevronRight, CircleDot, Clock3, Database, Gauge, History, Laptop, LockKeyhole, Menu, Moon, Network, RadioTower, RotateCw, Settings, ShieldCheck, SlidersHorizontal, Sun } from 'lucide-react'
import { useApp } from '../../stores/AppContext'
import { Button } from '../common/UI'

const groups = [
  { label: '流量监控', items: [{ to: '/sessions', label: '实时会话', icon: RadioTower }, { to: '/history', label: '请求历史', icon: History }, { to: '/replay', label: '请求重放', icon: RotateCw }] },
  { label: '设备管理', items: [{ to: '/devices', label: '设备列表', icon: Laptop }, { to: '/policies', label: '抓包策略', icon: SlidersHorizontal }] },
  { label: '证书管理', items: [{ to: '/certificates', label: 'CA 证书', icon: ShieldCheck }, { to: '/guide', label: '安装指南', icon: LockKeyhole }] },
  { label: '系统管理', items: [{ to: '/dashboard', label: '系统概览', icon: Gauge }, { to: '/storage', label: '存储管理', icon: Database }, { to: '/settings', label: '系统设置', icon: Settings }] },
]

export function AppLayout() {
  const [collapsed, setCollapsed] = useState(false)
  const { theme, toggleTheme, toast, flows, capturing } = useApp()
  const location = useLocation()
  const current = groups.flatMap(group => group.items).find(item => location.pathname.startsWith(item.to))?.label ?? 'LAN Capture'
  return <div className={`app-shell ${collapsed ? 'sidebar-collapsed' : ''}`}>
    <header className="topbar">
      <div className="brand"><div className="brand-mark"><Activity size={21} /></div><div><b>LAN Capture</b><span>Traffic Inspector</span></div></div>
      <div className="system-strip">
        <div><span className={`signal ${capturing ? 'online' : 'warning'}`} />{capturing ? '正在捕获' : '捕获已停止'}</div>
        <div><CircleDot size={13} className="success" />mitmproxy 正常</div>
        <div className="resource"><span>CPU</span><i><em style={{ width: '24%' }} /></i><b>24%</b></div>
        <div className="resource"><span>内存</span><i><em style={{ width: '42%' }} /></i><b>42%</b></div>
      </div>
      <div className="top-actions"><Button variant="ghost" onClick={toggleTheme} title="切换主题">{theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}</Button><Button variant="ghost"><Bell size={18} /><span className="notification-dot" /></Button><NavLink to="/settings" className="icon-link"><Settings size={18} /></NavLink><div className="avatar">LC</div></div>
    </header>
    <aside className="sidebar">
      <div className="mobile-logo"><Network size={20} /></div>
      <nav>{groups.map(group => <section key={group.label}><h4>{group.label}</h4>{group.items.map(item => { const Icon = item.icon; return <NavLink key={item.to} to={item.to} className={({ isActive }) => isActive ? 'active' : ''} title={collapsed ? item.label : undefined}><Icon size={17} /><span>{item.label}</span>{item.to === '/sessions' && <b>{flows.length}</b>}</NavLink> })}</section>)}</nav>
      <button className="collapse-button" onClick={() => setCollapsed(value => !value)}>{collapsed ? <ChevronRight size={16} /> : <><ChevronLeft size={16} /><span>收起侧栏</span></>}</button>
    </aside>
    <main className="main"><div className="mobile-title"><Menu size={18} /><span>{current}</span><Clock3 size={15} /></div><Outlet /></main>
    {toast && <div className="toast"><ShieldCheck size={17} />{toast}</div>}
  </div>
}
