import type { ReactNode } from 'react'
import type { Tone } from '../lib/format'

interface PanelProps {
  id: string
  title: string
  meta?: ReactNode
  className?: string
  children: ReactNode
}

export function Panel({ id, title, meta, className = '', children }: PanelProps) {
  const headingId = `${id}-title`
  return (
    <section id={id} className={`panel ${className}`} aria-labelledby={headingId}>
      <header className="panel-head">
        <h2 id={headingId} className="panel-title">
          {title}
        </h2>
        {meta ? <div className="panel-meta">{meta}</div> : null}
      </header>
      {children}
    </section>
  )
}

export function StatusBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span className={`status-badge tone-${tone}`}>
      <span className="led-dot" aria-hidden="true" />
      {children}
    </span>
  )
}
