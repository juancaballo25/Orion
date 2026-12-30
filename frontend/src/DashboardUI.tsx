import { useMemo, type ButtonHTMLAttributes, type ReactNode } from 'react'

const number = new Intl.NumberFormat('es-ES', { maximumFractionDigits: 1 })

export function Button({ className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return <button className={`dashboard-button ${className}`} {...props} />
}

export function Navigation({ className, label, children }: { className: string; label: string; children: ReactNode }) {
  return <nav className={className} aria-label={label}>{children}</nav>
}

export function Card({ className = '', children }: { className?: string; children: ReactNode }) {
  return <article className={`panel dashboard-card ${className}`}>{children}</article>
}

export function StatusChip({ active, children }: { active: boolean; children: ReactNode }) {
  return <span className={`dashboard-status-chip ${active ? 'active' : 'inactive'}`}>
    <span className="status-indicator" aria-hidden="true" />{children}
  </span>
}

export function MetricChart({ values }: { values: number[] }) {
  const line = useMemo(() => {
    if (!values.length) return ''
    const points = values.map((value, index) => `${values.length === 1 ? 10 : 10 + (index / (values.length - 1)) * 380},${94 - (Math.max(0, Math.min(value, 100)) / 100) * 76}`)
    return points.join(' ')
  }, [values])
  const latest = values.at(-1) ?? 0
  const x = 390
  const y = 94 - (Math.max(0, Math.min(latest, 100)) / 100) * 76

  return <div className="chart-wrap" role="img" aria-label={values.length ? `Historial de uso de CPU, valor actual ${number.format(latest)} %` : 'Esperando primera muestra de uso de CPU'}>
    <svg viewBox="0 0 400 112" preserveAspectRatio="none" aria-hidden="true">
      {[18, 43, 68, 94].map((lineY) => <line key={lineY} x1="0" x2="400" y1={lineY} y2={lineY} className="chart-grid" />)}
      {line && <><polyline points={`10,94 ${line} 390,94`} className="chart-area" /><polyline points={line} className="chart-line" /><circle cx={x} cy={y} r="3.5" className="chart-point" /></>}
    </svg>
    {!values.length && <span className="chart-empty">Esperando primera muestra…</span>}
    <div className="chart-scale"><span>100 %</span><span>50 %</span><span>0 %</span></div>
  </div>
}
