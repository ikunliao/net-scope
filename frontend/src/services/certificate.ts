import type { ApiCertificate } from '../types/contracts'
import { httpClient } from './http'

interface CertificateList {
  items: ApiCertificate[]
}

export async function getCertificates(signal?: AbortSignal): Promise<ApiCertificate[]> {
  const response = await httpClient.get<CertificateList>('/certificates', { signal })
  return response.items
}

export async function downloadCaCertificate(): Promise<void> {
  const blob = await httpClient.get<Blob>('/certificates/ca', { responseType: 'blob' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = 'netscope-ca-cert.pem'
  link.style.display = 'none'
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 0)
}
