import { useEffect, useMemo, useRef, useState } from 'react'
import {
  Activity, ArrowDownToLine, ArrowUpFromLine, Box, Check, ChevronRight, CircleAlert, CircleHelp,
  Cpu, Database, ExternalLink, HardDrive, House, Info, Layers3, MemoryStick,
  Moon, Network, PackageOpen, Server, Settings, Sun, Thermometer, Timer, Workflow,
} from 'lucide-react'
import { api, type Availability, type ContainerInfo, type ProcessStats, type ServiceAction, type ServiceInfo, type Snapshot } from './api'

type Page = 'dashboard' | 'system' | 'processes' | 'services' | 'docker' | 'marketplace' | 'assistant' | 'settings'

const navigation: { id: Page; label: string; icon: typeof House }[] = [
  { id: 'dashboard', label: 'Dashboard', icon: House },
  { id: 'system', label: 'Sistema', icon: Server },
  { id: 'processes', label: 'Procesos', icon: Activity },
  { id: 'services', label: 'Servicios', icon: Workflow },
  { id: 'docker', label: 'Docker', icon: Box },
  { id: 'marketplace', label: 'Marketplace', icon: PackageOpen },
  { id: 'assistant', label: 'Asistente IA', icon: CircleHelp },
  { id: 'settings', label: 'Ajustes', icon: Settings },
]

const appCatalog = [
  { name: 'Docker', category: 'Contenedores', description: 'Plataforma para construir y ejecutar aplicaciones en contenedores.', url: 'https://www.docker.com/' },
  { name: 'Caddy', category: 'Red y proxy', description: 'Servidor web con HTTPS automático y configuración sencilla.', url: 'https://caddyserver.com/' },
  { name: 'PostgreSQL', category: 'Base de datos', description: 'Base de datos relacional de código abierto.', url: 'https://www.postgresql.org/' },
  { name: 'Syncthing', category: 'Sincronización', description: 'Sincronización continua de archivos entre dispositivos propios.', url: 'https://syncthing.net/' },
  { name: 'Uptime Kuma', category: 'Monitorización', description: 'Panel autoalojado para comprobar la disponibilidad de servicios.', url: 'https://uptime.kuma.pet/' },
  { name: 'Gitea', category: 'Desarrollo', description: 'Servicio ligero y autoalojado de alojamiento Git.', url: 'https://about.gitea.com/' },
]

const number = new Intl.NumberFormat('es-ES', { maximumFractionDigits: 1 })
const bytes = (value: number) => {
  if (!Number.isFinite(value) || value < 0) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let unit = 0
  while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit += 1 }
  return `${number.format(size)} ${units[unit]}`
}
const duration = (seconds: number) => {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  return `${days} d ${hours} h ${minutes} min`
}
const rate = (value: number) => `${bytes(value)}/s`
const percent = (value: number) => `${number.format(value)} %`

