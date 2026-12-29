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
export type ContainerInfo = { id: string; name: string; image: string; status: string; state: string; cpu: string; memory: string; ports: string; createdAt: string }
export type DockerAction = 'start' | 'stop' | 'restart' | 'pause' | 'unpause' | 'remove'
export type DockerEngineInfo = {
  version: string; operatingSystem: string; architecture: string; storageDriver: string
  containers: number; running: number; paused: number; stopped: number; images: number
  cpus: number; memoryBytes: number
}
export type DockerOverview = { available: boolean; message?: string; engine: DockerEngineInfo; containers: ContainerInfo[] }
export type DockerImageInfo = { id: string; repository: string; tag: string; size: string; createdAt: string }
export type ContainerDetails = {
  id: string; name: string; image: string; createdAt: string; state: string
  startedAt: string; finishedAt: string; exitCode: number; user: string; workingDir: string
  entrypoint: string[]; command: string[]; environmentKeys: string[]
  exposedPorts: string[]; ports: string[]; restartPolicy: string
  mounts: { type: string; destination: string; readWrite: boolean }[]
}

async function get<T>(path: string): Promise<T> {
  const response = await fetch(path, { headers: { Accept: 'application/json' } })
  if (!response.ok) throw new Error(`HTTP ${response.status}`)
  return response.json() as Promise<T>
}

async function post<T>(path: string, body: unknown): Promise<T> {
  const response = await fetch(path, {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const result = await response.json() as { error?: { message?: string } }
  if (!response.ok) throw new Error(result.error?.message ?? `HTTP ${response.status}`)
  return result as T
}

export const api = {
  metrics: () => get<Snapshot>('/api/v1/metrics'),
  processes: () => get<Availability<ProcessStats>>('/api/v1/processes'),
  signalProcess: (pid: number, startTicks: number, signal: 'SIGTERM' | 'SIGKILL') =>
    post<{ success: boolean }>(`/api/v1/processes/${pid}/actions`, { signal, startTicks, confirm: true }),
  services: () => get<Availability<ServiceInfo>>('/api/v1/services'),
  serviceAction: (unit: string, action: ServiceAction) =>
    post<{ success: boolean }>(`/api/v1/services/${encodeURIComponent(unit)}/actions`, { action, confirm: true }),
  dockerOverview: () => get<DockerOverview>('/api/v1/docker'),
  containerDetails: (id: string) => get<ContainerDetails>(`/api/v1/containers/${id}/details`),
  containerLogs: (id: string, tail = 120) => get<{ logs: string }>(`/api/v1/containers/${id}/logs?tail=${tail}`),
  dockerAction: (id: string, action: DockerAction) =>
    post<{ success: boolean }>(`/api/v1/containers/${id}/actions`, { action, confirm: true }),
  images: () => get<Availability<DockerImageInfo>>('/api/v1/images'),
  pullImage: (image: string) => post<{ success: boolean }>('/api/v1/images/pull', { image, confirm: true }),
  removeImage: (id: string) => post<{ success: boolean }>(`/api/v1/images/${id}/actions`, { action: 'remove', confirm: true }),
}
