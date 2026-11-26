import { Navigate, Route, Routes } from 'react-router-dom'
import { AppLayout } from './components/layout/AppLayout'
import { Certificates } from './pages/Certificates'
import { Dashboard } from './pages/Dashboard'
import { DeviceDetail } from './pages/DeviceDetail'
import { Devices } from './pages/Devices'
import { Replay } from './pages/Replay'
import { Sessions } from './pages/Sessions'
import { Settings } from './pages/Settings'

export function App() {
  return <Routes>
    <Route element={<AppLayout />}>
      <Route index element={<Navigate to="/sessions" replace />} />
      <Route path="/sessions" element={<Sessions />} />
      <Route path="/history" element={<Sessions historyMode />} />
      <Route path="/replay" element={<Replay />} />
      <Route path="/devices" element={<Devices />} />
      <Route path="/devices/:deviceId" element={<DeviceDetail />} />
      <Route path="/policies" element={<Devices policyMode />} />
      <Route path="/certificates" element={<Certificates />} />
      <Route path="/guide" element={<Certificates guideMode />} />
      <Route path="/dashboard" element={<Dashboard />} />
      <Route path="/storage" element={<Dashboard storageMode />} />
      <Route path="/settings" element={<Settings />} />
    </Route>
  </Routes>
}