export function App() {
  const [page, setPage] = useState<Page>('dashboard')
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [history, setHistory] = useState<number[]>([])
  const [metricsError, setMetricsError] = useState(false)
  const [services, setServices] = useState<Availability<ServiceInfo> | null>(null)
  const [containers, setContainers] = useState<Availability<ContainerInfo> | null>(null)
  const [listError, setListError] = useState(false)
  const [query, setQuery] = useState('')
  const [theme, setTheme] = useState<'dark' | 'light'>(() => localStorage.getItem('orionf-theme') === 'light' ? 'light' : 'dark')
  const [lastUpdated, setLastUpdated] = useState('')

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('orionf-theme', theme)
  }, [theme])

  useEffect(() => {
    let active = true
    const refresh = async () => {
      try {
        const data = await api.metrics()
        if (!active) return
        setSnapshot(data)
        if (data.cpuAvailable) setHistory((current) => [...current, data.cpuPercent].slice(-48))
        setLastUpdated(new Date(data.generatedAt).toLocaleTimeString('es-ES'))
        setMetricsError(false)
      } catch {
        if (active) setMetricsError(true)
      }
    }
    void refresh()
    const timer = window.setInterval(refresh, 3000)
    return () => { active = false; window.clearInterval(timer) }
  }, [])

  useEffect(() => {
    let active = true
    if (page === 'services') {
      setListError(false)
      void api.services().then((data) => { if (active) setServices(data) }).catch(() => { if (active) setListError(true) })
    }
    if (page === 'docker') {
      setListError(false)
      void api.containers().then((data) => { if (active) setContainers(data) }).catch(() => { if (active) setListError(true) })
    }
    return () => { active = false }
  }, [page])

  const currentPage = navigation.find((item) => item.id === page)!
  const filteredServices = (services?.items ?? []).filter((service) => `${service.name} ${service.description}`.toLowerCase().includes(query.toLowerCase()))
  const filteredContainers = (containers?.items ?? []).filter((container) => `${container.name} ${container.image} ${container.status}`.toLowerCase().includes(query.toLowerCase()))
  const refreshServices = async () => {
    try { setServices(await api.services()); setListError(false) }
    catch { setListError(true) }
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <button className="brand" onClick={() => setPage('dashboard')} aria-label="OriónF, ir al dashboard">
          <span className="brand-mark"><span /></span>
          <span className="brand-copy"><strong>OriónF</strong><small>Monitor local</small></span>
        </button>
        <div className="nav-caption">Supervisión</div>
        <nav className="navigation" aria-label="Navegación principal">
          {navigation.map(({ id, label, icon: Icon }) => (
            <button key={id} className={`nav-item ${page === id ? 'selected' : ''}`} onClick={() => { setPage(id); setQuery('') }} aria-current={page === id ? 'page' : undefined}>
              <Icon size={18} strokeWidth={1.7} aria-hidden="true" /><span>{label}</span>
              {page === id && <ChevronRight className="nav-chevron" size={15} aria-hidden="true" />}
            </button>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="connection-card">
            <span className={`connection-dot ${snapshot && !metricsError ? 'is-live' : ''}`} />
            <div><strong>{metricsError ? 'API sin conexión' : snapshot ? 'Agente local activo' : 'Conectando'}</strong><span>Solo lectura · localhost</span></div>
          </div>
          <div className="sidebar-version">OriónF <span>v0.1.0</span></div>
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div className="mobile-brand"><span className="brand-mark"><span /></span><strong>OriónF</strong></div>
          <div className="breadcrumb"><span>OriónF</span><ChevronRight size={14} aria-hidden="true" /><strong>{currentPage.label}</strong></div>
          <div className="topbar-status">
            <span className={`status-indicator ${snapshot && !metricsError ? 'is-live' : ''}`} />
            <span>{metricsError ? 'Desconectado' : snapshot ? 'Sistema en línea' : 'Conectando'}</span>
            <span className="topbar-divider" />
            <span className="updated-label">{lastUpdated ? `Actualizado ${lastUpdated}` : 'Esperando métricas'}</span>
          </div>
        </header>
        <div className="mobile-nav" aria-label="Navegación">
          {navigation.map(({ id, label, icon: Icon }) => <button key={id} onClick={() => { setPage(id); setQuery('') }} className={page === id ? 'selected' : ''} aria-current={page === id ? 'page' : undefined}><Icon size={17} aria-hidden="true" /><span>{label}</span></button>)}
        </div>
        <div className="page-content">
          {page === 'dashboard' && <Dashboard snapshot={snapshot} history={history} error={metricsError} />}
          {page === 'system' && <SystemPage snapshot={snapshot} error={metricsError} />}
          {page === 'processes' && <ProcessesPage />}
          {page === 'services' && <ServicesPage data={services} error={listError} query={query} setQuery={setQuery} items={filteredServices} onRefresh={() => { void refreshServices() }} />}
          {page === 'docker' && <DockerPage data={containers} error={listError} query={query} setQuery={setQuery} items={filteredContainers} />}
          {page === 'marketplace' && <Marketplace />}
          {page === 'assistant' && <AssistantPage />}
          {page === 'settings' && <SettingsPage theme={theme} setTheme={setTheme} />}
        </div>
      </main>
    </div>
  )
}

function PageTitle({ eyebrow, title, description, children }: { eyebrow: string; title: string; description: string; children?: React.ReactNode }) {
  return <div className="page-title-row"><div><div className="eyebrow">{eyebrow}</div><h1>{title}</h1><p>{description}</p></div>{children}</div>
}

function Dashboard({ snapshot, history, error }: { snapshot: Snapshot | null; history: number[]; error: boolean }) {
  const rootDisk = snapshot?.disks.find((disk) => disk.mountpoint === '/') ?? snapshot?.disks[0]
  const totalRX = snapshot?.networks.reduce((sum, net) => sum + net.rxPerSecond, 0) ?? 0
  const totalTX = snapshot?.networks.reduce((sum, net) => sum + net.txPerSecond, 0) ?? 0
  if (!snapshot && !error) return <LoadingState label="Recopilando métricas del sistema" />
  return <>
    <PageTitle eyebrow="Vista general" title="Estado del servidor" description={snapshot ? `${snapshot.hostname} · ${snapshot.distribution}` : 'No se puede conectar con el agente local'}>
      <span className={`live-badge ${snapshot && !error ? '' : 'muted'}`}><span className="status-indicator is-live" />{snapshot && !error ? 'Monitorización activa' : 'Sin conexión'}</span>
    </PageTitle>
    {error && <ErrorBanner text="Se perdió la conexión con el backend. Reintentando automáticamente…" />}
    {snapshot && <>
      <section className="dashboard-grid" aria-label="Métricas principales">
        <article className="panel cpu-panel">
          <div className="panel-heading"><div><span className="panel-kicker">Procesador</span><h2>Uso de CPU</h2></div><span className="icon-chip blue"><Cpu size={17} /></span></div>
          <div className="cpu-summary"><strong>{snapshot.cpuAvailable ? percent(snapshot.cpuPercent) : 'Midiendo…'}</strong><span>{snapshot.cores} núcleos lógicos</span></div>
          <MetricChart values={history} />
          <div className="chart-footer"><span><i className="legend-dot blue-dot" />Uso total</span><span>Últimas muestras · 3 s</span></div>
        </article>
        <article className="panel host-panel">
          <div className="panel-heading"><div><span className="panel-kicker">Sistema</span><h2>Equipo supervisado</h2></div><span className="icon-chip green"><Server size={17} /></span></div>
          <div className="host-name">{snapshot.hostname}</div>
          <div className="host-os">{snapshot.distribution}</div>
          <div className="host-separator" />
          <div className="host-meta"><span><Timer size={15} />Tiempo encendido</span><strong>{duration(snapshot.uptimeSeconds)}</strong></div>
          <div className="host-meta"><span><Thermometer size={15} />Temperatura</span><strong>{snapshot.temperatureC === null ? 'No disponible' : `${number.format(snapshot.temperatureC)} °C`}</strong></div>
          <div className="host-foot"><span className="status-indicator is-live" />Lectura local en tiempo real</div>
        </article>
        <MetricPanel icon={<MemoryStick size={17} />} label="Memoria" value={snapshot.memoryAvailable ? bytes(snapshot.memory.usedBytes) : 'No disponible'} detail={snapshot.memoryAvailable ? `de ${bytes(snapshot.memory.totalBytes)}` : 'No se pudo leer /proc/meminfo'} percentValue={snapshot.memoryAvailable && snapshot.memory.totalBytes ? 100 * snapshot.memory.usedBytes / snapshot.memory.totalBytes : 0} color="blue" />
        <MetricPanel icon={<HardDrive size={17} />} label="Almacenamiento" value={rootDisk ? bytes(rootDisk.usedBytes) : 'No disponible'} detail={rootDisk ? `libres ${bytes(rootDisk.availableBytes)} · ${rootDisk.mountpoint}` : 'No se detectaron discos'} percentValue={rootDisk?.percent ?? 0} color="amber" />
        <article className="panel network-panel">
          <div className="panel-heading"><div><span className="panel-kicker">Tráfico de interfaces</span><h2>Actividad de red</h2></div><span className="icon-chip green"><Network size={17} /></span></div>
          {snapshot.networks.length ? <>
            <div className="network-total"><div><ArrowDownToLine size={16} /><span>Entrada</span><strong>{snapshot.networkRatesAvailable ? rate(totalRX) : 'Midiendo…'}</strong></div><div><ArrowUpFromLine size={16} /><span>Salida</span><strong>{snapshot.networkRatesAvailable ? rate(totalTX) : 'Midiendo…'}</strong></div></div>
            <div className="network-interfaces">{snapshot.networks.map((net) => <span key={net.name}>{net.name}</span>)}</div>
          </> : <EmptyInline text="No hay interfaces de red disponibles" />}
        </article>
        <article className="panel quick-panel">
          <div className="panel-heading"><div><span className="panel-kicker">Lecturas del sistema</span><h2>Resumen</h2></div><span className="icon-chip"><Activity size={17} /></span></div>
          <div className="quick-row"><span>Procesos visibles</span><strong>{snapshot.processes.length}</strong></div>
          <div className="quick-row"><span>Interfaces activas</span><strong>{snapshot.networks.length}</strong></div>
          <div className="quick-row"><span>Discos montados</span><strong>{snapshot.disks.length}</strong></div>
          <div className="quick-link" aria-hidden="true">Datos leídos desde el sistema operativo</div>
        </article>
      </section>
      <div className="dashboard-note"><Info size={15} /><span>Las métricas se obtienen del sistema local. OriónF no aplica cambios ni administra servicios.</span></div>
    </>}
  </>
}

function MetricPanel({ icon, label, value, detail, percentValue, color }: { icon: React.ReactNode; label: string; value: string; detail: string; percentValue: number; color: 'blue' | 'amber' }) {
  return <article className="panel metric-panel">
    <div className="metric-top"><span className={`icon-chip ${color}`}>{icon}</span><span className="panel-kicker">{label}</span></div>
    <strong className="metric-value">{value}</strong><span className="metric-detail">{detail}</span>
    <div className="progress-track" role="progressbar" aria-label={`${label} utilizado`} aria-valuenow={Math.round(percentValue)} aria-valuemin={0} aria-valuemax={100}><span className={color} style={{ width: `${Math.max(0, Math.min(100, percentValue))}%` }} /></div>
    <span className="progress-label">{percent(percentValue)} utilizado</span>
  </article>
}

function MetricChart({ values }: { values: number[] }) {
  const line = useMemo(() => {
    if (!values.length) return ''
    const points = values.map((value, index) => `${values.length === 1 ? 10 : 10 + (index / (values.length - 1)) * 380},${94 - (Math.max(0, Math.min(value, 100)) / 100) * 76}`)
    return points.join(' ')
  }, [values])
  const latest = values.at(-1) ?? 0
  const x = values.length < 2 ? 390 : 390
  const y = 94 - (Math.max(0, Math.min(latest, 100)) / 100) * 76
  return <div className="chart-wrap" role="img" aria-label={values.length ? `Historial de uso de CPU, valor actual ${percent(latest)}` : 'Esperando primera muestra de uso de CPU'}>
    <svg viewBox="0 0 400 112" preserveAspectRatio="none" aria-hidden="true">
      {[18, 43, 68, 94].map((lineY) => <line key={lineY} x1="0" x2="400" y1={lineY} y2={lineY} className="chart-grid" />)}
      {line && <><polyline points={`10,94 ${line} 390,94`} className="chart-area" /><polyline points={line} className="chart-line" /><circle cx={x} cy={y} r="3.5" className="chart-point" /></>}
    </svg>
    {!values.length && <span className="chart-empty">Esperando primera muestra…</span>}
    <div className="chart-scale"><span>100 %</span><span>50 %</span><span>0 %</span></div>
  </div>
}

function SystemPage({ snapshot, error }: { snapshot: Snapshot | null; error: boolean }) {
  if (!snapshot && !error) return <LoadingState label="Leyendo información del equipo" />
  return <>
    <PageTitle eyebrow="Inventario local" title="Sistema" description="Hardware, distribución y actividad del equipo" />
    {error && <ErrorBanner text="No se pudieron actualizar los datos del sistema" />}
    {snapshot && <div className="system-layout">
      <section className="panel system-main"><SectionHeading icon={<Server size={17} />} title="Información del equipo" />
        <InfoRows rows={[
          ['Nombre del equipo', snapshot.hostname], ['Distribución', snapshot.distribution], ['Kernel', snapshot.kernel],
          ['Arquitectura', snapshot.architecture], ['Tiempo encendido', duration(snapshot.uptimeSeconds)],
        ]} />
        <SectionHeading icon={<Cpu size={17} />} title="Procesador" className="section-spaced" />
        <InfoRows rows={[["Modelo", snapshot.processor], ['Núcleos lógicos', String(snapshot.cores)], ['Uso actual', snapshot.cpuAvailable ? percent(snapshot.cpuPercent) : 'Midiendo…']]} />
        <SectionHeading icon={<MemoryStick size={17} />} title="Memoria" className="section-spaced" />
        <InfoRows rows={[["Total", snapshot.memoryAvailable ? bytes(snapshot.memory.totalBytes) : 'No disponible'], ['En uso', snapshot.memoryAvailable ? bytes(snapshot.memory.usedBytes) : 'No disponible'], ['Disponible', snapshot.memoryAvailable ? bytes(snapshot.memory.availableBytes) : 'No disponible']]} />
      </section>
      <div className="system-side">
        <section className="panel"><SectionHeading icon={<HardDrive size={17} />} title="Discos" />
          {snapshot.disks.length ? <div className="disk-list">{snapshot.disks.map((disk) => <div className="disk-item" key={`${disk.device}-${disk.mountpoint}`}><div className="disk-heading"><strong>{disk.mountpoint}</strong><span>{percent(disk.percent)}</span></div><div className="disk-device">{disk.device}</div><div className="progress-track"><span className="amber" style={{ width: `${Math.min(100, disk.percent)}%` }} /></div><div className="disk-capacity">{bytes(disk.usedBytes)} usados · {bytes(disk.availableBytes)} libres</div></div>)}</div> : <EmptyInline text="No se detectaron discos montados" />}
        </section>
        <section className="panel"><SectionHeading icon={<Thermometer size={17} />} title="Sensores" />
          <div className="sensor-reading"><span>Temperatura reportada</span><strong>{snapshot.temperatureC === null ? 'No disponible' : `${number.format(snapshot.temperatureC)} °C`}</strong></div>
          <p className="quiet-copy">La lectura depende de que el kernel exponga sensores térmicos.</p>
        </section>
        <section className="panel"><SectionHeading icon={<Network size={17} />} title="Interfaces de red" />
          {snapshot.networks.length ? <div className="interface-list">{snapshot.networks.map((net) => <div className="interface-item" key={net.name}><div><strong>{net.name}</strong><span>RX {bytes(net.rxBytes)} · TX {bytes(net.txBytes)}</span></div><div className="interface-rate">↓ {snapshot.networkRatesAvailable ? rate(net.rxPerSecond) : 'Midiendo…'}<br />↑ {snapshot.networkRatesAvailable ? rate(net.txPerSecond) : 'Midiendo…'}</div></div>)}</div> : <EmptyInline text="No se detectaron interfaces de red" />}
        </section>
      </div>
      <section className="panel process-panel"><SectionHeading icon={<Activity size={17} />} title="Procesos con mayor uso de memoria" /><div className="table-scroll"><table><thead><tr><th>Proceso</th><th>PID</th><th>Memoria residente</th></tr></thead><tbody>{snapshot.processes.map((proc) => <tr key={proc.pid}><td><span className="process-dot" />{proc.name}</td><td className="mono">{proc.pid}</td><td className="mono">{bytes(proc.memoryBytes)}</td></tr>)}</tbody></table>{!snapshot.processes.length && <EmptyInline text="No hay procesos visibles" />}</div></section>
    </div>}
  </>
}

function SectionHeading({ icon, title, className = '' }: { icon: React.ReactNode; title: string; className?: string }) {
  return <div className={`section-heading ${className}`}><span className="section-icon">{icon}</span><h2>{title}</h2></div>
}
function InfoRows({ rows }: { rows: [string, string][] }) {
  return <dl className="info-rows">{rows.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value || 'No disponible'}</dd></div>)}</dl>
}

