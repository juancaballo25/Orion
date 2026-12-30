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

export type MarketPort = { host: number; container: number; protocol: string }
export type MarketVolume = { name: string; path: string }
export type MarketInstall = {
  method: string; image: string; container: string
  ports: MarketPort[]; volumes: MarketVolume[]; env: Record<string, string>; memory: string
}
export type MarketApp = {
  schema: number; id: string; name: string; description: string; developer: string
  license: string; repository: string; homepage: string; version: string; category: string
  maintained: boolean; compatibility: string; requirements: string[]; verifiedOn: string
  install: MarketInstall
}
export type MarketStatus = 'installed' | 'installing' | 'updating' | 'uninstalling' | 'failed' | ''
export type MarketState = { status: MarketStatus; op?: string; version?: string; step?: string; error?: string; updatedAt?: string }
export type MarketEntry = { app: MarketApp; state: MarketState; updateAvailable: boolean }
export type MarketplaceOverview = { available: boolean; message?: string; apps: MarketEntry[] }
export type MarketAction = 'install' | 'update' | 'uninstall'

export type DiagnosticSeverity = 'confirmed' | 'warning' | 'suspicion'
export type DiagnosticEvidence = { label: string; value: string; source: string }
export type DiagnosticRecommendation = {
  id?: string; label: string; steps: string[]; risks?: string[]; backup?: string; reversible: boolean; privileged: boolean
}
export type DiagnosticFinding = {
  id: string; category: string; severity: DiagnosticSeverity; title: string; scope: string
  evidence: DiagnosticEvidence[]; cause: string; confidence: string; consequences: string[]
  recommendations: DiagnosticRecommendation[]; detail?: string; detectedAt: string
}
export type DiagnosticCheck = { category: string; status: 'ok' | 'findings' | 'unavailable' | 'skipped'; message?: string; tookMs: number }
export type DiagnosticRun = { id: string; startedAt: string; finishedAt: string; tookMs: number; findings: DiagnosticFinding[]; checks: DiagnosticCheck[]; counts: Record<string, number> }
export type AIStatus = { configured: boolean; available: boolean; provider: string; endpoint?: string; message?: string }
export type AIChatResponse = {
  id: string; summary: string; facts?: string[]; hypotheses?: string[]; recommendations?: string[]
  commands?: { command: string; effect: string; risk: string; needsConfirmation: boolean }[]
  evidenceRefs?: string[]
}
export type AIMessage = { id: string; role: 'user' | 'assistant'; content?: string; response?: AIChatResponse; createdAt: string; redacted?: boolean }
export type AIConversation = { id: string; messages: AIMessage[]; updatedAt: string }
export type AIOverview = {
  status: AIStatus
  state: { provider?: string; enabled: boolean; model?: string; sentContextNotice: boolean }
  conversations: AIConversation[]
}

export type RepairRecord = {
  id: string; startedAt: string; finishedAt?: string; action: string; target: string
  status: 'running' | 'completed' | 'failed'; message?: string; verified: boolean; confirmation: boolean
}
export type DiagnosticsOverview = {
  running: boolean; lastRun?: DiagnosticRun; runs: DiagnosticRun[]; repairs: RepairRecord[]
  categories: { id: string; label: string; status?: string }[]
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
  marketplace: () => get<MarketplaceOverview>('/api/v1/marketplace'),
  marketplaceAction: (id: string, action: MarketAction, purge = false) =>
    post<{ started: boolean; op: string }>(`/api/v1/marketplace/${encodeURIComponent(id)}/actions`, { action, confirm: true, purge }),
  diagnostics: () => get<DiagnosticsOverview>('/api/v1/diagnostics'),
  diagnosticsHistory: () => get<{ items: DiagnosticRun[] }>('/api/v1/diagnostics/history'),
  diagnosticsRun: () => post<{ started: boolean }>('/api/v1/diagnostics/run', { confirm: true }),
  diagnosticsRepair: (action: string, target = '') =>
    post<RepairRecord>('/api/v1/diagnostics/repairs', { action, target, confirm: true }),
  ai: () => get<AIOverview>('/api/v1/ai'),
  aiConfig: (enabled: boolean, baseUrl = '', model = '') =>
    post<{ configured: boolean; enabled: boolean; status?: AIStatus }>('/api/v1/ai/config', { enabled, baseUrl, model }),
  aiChat: (message: string, conversationId = '', findingId = '') =>
    post<{ conversationId: string; response: AIChatResponse }>('/api/v1/ai/chat', { message, conversationId, findingId }),
  aiCancel: (conversationId: string) =>
    post<{ cancelled: boolean }>(`/api/v1/ai/cancel/${encodeURIComponent(conversationId)}`, {}),
}
