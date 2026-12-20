// LED-like seven-segment readout: a nod to the station's physical clock display.
const SEGMENTS: Record<string, string[]> = {
  '0': ['a', 'b', 'c', 'd', 'e', 'f'],
  '1': ['b', 'c'],
  '2': ['a', 'b', 'g', 'e', 'd'],
  '3': ['a', 'b', 'g', 'c', 'd'],
  '4': ['f', 'g', 'b', 'c'],
  '5': ['a', 'f', 'g', 'c', 'd'],
  '6': ['a', 'f', 'g', 'e', 'c', 'd'],
  '7': ['a', 'b', 'c'],
  '8': ['a', 'b', 'c', 'd', 'e', 'f', 'g'],
  '9': ['a', 'b', 'c', 'd', 'f', 'g'],
  '-': ['g'],
}

const PATHS: Record<string, string> = {
  a: 'M10 6 H38',
  b: 'M40 9 V30',
  c: 'M40 36 V57',
  d: 'M10 60 H38',
  e: 'M8 36 V57',
  f: 'M8 9 V30',
  g: 'M10 33 H38',
}

interface SevenSegProps {
  value: string
  height?: number
  ariaLabel: string
}

export function SevenSeg({ value, height = 64, ariaLabel }: SevenSegProps) {
  const chars = [...value].filter((ch) => ch === '.' || ch === '-' || /\d/.test(ch))
  const widths = chars.map((ch) => (ch === '.' ? 14 : ch === '-' ? 52 : 52))
  const totalWidth = Math.max(1, widths.reduce((sum, w) => sum + w, 0))

  let x = 0
  return (
    <svg
      className="sevenseg"
      viewBox={`0 0 ${totalWidth} 66`}
      style={{ height }}
      role="img"
      aria-label={ariaLabel}
    >
      {chars.map((ch, index) => {
        const offset = x
        x += widths[index]
        if (ch === '.') {
          return (
            <circle
              key={`${index}-dot`}
              cx={offset + 5}
              cy={61}
              r={3.6}
              fill="var(--color-led)"
            />
          )
        }
        const on = new Set(SEGMENTS[ch] ?? [])
        return (
          <g key={`${index}-${ch}`} transform={`translate(${offset} 0)`}>
            {Object.entries(PATHS).map(([name, d]) => (
              <path
                key={name}
                d={d}
                fill="none"
                stroke="var(--color-led)"
                strokeOpacity={on.has(name) ? 1 : 0.08}
                strokeWidth={6}
                strokeLinecap="round"
              />
            ))}
          </g>
        )
      })}
    </svg>
  )
}