function ProcessesPage() {
  const [items, setItems] = useState<ProcessStats[]>([])
  const [error, setError] = useState('')
  const [query, setQuery] = useState('')
  const [sort, setSort] = useState<'cpu' | 'memory' | 'name'>('memory')
  const [selected, setSelected] = useState<ProcessStats | null>(null)

  useEffect(() => {
    let active = true
    const refresh = async () => {
      try {
        const data = await api.processes()
        if (!active) return
        if (data.available) { setItems(data.items); setError('') }
        else setError(data.message ?? 'La lista de procesos no está disponible')
      } catch {
        if (active) setError('No se pudo consultar la lista local de procesos')
      }
    }
    void refresh()
    const timer = window.setInterval(refresh, 3000)
    return () => { active = false; window.clearInterval(timer) }
  }, [])

  const visible = useMemo(() => {
    const normalized = query.trim().toLocaleLowerCase()
    return items.filter((process) => !normalized || `${process.name} ${process.pid} ${process.user}`.toLocaleLowerCase().includes(normalized)).sort((a, b) => {
      if (sort === 'name') return a.name.localeCompare(b.name) || a.pid - b.pid
      return sort === 'cpu' ? b.cpuPercent - a.cpuPercent : b.memoryBytes - a.memoryBytes
    })
  }, [items, query, sort])

  return <>
    <PageTitle eyebrow="Procesos del sistema" title="Procesos" description="Uso de recursos y señales de terminación seguras" />
    <section className="panel list-panel process-manager">
      <div className="list-toolbar"><div><SectionHeading icon={<Activity size={17} />} title="Procesos en ejecución" /><span className="list-count">{items.length} procesos · actualización cada 3 s</span></div><div className="process-controls"><label className="search-field"><span className="sr-only">Buscar por PID, nombre o usuario</span><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Buscar PID, nombre o usuario…" /></label><label className="sort-field"><span>Ordenar</span><select value={sort} onChange={(event) => setSort(event.target.value as 'cpu' | 'memory' | 'name')}><option value="memory">Memoria</option><option value="cpu">CPU</option><option value="name">Nombre</option></select></label></div></div>
      {error && <ErrorBanner text={error} />}
      {!items.length && !error && <LoadingState label="Leyendo procesos desde /proc" />}
      {items.length > 0 && !visible.length && <EmptyState title="No hay coincidencias" text="Prueba con otro PID, nombre o usuario." />}
      {visible.length > 0 && <div className="table-scroll"><table><thead><tr><th>Proceso</th><th>PID</th><th>Usuario</th><th>CPU</th><th>RAM</th><th>Estado</th><th>Tiempo activo</th><th>Acción</th></tr></thead><tbody>{visible.map((process) => <tr key={`${process.pid}-${process.startTicks}`}><td><span className="process-dot" />{process.name}{process.critical && <span className="critical-chip"><CircleAlert size={12} />Protegido</span>}</td><td className="mono">{process.pid}</td><td>{process.user}{process.requiresPrivileges && <span className="privilege-mark">Privilegiado</span>}</td><td className="mono">{process.cpuAvailable ? percent(process.cpuPercent) : 'Midiendo…'}</td><td><span className="mono">{bytes(process.memoryBytes)}</span><small className="table-secondary">{percent(process.memoryPercent)}</small></td><td><ProcessState state={process.state} /></td><td className="mono">{duration(process.runtimeSeconds)}</td><td><button className="manage-button" onClick={() => setSelected(process)}>Detalles</button></td></tr>)}</tbody></table></div>}
    </section>
    {selected && <ProcessDetailDialog process={selected} onClose={() => setSelected(null)} />}
  </>
}

