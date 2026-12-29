export type MemoryStats = { totalBytes: number; usedBytes: number; availableBytes: number }
export type DiskStats = { device: string; mountpoint: string; totalBytes: number; usedBytes: number; availableBytes: number; percent: number }
export type NetworkStats = { name: string; rxBytes: number; txBytes: number; rxPerSecond: number; txPerSecond: number }
export type ProcessStats = {
  pid: number
  name: string
  user: string
  memoryBytes: number
  memoryPercent: number
  cpuPercent: number
  cpuAvailable: boolean
  runtimeSeconds: number
  state: string
  threads: number
  startTicks: number
  requiresPrivileges: boolean
  critical: boolean
  canTerminate: boolean
}
export type Snapshot = {
  generatedAt: string
  hostname: string
  distribution: string
  kernel: string
  architecture: string
  processor: string
  cores: number
  cpuPercent: number
  cpuAvailable: boolean
  memory: MemoryStats
  memoryAvailable: boolean
  disks: DiskStats[]
  networks: NetworkStats[]
  networkRatesAvailable: boolean
  temperatureC: number | null
  uptimeSeconds: number
  processes: ProcessStats[]
}
export type Availability<T> = { available: boolean; message?: string; items: T[] }
export type ServiceInfo = { name: string; description: string; load: string; active: string; sub: string }
export type ServiceAction = 'start' | 'stop' | 'restart' | 'enable' | 'disable'
export type ContainerInfo = { id: string; name: string; image: string; status: string; state: string; cpu: string; memory: string }

async function get<T>(path: string): Promise<T> {
  const response = await fetch(path, { headers: { Accept: 'application/json' } })
  if (!response.ok) throw new Error(`HTTP ${response.status}`)
  return response.json() as Promise<T>
}

export const api = {
  metrics: () => get<Snapshot>('/api/v1/metrics'),
  processes: () => get<Availability<ProcessStats>>('/api/v1/processes'),
  signalProcess: async (pid: number, startTicks: number, signal: 'SIGTERM' | 'SIGKILL') => {
    const response = await fetch(`/api/v1/processes/${pid}/actions`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ signal, startTicks, confirm: true }),
    })
    const result = await response.json() as { error?: { message?: string }; success?: boolean }
    if (!response.ok) throw new Error(result.error?.message ?? `HTTP ${response.status}`)
    return result
  },
  services: () => get<Availability<ServiceInfo>>('/api/v1/services'),
  serviceAction: async (unit: string, action: ServiceAction) => {
    const response = await fetch(`/api/v1/services/${encodeURIComponent(unit)}/actions`, {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, confirm: true }),
    })
    const result = await response.json() as { error?: { message?: string }; success?: boolean }
    if (!response.ok) throw new Error(result.error?.message ?? `HTTP ${response.status}`)
    return result
  },
  containers: () => get<Availability<ContainerInfo>>('/api/v1/containers'),
}
