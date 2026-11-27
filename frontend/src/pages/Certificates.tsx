import { useEffect, useMemo, useState } from 'react'
import { AlertTriangle, Apple, CheckCircle2, Copy, Download, KeyRound, Laptop, QrCode, ShieldCheck, Smartphone } from 'lucide-react'
import { Badge, Button, PageTitle } from '../components/common/UI'
import { certificateService } from '../services'
import { useApp } from '../stores/AppContext'
import type { ApiCertificate } from '../types/contracts'

const platforms = [{ id: 'Android', icon: Smartphone }, { id: 'iOS', icon: Apple }, { id: 'Windows', icon: Laptop }, { id: 'macOS', icon: Laptop }]

export function Certificates({ guideMode = false }: { guideMode?: boolean }) {
  const { notify } = useApp()
  const [platform, setPlatform] = useState('Android')
  const [certificate, setCertificate] = useState<ApiCertificate | null>(null)
  const [loading, setLoading] = useState(true)
  const [downloading, setDownloading] = useState(false)
  const downloadUrl = useMemo(() => `${window.location.origin}/api/v1/certificates/ca`, [])

  useEffect(() => {
    const controller = new AbortController()
    void certificateService.getCertificates(controller.signal)
      .then(items => setCertificate(items[0] ?? null))
      .catch(error => notify(error instanceof Error ? error.message : 'CA 证书信息加载失败'))
      .finally(() => setLoading(false))
    return () => controller.abort()
  }, [notify])

  const download = async () => {
    if (downloading) return
    setDownloading(true)
    try {
      await certificateService.downloadCaCertificate()
      notify('CA 公有证书下载已开始')
    } catch (error) {
      notify(error instanceof Error ? error.message : 'CA 证书下载失败')
    } finally {
      setDownloading(false)
    }
  }

  const copyDownloadUrl = async () => {
    try {
      await navigator.clipboard.writeText(downloadUrl)
      notify('证书下载地址已复制')
    } catch {
      notify(`下载地址：${downloadUrl}`)
    }
  }

  const guide = <section className="panel cert-guide"><div className="platform-tabs">{platforms.map(item => { const Icon = item.icon; return <button key={item.id} className={platform === item.id ? 'active' : ''} onClick={() => setPlatform(item.id)}><Icon size={17} />{item.id}</button> })}</div><div className="guide-content"><div><h3>在 {platform} 上安装 CA 证书</h3><ol><li><b>连接到 NetScope 所在局域网</b><span>确认当前设备可以访问此管理页面。</span></li><li><b>下载公有 CA 证书</b><span>点击下载按钮，或在目标设备浏览器中访问右侧地址。</span></li><li><b>安装并信任 NetScope CA</b><span>{installHint(platform)}</span></li><li><b>重新打开浏览器</b><span>回到设备列表开启抓包，再访问普通 HTTPS 网站验证。</span></li></ol></div><div className="qr-card"><div className="fake-qr"><QrCode size={112} strokeWidth={1.2} /></div><b>CA 公有证书地址</b><code>{downloadUrl}</code><Button onClick={() => void copyDownloadUrl()}><Copy size={14} />复制地址</Button></div></div></section>
  if (guideMode) return <div><PageTitle title="证书安装指南" description="为需要 HTTPS 解密的客户端安装并信任根证书" />{guide}</div>

  const statusTone = certificate?.status === 'valid' ? 'success' : certificate?.status === 'expiring' ? 'warning' : 'danger'
  return <div><PageTitle title="CA 证书" description="管理 NetScope HTTPS 流量解密根证书" /><div className="cert-status panel"><div className="cert-seal"><ShieldCheck size={42} /><i /></div><div className="cert-summary"><div><h2>{certificate?.name ?? (loading ? '正在读取 CA…' : '尚未生成 CA')}</h2>{certificate && <Badge tone={statusTone}><CheckCircle2 size={12} />{certificateStatusLabel(certificate.status)}</Badge>}</div><p>mitmproxy 公有根证书 · SHA-256；下载接口不会提供 CA 私钥</p><div className="fingerprint"><KeyRound size={15} /><code>{certificate?.fingerprintSha256 ?? '—'}</code><Button variant="ghost" disabled={!certificate} onClick={() => void copyFingerprint(certificate, notify)}><Copy size={14} /></Button></div></div><Button variant="primary" disabled={!certificate || downloading} onClick={() => void download()}><Download size={16} />{downloading ? '正在下载…' : '下载 CA 证书'}</Button></div><div className="cert-facts panel">{[['创建时间', formatDate(certificate?.createdAt)], ['有效期至', formatDate(certificate?.validUntil)], ['序列号', certificate?.serialNumber ?? '—'], ['证书用途', 'HTTPS 本地调试']].map(([label, value]) => <div key={label}><span>{label}</span><b>{value}</b></div>)}</div><div className="notice warning"><AlertTriangle size={18} /><div><b>HTTPS 解密需要客户端信任此 CA 证书</b><p>仅在你拥有或获授权测试的设备上安装。部分应用使用证书锁定，即使安装证书也可能拒绝连接；不要通过浏览器“继续访问”绕过警告。</p></div></div>{guide}</div>
}

function certificateStatusLabel(status: ApiCertificate['status']) {
  return { valid: '有效', expiring: '即将过期', expired: '已过期', revoked: '已吊销' }[status]
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString() : '—'
}

function installHint(platform: string) {
  if (platform === 'Windows') return '双击证书，选择“安装证书”→“本地计算机”→“受信任的根证书颁发机构”。'
  if (platform === 'Android') return '在设置中搜索“安装证书”或“CA 证书”，从存储安装；不同厂商入口可能不同。'
  if (platform === 'iOS') return '安装描述文件后，到“设置→通用→关于本机→证书信任设置”中启用完全信任。'
  return '用“钥匙串访问”导入到系统钥匙串，并将该证书设为始终信任。'
}

async function copyFingerprint(certificate: ApiCertificate | null, notify: (message: string) => void) {
  if (!certificate) return
  try {
    await navigator.clipboard.writeText(certificate.fingerprintSha256)
    notify('证书指纹已复制')
  } catch {
    notify(`SHA-256：${certificate.fingerprintSha256}`)
  }
}