function ProcessState({ state }: { state: string }) {
  const states: Record<string, string> = { R: 'En ejecución', S: 'Durmiendo', D: 'Espera no interrumpible', Z: 'Zombie', T: 'Detenido', t: 'Trazado', I: 'Inactivo', X: 'Finalizado' }
  return <span className={`process-state state-${state}`}>{states[state] ?? `Estado ${state}`}</span>
}

function ProcessDetailDialog({ process, onClose }: { process: ProcessStats; onClose: () => void }) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const [signal, setSignal] = useState<'SIGTERM' | 'SIGKILL'>('SIGTERM')
  const [confirmed, setConfirmed] = useState(false)
  const [working, setWorking] = useState(false)
  const [result, setResult] = useState<{ success: boolean; message: string } | null>(null)

  useEffect(() => {
    const dialog = dialogRef.current
    dialog?.showModal()
    return () => { if (dialog?.open) dialog.close() }
  }, [])

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!confirmed || working || result?.success || !process.canTerminate) return
    setWorking(true)
    setResult(null)
    try {
      await api.signalProcess(process.pid, process.startTicks, signal)
      setResult({ success: true, message: `${signal} enviado al proceso ${process.pid}. Actualizando su estado.` })
    } catch (error) {
      const message = error instanceof TypeError ? 'Se perdió la conexión. Actualiza la lista antes de repetir la señal.' : error instanceof Error ? error.message : 'No se pudo enviar la señal.'
      setResult({ success: false, message })
    } finally {
      setWorking(false)
      setConfirmed(false)
    }
  }

  return <dialog ref={dialogRef} className="action-dialog process-dialog" aria-labelledby="process-detail-title" onCancel={(event) => { event.preventDefault(); if (!working) onClose() }}>
    <form onSubmit={submit}>
      <div className="dialog-header"><div><div className="eyebrow">Detalle del proceso · PID {process.pid}</div><h2 id="process-detail-title">{process.name}</h2></div><button type="button" className="dialog-close" aria-label="Cerrar" disabled={working} onClick={onClose}>×</button></div>
      <div className="process-detail-grid">
        <div><span>Usuario</span><strong>{process.user}</strong></div><div><span>Estado</span><strong><ProcessState state={process.state} /></strong></div>
        <div><span>CPU</span><strong>{process.cpuAvailable ? percent(process.cpuPercent) : 'Midiendo…'}</strong></div><div><span>RAM</span><strong>{bytes(process.memoryBytes)} · {percent(process.memoryPercent)}</strong></div>
        <div><span>Tiempo de ejecución</span><strong>{duration(process.runtimeSeconds)}</strong></div><div><span>Hilos</span><strong>{process.threads}</strong></div>
      </div>
      {process.critical && <div className="process-warning"><CircleAlert size={16} /><span>Proceso crítico protegido. OriónF no permite enviarle señales.</span></div>}
      {!process.critical && process.requiresPrivileges && <div className="process-warning"><CircleAlert size={16} /><span>Es propiedad de otro usuario. Requiere privilegios especiales; OriónF no eleva permisos de procesos.</span></div>}
      {process.canTerminate && <>
        <label className="action-select-label" htmlFor="process-signal">Señal</label>
        <select id="process-signal" value={signal} disabled={working || result?.success} onChange={(event) => { setSignal(event.target.value as 'SIGTERM' | 'SIGKILL'); setConfirmed(false); setResult(null) }}><option value="SIGTERM">SIGTERM · solicitar cierre limpio</option><option value="SIGKILL">SIGKILL · forzar terminación inmediata</option></select>
        <p className={`action-help ${signal === 'SIGKILL' ? 'danger-copy' : ''}`}>{signal === 'SIGKILL' ? 'SIGKILL no permite guardar datos ni ejecutar limpieza. Esta señal no se puede interceptar.' : 'SIGTERM permite al proceso cerrar conexiones y guardar estado antes de salir.'}</p>
        <label className="confirm-action"><input type="checkbox" checked={confirmed} disabled={working || result?.success} onChange={(event) => setConfirmed(event.target.checked)} /><span>Confirmo enviar <strong>{signal}</strong> a <strong>{process.name} (PID {process.pid})</strong></span></label>
        {result && <div className={`action-result ${result.success ? 'success' : 'failure'}`} role="status" aria-live="polite">{result.message}</div>}
        <div className="dialog-actions"><button type="button" className="secondary-button" disabled={working} onClick={onClose}>Cerrar</button><button type="submit" className={`primary-button ${signal === 'SIGKILL' ? 'destructive-button' : ''}`} disabled={!confirmed || working || result?.success}>{working ? 'Enviando señal…' : `Enviar ${signal}`}</button></div>
      </>}
      {!process.canTerminate && <div className="dialog-actions"><button type="button" className="secondary-button" onClick={onClose}>Cerrar</button></div>}
    </form>
  </dialog>
}

