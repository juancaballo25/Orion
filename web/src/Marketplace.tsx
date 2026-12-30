import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { LucideIcon } from 'lucide-react'
import {
  Activity, CircleAlert, Download, ExternalLink, Globe, HardDrive, Music, Network,
  PackageOpen, RefreshCw, Share2, Wallet, Wrench,
} from 'lucide-react'
import { api, type MarketAction, type MarketApp, type MarketEntry, type MarketplaceOverview, type MarketStatus } from './api'
import { EmptyState, ErrorBanner, InfoRows, LoadingState, PageTitle, SectionHeading } from './App'

const categoryMeta: Record<string, { label: string; icon: LucideIcon }> = {
  monitorizacion: { label: 'Monitorización', icon: Activity },
  utilidades: { label: 'Utilidades', icon: Wrench },
  medios: { label: 'Medios', icon: Music },
  productividad: { label: 'Productividad', icon: Wallet },
  sincronizacion: { label: 'Sincronización', icon: Share2 },
  almacenamiento: { label: 'Almacenamiento', icon: HardDrive },
  redes: { label: 'Redes', icon: Network },
}

const statusMeta: Record<MarketStatus, { label: string; tone: string }> = {
  installed: { label: 'Instalada', tone: 'active' },
  installing: { label: 'Instalando', tone: 'progress' },
  updating: { label: 'Actualizando', tone: 'progress' },
  uninstalling: { label: 'Desinstalando', tone: 'progress' },
  failed: { label: 'Con error', tone: 'failed' },
  '': { label: 'No instalada', tone: 'idle' },
}

const isOperating = (status: MarketStatus) => status === 'installing' || status === 'updating' || status === 'uninstalling'

const actionLabels: Record<MarketAction, string> = { install: 'Instalar', update: 'Actualizar', uninstall: 'Desinstalar' }

function MarketProgress({ step, fallback, large = false, live = false }: {
  step?: string
  fallback: string
  large?: boolean
  live?: boolean
}) {
  return (
    <div className={`market-progress${large ? ' large' : ''}`} role="status" aria-live={live ? 'polite' : undefined}>
      <span className="market-progress-bar" />
      <small>{step ?? fallback}</small>
    </div>
  )
}

function MarketPill({ entry }: { entry: MarketEntry }) {
  const meta = statusMeta[entry.state.status] ?? statusMeta['']
  const suffix = entry.state.status === 'installed' && entry.state.version ? `v${entry.state.version}` : entry.updateAvailable ? `v${entry.app.version}` : ''
  const label = entry.updateAvailable && entry.state.status === 'installed' ? 'Actualización disponible' : meta.label
  return <span className={`status-pill market-pill ${meta.tone}`}><i />{label}{suffix && <small>{suffix}</small>}</span>
}

