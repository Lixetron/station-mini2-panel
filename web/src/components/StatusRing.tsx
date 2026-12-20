import type { Tone } from '../lib/format'
import { TONE_COLOR } from '../lib/format'

export interface RingZone {
  id: string
  label: string
  value: string
  tone: Tone
}

interface StatusRingProps {
  zones: RingZone[]
  online: boolean
  demo: boolean
  centerTime: string
}

const SIZE = 148
const CENTER = SIZE / 2
const RADIUS = 52
const STROKE = 9
const CIRC = 2 * Math.PI * RADIUS
const SEGMENT = CIRC / 6
const DASH = SEGMENT - 10

export function StatusRing({ zones, online, demo, centerTime }: StatusRingProps) {
  const summary = zones.map((z) => `${z.label}: ${z.value}`).join(', ')
  return (
    <div className="ring-wrap">
      <svg
        className="ring-svg"
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        role="img"
        aria-label={`Состояние колонки: ${summary}`}
      >
        <circle cx={CENTER} cy={CENTER} r={RADIUS} fill="none" stroke="var(--color-line-soft)" strokeWidth={STROKE} />
        {zones.slice(0, 6).map((zone, index) => (
          <circle
            key={zone.id}
            cx={CENTER}
            cy={CENTER}
            r={RADIUS}
            fill="none"
            stroke={online ? TONE_COLOR[zone.tone] : 'var(--color-line)'}
            strokeWidth={STROKE}
            strokeLinecap="round"
            strokeDasharray={`${DASH} ${CIRC - DASH}`}
            strokeDashoffset={-index * SEGMENT}
            transform={`rotate(-90 ${CENTER} ${CENTER})`}
          />
        ))}
        <text
          x={CENTER}
          y={CENTER - 1}
          textAnchor="middle"
          fontSize={21}
          fill="var(--color-ink)"
          fontFamily="var(--font-mono)"
          letterSpacing="0.5"
        >
          {centerTime}
        </text>
        <text
          x={CENTER}
          y={CENTER + 17}
          textAnchor="middle"
          fontSize={9.5}
          fill="var(--color-muted)"
          letterSpacing="0.7"
        >
          {online ? (demo ? 'ДЕМО' : 'НА СВЯЗИ') : 'ОФЛАЙН'}
        </text>
      </svg>
      <ul className="ring-legend">
        {zones.map((zone) => (
          <li key={zone.id}>
            <a href={`#${zone.id}`} className="ring-legend-item">
              <span
                className="led-dot"
                style={{ background: online ? TONE_COLOR[zone.tone] : 'var(--color-faint)' }}
                aria-hidden="true"
              />
              <span className="ring-legend-label">{zone.label}</span>
              <span className="ring-legend-value">{zone.value}</span>
            </a>
          </li>
        ))}
      </ul>
    </div>
  )
}