function ServicesPage({ data, error, query, setQuery, items, onRefresh }: { data: Availability<ServiceInfo> | null; error: boolean; query: string; setQuery: (value: string) => void; items: ServiceInfo[]; onRefresh: () => void }) {
  const [selected, setSelected] = useState<ServiceInfo | null>(null)
  return <>
    <PageTitle eyebrow="systemd" title="Servicios" description="Consulta y administración de unidades del sistema" />
    <section className="panel list-panel">
      <div className="list-toolbar"><div><SectionHeading icon={<Workflow size={17} />} title="Unidades de servicio" /><span className="list-count">{data?.available ? `${items.length} resultados · acciones con autorización del sistema` : 'systemd'}</span></div><label className="search-field"><span className="sr-only">Buscar servicios</span><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Buscar servicio…" /></label></div>
      {error && <ErrorBanner text="No se pudo consultar la API local" />}
      {!data && !error && <LoadingState label="Consultando systemd" />}
      {data && !data.available && <Unavailable icon={<Workflow size={22} />} title="systemd no disponible" text={data.message ?? 'No se pudo consultar el gestor de servicios en este entorno.'} />}
      {data?.available && items.length === 0 && <EmptyState title="No hay servicios que coincidan" text="Prueba con otro término de búsqueda." />}
      {data?.available && items.length > 0 && <div className="table-scroll"><table><thead><tr><th>Servicio</th><th>Estado</th><th>Subestado</th><th>Descripción</th><th>Acción</th></tr></thead><tbody>{items.map((service) => <tr key={service.name}><td className="service-name">{service.name}</td><td><StatusPill status={service.active} /></td><td className="muted-cell">{service.sub || '—'}</td><td className="description-cell">{service.description || '—'}</td><td><button className="manage-button" disabled={!/^[A-Za-z0-9][A-Za-z0-9_.@:-]{0,246}\.service$/.test(service.name)} onClick={() => setSelected(service)}>Administrar</button></td></tr>)}</tbody></table></div>}
    </section>
    {selected && <ServiceActionDialog service={selected} onClose={() => setSelected(null)} onRefresh={onRefresh} />}
  </>
}

