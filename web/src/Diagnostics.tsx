import { useEffect, useState } from 'react'
import { CircleAlert, RefreshCw, ShieldCheck, Stethoscope } from 'lucide-react'
import { api, type DiagnosticFinding, type DiagnosticRun, type DiagnosticsOverview, type RepairRecord } from './api'

const severityLabels: Record<string, string> = {
  confirmed: 'Confirmado', warning: 'Advertencia', suspicions: 'Sospecha', suspicion: 'Sospecha',
}

export function Diagnostics() {
  const [data, setData] = useState<DiagnosticsOverview | null>(null)
  const [error, setError] = useState(false)
  const [running, setRunning] = useState(false)
  const [category, setCategory] = useState('all')
  const [severity, setSeverity] = useState('all')
  const [selected, setSelected] = useState<DiagnosticFinding | null>(null)
  const [repairTarget, setRepairTarget] = useState<{ action: string; target: string; title: string } | null>(null)
  const [repairResult, setRepairResult] = useState<RepairRecord | null>(null)

  const refresh = async () => {
    try {
      setData(await api.diagnostics())
      setError(false)
    } catch {
      setError(true)
    }
  }

  useEffect(() => {
    void refresh()
  }, [])

  useEffect(() => {
    if (!data?.running) return
    const timer = window.setInterval(() => { void refresh() }, 1500)
    return () => window.clearInterval(timer)
  }, [data?.running])

  const run = async () => {
    setRunning(true)
    try {
      await api.diagnosticsRun()
      await refresh()
    } catch (err) {
      setError(true)
    } finally {
      setRunning(false)
    }
  }

  const repair = async () => {
    if (!repairTarget) return
    try {
      const record = await api.diagnosticsRepair(repairTarget.action, repairTarget.target)
      setRepairResult(record)
      setRepairTarget(null)
      await refresh()
    } catch (err) {
      setRepairResult({ id: 'error', startedAt: new Date().toISOString(), action: repairTarget.action, target: repairTarget.target, status: 'failed', message: err instanceof Error ? err.message : 'La reparación no pudo ejecutarse', verified: false, confirmation: true })
      setRepairTarget(null)
    }
  }

  const last: DiagnosticRun | undefined = data?.lastRun
  const findings = (last?.findings ?? []).filter((item) =>
    (category === 'all' || item.category === category) &&
    (severity === 'all' || item.severity === severity)
  )

  return (
    <section className="diagnostics-panel">
      <header className="page-header">
        <div>
          <span className="eyebrow">Diagnóstico local</span>
          <h1><Stethoscope size={24} aria-hidden="true" />Diagnósticos</h1>
        </div>
        <button className="primary-button" onClick={() => void run()} disabled={running || data?.running}>
          <RefreshCw size={16} className={data?.running ? 'spin' : ''} aria-hidden="true" />
          {data?.running ? 'Analizando…' : 'Ejecutar diagnóstico'}
        </button>
      </header>

      {error && <div className="error-banner"><CircleAlert size={18} /><span>No se pudo consultar el motor de diagnóstico.</span></div>}

      <div className="diagnostic-summary">
        <article><span>Estado</span><strong>{data?.running ? 'Analizando' : last ? 'Revisado' : 'Sin ejecutar'}</strong></article>
        <article><span>Problemas</span><strong>{last?.findings.length ?? 0}</strong></article>
        <article><span>Confirmados</span><strong>{last?.counts.confirmed ?? 0}</strong></article>
        <article><span>Advertencias</span><strong>{last?.counts.warning ?? 0}</strong></article>
      </div>

      {last && (
        <div className="diagnostic-checks">
          {last.checks.map((check) => (
            <span key={check.category} className={`check-pill check-${check.status}`}>
              {check.category}: {check.status === 'ok' ? 'sin incidencias' : check.status === 'unavailable' ? 'no disponible' : check.status}
            </span>
          ))}
        </div>
      )}

      <div className="diagnostic-toolbar">
        <select value={category} onChange={(event) => setCategory(event.target.value)} aria-label="Categoría">
          <option value="all">Todas las categorías</option>
          {(data?.categories ?? []).map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
        </select>
        <select value={severity} onChange={(event) => setSeverity(event.target.value)} aria-label="Gravedad">
          <option value="all">Todas las severidades</option>
          <option value="confirmed">Confirmado</option>
          <option value="warning">Advertencia</option>
          <option value="suspicion">Sospecha</option>
        </select>
      </div>

      {findings.length === 0 ? (
        <div className="empty-state"><ShieldCheck size={30} /><p>{last ? 'No hay problemas en los filtros seleccionados.' : 'Ejecuta el diagnóstico para revisar el servidor.'}</p></div>
      ) : (
        <div className="finding-list">
          {findings.map((finding) => (
            <button className="finding-card" key={finding.id} onClick={() => setSelected(finding)}>
              <span className={`severity severity-${finding.severity}`}>{severityLabels[finding.severity] ?? finding.severity}</span>
              <div><strong>{finding.title}</strong><small>{finding.scope} · confianza {finding.confidence}</small></div>
              <span aria-hidden="true">›</span>
            </button>
          ))}
        </div>
      )}

      {selected && (
        <dialog open className="diagnostic-dialog" onCancel={(event) => { event.preventDefault(); setSelected(null) }}>
          <header><div><span className={`severity severity-${selected.severity}`}>{severityLabels[selected.severity]}</span><h2>{selected.title}</h2></div><button onClick={() => setSelected(null)} aria-label="Cerrar">×</button></header>
          <div className="dialog-content">
            <p className="finding-detail"><strong>Alcance:</strong> {selected.scope}</p>
            {selected.detail && <p className="finding-detail">{selected.detail}</p>}
            <p><strong>Causa probable</strong><br />{selected.cause} <small>Confianza: {selected.confidence}</small></p>
            {selected.evidence?.length > 0 && <section><h3>Evidencias reales</h3><dl>{selected.evidence.map((e, index) => <div key={index}><dt>{e.label}</dt><dd>{e.value}<small>{e.source}</small></dd></div>)}</dl></section>}
            {selected.recommendations?.length > 0 && <section><h3>Recomendaciones</h3><ul>{selected.recommendations.map((r, index) => <li key={index}><strong>{r.label}</strong>{r.steps.map((step, stepIndex) => <p key={stepIndex}>{step}</p>)}</li>)}</ul></section>}
            {selected.category === 'services' && <button className="secondary-button" onClick={() => setRepairTarget({ action: 'service-restart', target: selected.id.replace('services.failed-', ''), title: 'Reiniciar servicio systemd' })}>Reparar: reiniciar servicio</button>}
            {selected.category === 'docker' && <button className="secondary-button" onClick={() => setRepairTarget({ action: 'docker-start', target: selected.id.replace('docker.container-', '').replace('docker.restarting-', ''), title: 'Iniciar contenedor' })}>Reparar: iniciar contenedor</button>}
          </div>
        </dialog>
      )}

      {repairTarget && (
        <dialog open className="diagnostic-dialog repair-confirm" onCancel={(event) => { event.preventDefault(); setRepairTarget(null) }}>
          <header><h2>Autorizar reparación</h2><button onClick={() => setRepairTarget(null)} aria-label="Cerrar">×</button></header>
          <div className="dialog-content">
            <p><strong>{repairTarget.title}</strong></p>
            <p>Objetivo: <code>{repairTarget.target}</code></p>
            <p>Se modificará el estado del servicio o contenedor seleccionado. La operación está limitada y se verificará después.</p>
            <div className="repair-actions"><button className="secondary-button" onClick={() => setRepairTarget(null)}>Cancelar</button><button className="primary-button" onClick={() => void repair()}>Confirmar reparación</button></div>
          </div>
        </dialog>
      )}

      {repairResult && (
        <div className={`repair-result repair-${repairResult.status}`}>
          <strong>{repairResult.status === 'completed' ? 'Reparación completada' : 'Reparación no completada'}</strong>
          <p>{repairResult.message}</p>
          <button onClick={() => setRepairResult(null)}>Cerrar</button>
        </div>
      )}

      {(data?.repairs?.length ?? 0) > 0 && (
        <section className="repair-history"><h2>Historial de reparaciones</h2>{(data?.repairs ?? []).slice(0, 10).map((record) => <article key={record.id}><strong>{record.action}</strong><span>{record.status}</span><small>{record.message ?? 'Sin detalle'} · {new Date(record.startedAt).toLocaleString('es-ES')}</small></article>)}</section>
      )}
    </section>
  )
}
