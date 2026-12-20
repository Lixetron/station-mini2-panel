export type Tone = 'ok' | 'warn' | 'crit' | 'info' | 'muted'

export const TONE_COLOR: Record<Tone, string> = {
  ok: 'var(--color-mint)',
  warn: 'var(--color-amber)',
  crit: 'var(--color-coral)',
  info: 'var(--color-lilac)',
  muted: 'var(--color-faint)',
}

export const kbToMb = (kb: number | null | undefined, digits = 1): string => {
  if (kb == null || !Number.isFinite(kb)) return '—'
  return (kb / 1024).toFixed(digits).replace('.', ',')
}

export const kbToMbNumber = (kb: number): number => kb / 1024

export const ratioPct = (
  part: number | null | undefined,
  total: number | null | undefined,
): number => {
  if (part == null || total == null || total <= 0) return 0
  return Math.max(0, Math.min(100, (part / total) * 100))
}

export const formatPct = (
  part: number | null | undefined,
  total: number | null | undefined,
  digits = 0,
): string => `${ratioPct(part, total).toFixed(digits).replace('.', ',')}%`

export const formatUptime = (sec: number | null | undefined): string => {
  if (sec == null || !Number.isFinite(sec)) return '—'
  const s = Math.max(0, Math.floor(sec))
  if (s < 60) return `${s} с`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m} мин`
  const h = Math.floor(m / 60)
  const mm = m % 60
  if (h < 24) return mm > 0 ? `${h} ч ${mm} мин` : `${h} ч`
  const d = Math.floor(h / 24)
  const hh = h % 24
  return hh > 0 ? `${d} д ${hh} ч` : `${d} д`
}

export const formatAgo = (ms: number | null | undefined, now: number): string => {
  if (ms == null || !Number.isFinite(ms)) return '—'
  const s = Math.floor(Math.max(0, now - ms) / 1000)
  if (s < 1) return 'только что'
  if (s < 60) return `${s} с назад`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m} мин назад`
  const h = Math.floor(m / 60)
  if (h < 24) return `${h} ч назад`
  return `${Math.floor(h / 24)} д назад`
}

const timeFmt = new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit' })
const timeSecFmt = new Intl.DateTimeFormat('ru-RU', {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
})

export const formatTime = (ms: number): string => timeFmt.format(ms)
export const formatTimeSec = (ms: number): string => timeSecFmt.format(ms)

export const formatTemp = (v: number | null | undefined, digits = 1): string => {
  if (v == null || !Number.isFinite(v)) return '—'
  return `${v.toFixed(digits).replace('.', ',')} °C`
}

export const formatTempShort = (v: number | null | undefined): string => {
  if (v == null || !Number.isFinite(v)) return '—'
  return `${Math.round(v)}°`
}

export const playerLabel = (player: string | undefined): string => {
  switch ((player ?? '').toLowerCase()) {
    case 'spotify':
      return 'Spotify'
    case 'yandex':
      return 'Яндекс Музыка'
    case 'youtube':
    case 'ytm':
      return 'YouTube Music'
    case '':
    case 'none':
      return 'Нет активного источника'
    default:
      return player ?? 'Источник'
  }
}

export const playerStateLabel = (state: string | undefined): string => {
  switch ((state ?? '').toLowerCase()) {
    case 'playing':
      return 'играет'
    case 'paused':
      return 'пауза'
    case 'stopped':
      return 'остановлен'
    case 'buffering':
      return 'буферизация'
    case '':
      return '—'
    default:
      return state ?? '—'
  }
}

export const memoryTone = (availPct: number): Tone => {
  if (availPct < 10) return 'crit'
  if (availPct < 20) return 'warn'
  return 'ok'
}

export const diskTone = (freePct: number): Tone => {
  if (freePct < 10) return 'crit'
  if (freePct < 25) return 'warn'
  return 'ok'
}

export const tempTone = (temp: number): Tone => {
  if (temp >= 70) return 'crit'
  if (temp >= 55) return 'warn'
  return 'ok'
}

export const rssiTone = (rssi: number): Tone => {
  if (rssi < -78) return 'crit'
  if (rssi < -68) return 'warn'
  return 'ok'
}

export const toneLabel: Record<Tone, string> = {
  ok: 'норма',
  warn: 'внимание',
  crit: 'критично',
  info: 'данные',
  muted: 'нет данных',
}