const serviceActionLabels: Record<ServiceAction, string> = { start: 'Iniciar', stop: 'Detener', restart: 'Reiniciar', enable: 'Habilitar al arrancar', disable: 'Deshabilitar al arrancar' }
const serviceActionHelp: Record<ServiceAction, string> = {
  start: 'Inicia el servicio ahora. No cambia su configuración de arranque.',
  stop: 'Detiene el servicio ahora; las aplicaciones que dependen de él podrían verse afectadas.',
  restart: 'Detiene y vuelve a iniciar el servicio. Puede interrumpir conexiones activas.',
  enable: 'Configura el servicio para que systemd lo inicie durante el arranque.',
  disable: 'Evita que systemd inicie automáticamente este servicio en el próximo arranque.',
}

function ServiceActionDialog({ service, onClose, onRefresh }: { service: ServiceInfo; onClose: () => void; onRefresh: () => void }) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const [action, setAction] = useState<ServiceAction>('restart')
  const [confirmed, setConfirmed] = useState(false)
  const [working, setWorking] = useState(false)
  const [result, setResult] = useState<{ success: boolean; message: string } | null>(null)

  useEffect(() => {
    const dialog = dialogRef.current
    dialog?.showModal()
    return () => { if (dialog?.open) dialog.close() }
  }, [])

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!confirmed || working || result?.success) return
    setWorking(true)
    setResult(null)
    try {
      await api.serviceAction(service.name, action)
      setResult({ success: true, message: `${serviceActionLabels[action]} completado mediante systemd.` })
      onRefresh()
    } catch (error) {
      const message = error instanceof TypeError ? 'Se perdió la conexión. Actualiza el estado antes de repetir la acción, porque no se conoce el resultado.' : error instanceof Error ? error.message : 'No se pudo completar la operación.'
      setResult({ success: false, message })
    } finally {
      setWorking(false)
      setConfirmed(false)
    }
  }

  return <dialog ref={dialogRef} className="action-dialog" aria-labelledby="service-action-title" onCancel={(event) => { event.preventDefault(); if (!working) onClose() }}>
    <form onSubmit={submit}>
      <div className="dialog-header"><div><div className="eyebrow">Operación administrativa</div><h2 id="service-action-title">Administrar servicio</h2></div><button type="button" className="dialog-close" aria-label="Cerrar" disabled={working} onClick={onClose}>×</button></div>
      <div className="target-service"><span>Servicio seleccionado</span><strong>{service.name}</strong><small>{service.description}</small></div>
      <label className="action-select-label" htmlFor="service-action">Acción</label>
      <select id="service-action" value={action} disabled={working || result?.success} onChange={(event) => { setAction(event.target.value as ServiceAction); setConfirmed(false); setResult(null) }}>
        {(Object.keys(serviceActionLabels) as ServiceAction[]).map((item) => <option key={item} value={item}>{serviceActionLabels[item]}</option>)}
      </select>
      <p className="action-help">{serviceActionHelp[action]}</p>
      <label className="confirm-action"><input type="checkbox" checked={confirmed} disabled={working || result?.success} onChange={(event) => setConfirmed(event.target.checked)} /><span>Confirmo <strong>{serviceActionLabels[action].toLowerCase()}</strong> el servicio <strong>{service.name}</strong></span></label>
      <p className="polkit-note">systemd solicitará autorización de PolicyKit si es necesaria. OriónF no solicita ni almacena contraseñas.</p>
      {result && <div className={`action-result ${result.success ? 'success' : 'failure'}`} role="status" aria-live="polite">{result.message}</div>}
      <div className="dialog-actions"><button type="button" className="secondary-button" disabled={working} onClick={onClose}>Cerrar</button><button type="submit" className="primary-button" disabled={!confirmed || working || result?.success}>{working ? 'Esperando autorización…' : `Autorizar y ${serviceActionLabels[action].toLowerCase()}`}</button></div>
    </form>
  </dialog>
}