export function Marketplace() {
  const [overview, setOverview] = useState<MarketplaceOverview | null>(null)
  const [failed, setFailed] = useState(false)
  const [query, setQuery] = useState('')
  const [category, setCategory] = useState('todas')
  const [scope, setScope] = useState<'todas' | 'instaladas' | 'actualizables'>('todas')
  const [dialog, setDialog] = useState<{ id: string; action: MarketAction | null } | null>(null)

  const refresh = useCallback(async () => {
    try {
      setOverview(await api.marketplace())
      setFailed(false)
    } catch {
      setFailed(true)
    }
  }, [])

  useEffect(() => { void refresh() }, [refresh])

  const apps = overview?.apps ?? []
  const busy = apps.some((entry) => isOperating(entry.state.status))

  useEffect(() => {
    if (!busy) return
    const timer = window.setInterval(() => { void refresh() }, 1500)
    return () => { window.clearInterval(timer) }
  }, [busy, refresh])

  const categories = useMemo(
    () => Array.from(new Set(apps.map((entry) => entry.app.category))).sort(),
    [apps],
  )
  const visible = apps.filter((entry) => {
    const haystack = `${entry.app.name} ${entry.app.description} ${entry.app.developer} ${entry.app.category}`.toLowerCase()
    if (query.trim() && !haystack.includes(query.trim().toLowerCase())) return false
    if (category !== 'todas' && entry.app.category !== category) return false
    if (scope === 'instaladas' && entry.state.status !== 'installed') return false
    if (scope === 'actualizables' && !entry.updateAvailable) return false
    return true
  })
  const selected = dialog ? apps.find((entry) => entry.app.id === dialog.id) ?? null : null

  return <>
    <PageTitle
      eyebrow="Catálogo verificado"
      title="Marketplace"
      description="Aplicaciones curadas para tu servidor, instaladas con Docker desde manifiestos validados y versionados."
    >
      <button type="button" className="secondary-button" onClick={() => { void refresh() }} disabled={busy}>
        <RefreshCw size={13} aria-hidden="true" /> Actualizar catálogo
      </button>
    </PageTitle>

    {failed && <ErrorBanner text="No se pudo consultar el catálogo local de Orión" />}
    {!overview && !failed && <LoadingState label="Cargando el catálogo" />}

    {overview && <>
      {!overview.available && (
        <div className="market-notice" role="status">
          <CircleAlert size={15} aria-hidden="true" />
          <span><strong>Docker no está disponible.</strong> Puedes consultar el catálogo, pero instalar, actualizar y desinstalar requieren el motor activo. {overview.message}</span>
        </div>
      )}
      <section className="panel list-panel market-panel">
        <div className="list-toolbar">
          <div>
            <SectionHeading icon={<PackageOpen size={17} />} title="Aplicaciones disponibles" />
            <span className="list-count">{visible.length} de {apps.length} · manifiestos versionados</span>
          </div>
          <div className="market-filters">
            <label className="search-field">
              <span className="sr-only">Buscar aplicaciones</span>
              <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Buscar aplicación…" />
            </label>
            <label className="sr-only" htmlFor="market-category">Categoría</label>
            <select id="market-category" value={category} onChange={(event) => setCategory(event.target.value)}>
              <option value="todas">Todas las categorías</option>
              {categories.map((value) => <option key={value} value={value}>{categoryMeta[value]?.label ?? value}</option>)}
            </select>
            <label className="sr-only" htmlFor="market-scope">Estado</label>
            <select id="market-scope" value={scope} onChange={(event) => setScope(event.target.value as typeof scope)}>
              <option value="todas">Todos los estados</option>
              <option value="instaladas">Solo instaladas</option>
              <option value="actualizables">Con actualización</option>
            </select>
          </div>
        </div>
        {apps.length === 0 && <EmptyState title="Catálogo vacío" text="No hay manifiestos disponibles en esta compilación." />}
        {apps.length > 0 && visible.length === 0 && <EmptyState title="Sin coincidencias" text="Prueba con otro término, categoría o estado." />}
        {visible.length > 0 && (
          <div className="catalog-grid market-grid">
            {visible.map((entry) => (
              <MarketCard
                key={entry.app.id}
                entry={entry}
                engineReady={overview.available}
                onOpen={(action) => setDialog({ id: entry.app.id, action })}
              />
            ))}
          </div>
        )}
      </section>
    </>}

    {selected && dialog && (
      <MarketDialog
        key={`${selected.app.id}-${dialog.action ?? 'ficha'}`}
        entry={selected}
        action={dialog.action}
        engineReady={overview?.available ?? false}
        onClose={() => setDialog(null)}
        onRefresh={() => { void refresh() }}
        onOpen={(action) => setDialog({ id: selected.app.id, action })}
      />
    )}
  </>
}

function MarketCard({ entry, engineReady, onOpen }: { entry: MarketEntry; engineReady: boolean; onOpen: (action: MarketAction | null) => void }) {
  const meta = categoryMeta[entry.app.category]
  const Icon = meta?.icon ?? PackageOpen
  const operating = isOperating(entry.state.status)
  const action: MarketAction | null = operating ? null : entry.state.status === 'installed' ? 'update' : 'install'
  const disabled = !engineReady || operating
  return (
    <article className="panel catalog-card">
      <div className="catalog-top">
        <span className="catalog-mark"><Icon size={18} aria-hidden="true" /></span>
        <MarketPill entry={entry} />
      </div>
      <h2>{entry.app.name}</h2>
      <p>{entry.app.description}</p>
      <div className="catalog-meta">
        <span>{entry.app.developer}</span>
        <span>{entry.app.license}</span>
        <span className="mono">v{entry.app.version}</span>
      </div>
      {operating && <MarketProgress step={entry.state.step} fallback="Procesando…" />}
      {entry.state.status === 'failed' && entry.state.error && (
        <p className="catalog-error"><CircleAlert size={13} aria-hidden="true" />{entry.state.error}</p>
      )}
      <div className="catalog-actions">
        <button type="button" className="manage-button" onClick={() => onOpen(null)}>Ver ficha</button>
        {entry.state.status === 'failed' && (
          <button type="button" className="manage-button" disabled={!engineReady} onClick={() => onOpen(entry.state.version ? 'update' : 'install')}>Reintentar</button>
        )}
        {action && (
          <button type="button" className="primary-button small" disabled={disabled} onClick={() => onOpen(action)}>
            <Download size={13} aria-hidden="true" /> {actionLabels[action]}
          </button>
        )}
      </div>
    </article>
  )
}

