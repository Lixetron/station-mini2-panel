import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'

export interface ChartPoint {
  t: number
  v: number
}

interface HistoryChartProps {
  points: ChartPoint[]
  color: string
  unit?: string
  caption: string
  ariaLabel: string
  digits?: number
  height?: number
}

const padLeft = 46
const padRight = 10
const padTop = 10
const padBottom = 22

function useWidth(fallback = 560) {
  const ref = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(fallback)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const update = () => setWidth(Math.max(240, Math.round(el.getBoundingClientRect().width)))
    update()
    const ro = new ResizeObserver(update)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return { ref, width }
}

function fmt(v: number, digits: number) {
  return v.toFixed(digits).replace('.', ',')
}

export function HistoryChart({
  points,
  color,
  unit = '',
  caption,
  ariaLabel,
  digits = 1,
  height = 132,
}: HistoryChartProps) {
  const { ref, width } = useWidth()
  const valid = points.filter((p) => Number.isFinite(p.v))
  const last = valid.length > 0 ? valid[valid.length - 1].v : null

  const innerW = Math.max(1, width - padLeft - padRight)
  const innerH = height - padTop - padBottom

  let content: ReactNode = null
  if (valid.length >= 2) {
    const values = valid.map((p) => p.v)
    let lo = Math.min(...values)
    let hi = Math.max(...values)
    if (hi - lo < 0.5) {
      const mid = (hi + lo) / 2
      lo = mid - 0.25
      hi = mid + 0.25
    } else {
      const pad = (hi - lo) * 0.14
      lo -= pad
      hi += pad
    }
    const t0 = valid[0].t
    const t1 = valid[valid.length - 1].t
    const spanT = Math.max(1, t1 - t0)
    const x = (t: number) => padLeft + ((t - t0) / spanT) * innerW
    const y = (v: number) => padTop + (1 - (v - lo) / (hi - lo)) * innerH

    const line = valid.map((p, i) => `${i === 0 ? 'M' : 'L'}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`).join(' ')
    const area = `${line} L${x(t1).toFixed(1)} ${(padTop + innerH).toFixed(1)} L${x(t0).toFixed(1)} ${(padTop + innerH).toFixed(1)} Z`
    const ticks = [hi, (hi + lo) / 2, lo]
    const midT = t0 + spanT / 2
    const xLabels: { t: number; label: string }[] = [{ t: t0, label: new Date(t0).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }) }]
    if (width >= 420) {
      xLabels.push({ t: midT, label: new Date(midT).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }) })
    }
    xLabels.push({ t: t1, label: new Date(t1).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }) })

    const lastPoint = valid[valid.length - 1]
    content = (
      <svg width={width} height={height} role="img" aria-label={ariaLabel}>
        {ticks.map((tick, i) => (
          <g key={i}>
            <line
              x1={padLeft}
              x2={width - padRight}
              y1={y(tick)}
              y2={y(tick)}
              stroke="var(--color-line-soft)"
              strokeWidth={1}
            />
            <text
              x={padLeft - 8}
              y={y(tick) + 3.5}
              textAnchor="end"
              fontSize={10}
              fill="var(--color-faint)"
              fontFamily="var(--font-mono)"
            >
              {fmt(tick, digits)}
            </text>
          </g>
        ))}
        <path d={area} fill={color} fillOpacity={0.1} />
        <path d={line} fill="none" stroke={color} strokeWidth={1.8} strokeLinejoin="round" strokeLinecap="round" />
        <circle cx={x(lastPoint.t)} cy={y(lastPoint.v)} r={3.4} fill={color} stroke="var(--color-surface)" strokeWidth={2} />
        {xLabels.map((item, i) => (
          <text
            key={i}
            x={Math.min(width - padRight, Math.max(padLeft, x(item.t)))}
            y={height - 6}
            textAnchor={i === 0 ? 'start' : i === xLabels.length - 1 ? 'end' : 'middle'}
            fontSize={10}
            fill="var(--color-faint)"
            fontFamily="var(--font-mono)"
          >
            {item.label}
          </text>
        ))}
      </svg>
    )
  } else {
    content = <div className="chart-empty" style={{ height }}>Недостаточно данных для графика</div>
  }

  return (
    <div className="chart" ref={ref}>
      <div className="chart-meta">
        <span>{caption}</span>
        {last != null ? (
          <span className="chart-last">
            {fmt(last, digits)}
            {unit ? ` ${unit}` : ''}
          </span>
        ) : null}
      </div>
      {content}
    </div>
  )
}