function DockerPage({ data, error, query, setQuery, items }: { data: Availability<ContainerInfo> | null; error: boolean; query: string; setQuery: (value: string) => void; items: ContainerInfo[] }) {
  return <>
    <PageTitle eyebrow="Contenedores" title="Docker" description="Estado y recursos reportados por Docker" />
    <section className="panel list-panel">
      <div className="list-toolbar"><div><SectionHeading icon={<Layers3 size={17} />} title="Contenedores" /><span className="list-count">{data?.available ? `${items.length} contenedores` : 'Solo consulta · sin acciones'}</span></div><label className="search-field"><span className="sr-only">Buscar contenedores</span><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Buscar contenedor…" /></label></div>
      {error && <ErrorBanner text="No se pudo consultar la API local" />}
      {!data && !error && <LoadingState label="Comprobando disponibilidad de Docker" />}
      {data && !data.available && <Unavailable icon={<Box size={22} />} title="Docker no disponible" text={data.message ?? 'Docker no está instalado o no es accesible para este usuario.'} />}
      {data?.available && items.length === 0 && <EmptyState title="No hay contenedores" text="No se encontraron contenedores para esta búsqueda." />}
      {data?.available && items.length > 0 && <div className="table-scroll"><table><thead><tr><th>Contenedor</th><th>Estado</th><th>Imagen</th><th>CPU</th><th>Memoria</th></tr></thead><tbody>{items.map((item) => <tr key={item.id}><td><strong className="container-name">{item.name}</strong><span className="container-id">{item.id.slice(0, 12)}</span></td><td><StatusPill status={item.state} detail={item.status} /></td><td className="image-cell">{item.image}</td><td className="mono">{item.cpu || '—'}</td><td className="mono">{item.memory || '—'}</td></tr>)}</tbody></table></div>}
    </section>
    <div className="dashboard-note"><Info size={15} /><span>OriónF ejecuta consultas de lectura. No inicia, detiene ni modifica contenedores.</span></div>
  </>
}