function resourceRows(app: MarketApp): [string, string][] {
  const env = Object.keys(app.install.env)
  return [
    ['Imagen', app.install.image],
    ['Contenedor', app.install.container],
    ['Puertos (host → contenedor)', app.install.ports.map((port) => `${port.host} → ${port.container}/${port.protocol}`).join(' · ')],
    ['Volúmenes de datos', app.install.volumes.map((volume) => `${volume.name} → ${volume.path}`).join(' · ')],
    ['Variables de entorno', env.length ? env.join(', ') : 'Ninguna'],
    ['Límite de memoria', app.install.memory],
  ]
}

type DialogPhase = 'info' | 'confirm' | 'running' | 'done'

function MarketDialog({ entry, action, engineReady, onClose, onRefresh, onOpen }: {
  entry: MarketEntry
  action: MarketAction | null
  engineReady: boolean
  onClose: () => void
  onRefresh: () => void
  onOpen: (action: MarketAction | null) => void
}) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const [phase, setPhase] = useState<DialogPhase>(action ? 'confirm' : 'info')
  const [confirmed, setConfirmed] = useState(false)
  const [purge, setPurge] = useState(false)
  const [op, setOp] = useState('')
  const [requestError, setRequestError] = useState('')
  const [result, setResult] = useState<{ success: boolean; message: string } | null>(null)
  const status = entry.state.status

  useEffect(() => {
    const dialog = dialogRef.current
    dialog?.showModal()
    return () => { if (dialog?.open) dialog.close() }
  }, [])

  // El backend confirma el final de la operación mediante el identificador "op".
  useEffect(() => {
    if (phase !== 'running' || !action || !op) return
    const own = entry.state.op === op
    const finish = (success: boolean, message: string) => {
      setPhase('done')
      setResult({ success, message })
      if (success) onRefresh()
    }
    if (action === 'uninstall') {
      if (status === '') {
        finish(true, `${entry.app.name} se desinstaló. ${purge ? 'Los volúmenes también se eliminaron.' : 'Tus datos se conservaron en los volúmenes; puedes eliminarlos desde Docker.'}`)
      } else if (own && status === 'failed') {
        finish(false, entry.state.error ?? 'La desinstalación falló; revisa el estado en la página Docker.')
      }
      return
    }
    if (own && status === 'installed') {
      finish(true, `${entry.app.name} ${action === 'install' ? 'instalada' : 'actualizada'} en la versión ${entry.app.version}.`)
    } else if (own && status === 'failed') {
      finish(false, entry.state.error ?? 'La operación falló; revisa el estado en la página Docker.')
    }
  }, [phase, action, op, status, entry, purge, onRefresh])

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!action || !confirmed || phase !== 'confirm') return
    setRequestError('')
    try {
      const response = await api.marketplaceAction(entry.app.id, action, action === 'uninstall' && purge)
      setOp(response.op ?? '')
      setPhase('running')
      onRefresh()
    } catch (error) {
      setRequestError(error instanceof Error ? error.message : 'No se pudo iniciar la operación.')
    }
  }

  const meta = categoryMeta[entry.app.category]
  const Icon = meta?.icon ?? PackageOpen
  const operating = isOperating(status)

  return (
    <dialog ref={dialogRef} className="action-dialog market-dialog" aria-labelledby="market-dialog-title" onCancel={(event) => { event.preventDefault(); if (phase !== 'running') onClose() }}>
      <form onSubmit={submit}>
        <div className="dialog-header">
          <div>
            <div className="eyebrow">{phase === 'info' ? `${meta?.label ?? entry.app.category} · ficha de la aplicación` : `${actionLabels[action ?? 'install']} aplicación`}</div>
            <h2 id="market-dialog-title">{entry.app.name}</h2>
          </div>
          <button type="button" className="dialog-close" aria-label="Cerrar" disabled={phase === 'running'} onClick={onClose}>×</button>
        </div>

        {phase === 'info' && (
          <div className="market-detail">
            <div className="market-detail-head">
              <span className="catalog-mark"><Icon size={18} aria-hidden="true" /></span>
              <MarketPill entry={entry} />
            </div>
            <p className="market-description">{entry.app.description}</p>
            <InfoRows rows={[
              ['Desarrollador', entry.app.developer],
              ['Licencia', entry.app.license],
              ['Versión del catálogo', `v${entry.app.version}`],
              ['Versión instalada', entry.state.version ? `v${entry.state.version}` : 'No instalada'],
              ['Compatibilidad', entry.app.compatibility],
              ['Mantenimiento', entry.app.maintained ? 'Activo' : 'Sin mantenimiento confirmado'],
              ['Verificado el', entry.app.verifiedOn],
            ]} />
            <div className="dialog-subheading"><h3>Requisitos</h3></div>
            <ul className="market-list">{entry.app.requirements.map((item) => <li key={item}>{item}</li>)}</ul>
            <div className="dialog-subheading"><h3>Qué usa en tu servidor</h3></div>
            <InfoRows rows={resourceRows(entry.app)} />
            <div className="dialog-subheading"><h3>Enlaces oficiales</h3></div>
            <div className="market-links">
              <a href={entry.app.repository} target="_blank" rel="noreferrer">Repositorio <ExternalLink size={13} aria-hidden="true" /></a>
              <a href={entry.app.homepage} target="_blank" rel="noreferrer">Sitio oficial <Globe size={13} aria-hidden="true" /></a>
            </div>
            {entry.state.status === 'failed' && entry.state.error && <div className="action-result failure" role="status">{entry.state.error}</div>}
            {operating && <MarketProgress step={entry.state.step} fallback="Procesando…" />}
            <div className="dialog-actions">
              <button type="button" className="secondary-button" onClick={onClose}>Cerrar</button>
              {status === 'installed' && (
                <button type="button" className="secondary-button" disabled={!engineReady} onClick={() => onOpen('uninstall')}>Desinstalar</button>
              )}
              {status === 'installed' && (
                <button type="button" className="primary-button" disabled={!engineReady} onClick={() => onOpen('update')}>
                  {entry.updateAvailable ? `Actualizar a v${entry.app.version}` : 'Actualizar'}
                </button>
              )}
              {status !== 'installed' && (
                <button type="button" className="primary-button" disabled={!engineReady} onClick={() => onOpen(status === 'failed' && entry.state.version ? 'update' : 'install')}>
                  {status === 'failed' ? 'Reintentar' : 'Instalar'}
                </button>
              )}
            </div>
            {!engineReady && <p className="polkit-note">Las acciones están desactivadas porque el motor de Docker no está disponible.</p>}
          </div>
        )}

        {phase !== 'info' && action && (
          <div className="market-detail">
            <div className="target-service">
              <span>{actionLabels[action]} · {entry.app.name}</span>
              <strong className="mono">{entry.app.install.image}</strong>
              <small>{entry.app.description}</small>
            </div>

            {phase === 'confirm' && (
              <>
                <ul className="market-list">
                  <li>Puertos: {entry.app.install.ports.map((port) => `${port.host} → ${port.container}/${port.protocol}`).join(', ')}</li>
                  <li>Volúmenes: {entry.app.install.volumes.map((volume) => `${volume.name} (${volume.path})`).join(', ')}</li>
                  <li>Límite de memoria: {entry.app.install.memory} · contenedor <span className="mono">{entry.app.install.container}</span></li>
                  <li>{action === 'uninstall' ? 'Se ejecuta con la identidad del usuario actual, sin shell ni elevación a root.' : 'Orión valida el manifiesto y ejecuta los subcomandos Docker permitidos, sin shell ni elevación a root.'}</li>
                </ul>
                {action === 'uninstall' && (
                  <label className="confirm-action">
                    <input type="checkbox" checked={purge} disabled={operating} onChange={(event) => setPurge(event.target.checked)} />
                    <span>Eliminar también los datos de <strong>{entry.app.install.volumes.map((volume) => volume.name).join(', ')}</strong>. Desactivado por defecto: sin marcarlo, los volúmenes se conservan.</span>
                  </label>
                )}
                <label className="confirm-action">
                  <input type="checkbox" checked={confirmed} onChange={(event) => setConfirmed(event.target.checked)} />
                  <span>Confirmo <strong>{actionLabels[action].toLowerCase()}</strong> de <strong>{entry.app.name}</strong>.</span>
                </label>
                <p className="polkit-note">La operación queda registrada en el backend con su resultado. No se guardan credenciales.</p>
                {requestError && <div className="action-result failure" role="alert">{requestError}</div>}
                <div className="dialog-actions">
                  <button type="button" className="secondary-button" onClick={() => onOpen(null)}>Volver a la ficha</button>
                  <button type="submit" className={`primary-button ${action === 'uninstall' ? 'destructive-button' : ''}`} disabled={!confirmed}>
                    {actionLabels[action]} {entry.app.name}
                  </button>
                </div>
              </>
            )}

            {phase === 'running' && (
              <>
                <MarketProgress step={entry.state.step} fallback="Preparando la operación…" large live />
                <p className="polkit-note">La operación no se puede cancelar una vez iniciada. Cierra esta ventana si quieres seguir consultando el catálogo: el progreso sigue en la tarjeta.</p>
                <div className="dialog-actions">
                  <button type="button" className="secondary-button" onClick={onClose}>Ver catálogo</button>
                </div>
              </>
            )}

            {phase === 'done' && result && (
              <>
                <div className={`action-result ${result.success ? 'success' : 'failure'}`} role="status">{result.message}</div>
                <div className="dialog-actions">
                  <button type="button" className="secondary-button" onClick={onClose}>Cerrar</button>
                  <button type="button" className="primary-button" onClick={() => { onRefresh(); onOpen(null) }}>Ver ficha</button>
                </div>
              </>
            )}
          </div>
        )}
      </form>
    </dialog>
  )
}