function StatusPill({ status, detail }: { status: string; detail?: string }) {
  const active = ['active', 'running'].includes(status.toLowerCase())
  return <span className={`status-pill ${active ? 'active' : 'inactive'}`}><i />{detail ?? status}{detail && <small>{status}</small>}</span>
}

function Marketplace() {
  return <>
    <PageTitle eyebrow="Catálogo informativo" title="Marketplace" description="Aplicaciones conocidas para servidores Linux. Las instalaciones aún no están disponibles." />
    <div className="catalog-grid">{appCatalog.map((app) => <article className="panel catalog-card" key={app.name}><div className="catalog-top"><span className="catalog-mark"><Database size={18} /></span><span className="catalog-category">{app.category}</span></div><h2>{app.name}</h2><p>{app.description}</p><a href={app.url} target="_blank" rel="noreferrer">Sitio oficial <ExternalLink size={14} aria-hidden="true" /></a></article>)}</div>
  </>
}

function AssistantPage() {
  return <>
    <PageTitle eyebrow="Integraciones futuras" title="Asistente IA" description="Un espacio preparado para integrar agentes de desarrollo local." />
    <section className="assistant-panel panel"><div className="assistant-mark"><CircleHelp size={23} /></div><div className="eyebrow">Sin conexión configurada</div><h2>OriónF no está conectado a un agente</h2><p>Esta versión no ejecuta OpenCode ni envía datos del servidor a servicios de IA. La integración con agentes queda pendiente.</p><div className="assistant-status"><span className="status-pill inactive"><i />No conectado</span><span>Sin procesos de IA en ejecución</span></div></section>
  </>
}

function SettingsPage({ theme, setTheme }: { theme: 'dark' | 'light'; setTheme: (theme: 'dark' | 'light') => void }) {
  return <>
    <PageTitle eyebrow="Preferencias locales" title="Ajustes" description="Configuración de esta interfaz en este navegador" />
    <div className="settings-layout">
      <section className="panel settings-panel"><SectionHeading icon={<Sun size={17} />} title="Apariencia" /><p>El tema se guarda localmente en este navegador.</p><div className="theme-options"><button className={`theme-option ${theme === 'dark' ? 'chosen' : ''}`} onClick={() => setTheme('dark')} aria-pressed={theme === 'dark'}><Moon size={19} /><span><strong>Oscuro</strong><small>Fondo de baja luminosidad</small></span>{theme === 'dark' && <Check size={17} />}</button><button className={`theme-option ${theme === 'light' ? 'chosen' : ''}`} onClick={() => setTheme('light')} aria-pressed={theme === 'light'}><Sun size={19} /><span><strong>Claro</strong><small>Interfaz luminosa</small></span>{theme === 'light' && <Check size={17} />}</button></div></section>
      <section className="panel settings-panel"><SectionHeading icon={<Info size={17} />} title="Acerca de OriónF" /><InfoRows rows={[["Versión", '0.1.0'], ['Tipo de aplicación', 'Monitor local de solo lectura'], ['Dirección del backend', '127.0.0.1'], ['Actualización de métricas', 'Cada 3 segundos']]} /><div className="settings-foot"><span className="status-indicator is-live" />No requiere servicios cloud</div></section>
    </div>
  </>
}

function LoadingState({ label }: { label: string }) { return <div className="loading-state" role="status"><span className="loading-line" />{label}</div> }
function EmptyInline({ text }: { text: string }) { return <div className="empty-inline">{text}</div> }
function EmptyState({ title, text }: { title: string; text: string }) { return <div className="empty-state"><PackageOpen size={21} /><strong>{title}</strong><span>{text}</span></div> }
function ErrorBanner({ text }: { text: string }) { return <div className="error-banner" role="status"><span className="status-pill inactive"><i />Aviso</span>{text}</div> }
function Unavailable({ icon, title, text }: { icon: React.ReactNode; title: string; text: string }) { return <div className="unavailable-state"><span className="unavailable-icon">{icon}</span><div><strong>{title}</strong><p>{text}</p></div></div> }
