import { useState } from 'react'
import type { Audio, Disk, Memory, Music, Process, Service } from '../types'
import type { Tone } from '../lib/format'
import {
  TONE_COLOR,
  formatPct,
  formatTemp,
  kbToMb,
  memoryTone,
  playerLabel,
  playerStateLabel,
  ratioPct,
  toneLabel,
} from '../lib/format'
import { HistoryChart } from './HistoryChart'
import type { ChartPoint } from './HistoryChart'
import { Panel, StatusBadge } from './Panel'
import { SevenSeg } from './SevenSeg'

function EmptyHint({ children }: { children: string }) {
  return <p className="empty-hint">{children}</p>
}

interface NowPlayingPanelProps {
  music?: Music
}

function TrackCover({ src, alt }: { src?: string; alt: string }) {
  const [failed, setFailed] = useState(false)
  if (src && !failed) {
    return (
      <img
        src={src}
        alt={alt}
        loading="lazy"
        referrerPolicy="no-referrer"
        onError={() => setFailed(true)}
      />
    )
  }
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <path d="M9 18V5l12-2v13" />
      <circle cx="6" cy="18" r="3" />
      <circle cx="18" cy="16" r="3" />
    </svg>
  )
}

export function NowPlayingPanel({ music }: NowPlayingPanelProps) {
  if (!music) {
    return (
      <Panel id="music" title="Сейчас играет" className="span-12">
        <EmptyHint>Сейчас ничего не играет.</EmptyHint>
      </Panel>
    )
  }
  const title = music.title || 'Трек без названия'
  const artist = music.artist || 'Исполнитель неизвестен'

  return (
    <Panel
      id="music"
      title="Сейчас играет"
      className="span-12"
      meta={
        <div className="np-badges">
          <span className={`music-source ${music.source === 'spotify' ? 'spotify' : 'yandex'}`}>
            <span className="led-dot" aria-hidden="true" />
            {playerLabel(music.source)}
          </span>
          <StatusBadge tone={music.state === 'playing' ? 'ok' : 'muted'}>{playerStateLabel(music.state)}</StatusBadge>
        </div>
      }
    >
      <div className="now-playing">
        <div className="np-cover">
          <TrackCover
            key={music.cover_url ?? 'none'}
            src={music.cover_url}
            alt={music.album ? `Обложка альбома «${music.album}»` : `Обложка трека «${title}»`}
          />
        </div>
        <div className="np-info">
          <div className="np-title">{title}</div>
          <div className="np-artist">{artist}</div>
          {music.album ? <div className="np-album">{music.album}</div> : null}
        </div>
      </div>
    </Panel>
  )
}

interface MemoryPanelProps {
  memory?: Memory
  chart: ChartPoint[]
}

export function MemoryPanel({ memory, chart }: MemoryPanelProps) {
  const tone: Tone = memory ? memoryTone(ratioPct(memory.available_kb, memory.total_kb)) : 'muted'
  if (!memory) {
    return (
      <Panel id="memory" title="Память" className="span-7">
        <EmptyHint>Агент пока не присылает данные о памяти.</EmptyHint>
      </Panel>
    )
  }
  const total = memory.total_kb
  const avail = memory.available_kb
  const used = Math.max(0, total - avail)
  const availPct = ratioPct(avail, total)
  const usedPct = 100 - availPct
  const free = memory.free_kb ?? 0
  const cached = memory.cached_kb ?? 0
  const buffers = memory.buffers_kb ?? 0

  return (
    <Panel
      id="memory"
      title="Память"
      className="span-7"
      meta={<StatusBadge tone={tone}>{tone === 'ok' ? 'достаточно' : toneLabel[tone]}</StatusBadge>}
    >
      <div className="mem-top">
        <div>
          <div className="metric-label">Доступно</div>
          <div className="metric-value">
            <span className="metric-number">{kbToMb(avail)}</span>
            <span className="metric-unit">МБ</span>
          </div>
          <div className="metric-sub">
            из {kbToMb(total)} МБ · {formatPct(avail, total)} свободно для приложений
          </div>
        </div>
        <dl className="mini-stats">
          <div>
            <dt>Занято</dt>
            <dd>{kbToMb(used)} МБ</dd>
          </div>
          <div>
            <dt>Кэш</dt>
            <dd>{kbToMb(cached)} МБ</dd>
          </div>
          <div>
            <dt>Свободно</dt>
            <dd>{kbToMb(free)} МБ</dd>
          </div>
        </dl>
      </div>

      <div
        className="alloc-bar"
        role="img"
        aria-label={`Память: доступно ${formatPct(avail, total)}, занято ${formatPct(used, total)}`}
      >
        <span className="alloc-avail" style={{ width: `${availPct}%` }} />
        <span className="alloc-used" style={{ width: `${usedPct}%` }} />
      </div>
      <div className="alloc-legend">
        <span>
          <i style={{ background: 'var(--color-mint)' }} />
          Доступно {kbToMb(avail)} МБ
        </span>
        <span>
          <i style={{ background: 'var(--color-line)' }} />
          Занято {kbToMb(used)} МБ
        </span>
        {buffers > 0 ? <span className="alloc-extra">буферы {kbToMb(buffers)} МБ</span> : null}
      </div>

      <HistoryChart
        points={chart}
        color="var(--color-mint)"
        unit="МБ"
        caption="Доступная память · последние 10 минут"
        ariaLabel="График доступной памяти за последние 10 минут"
      />
    </Panel>
  )
}

interface TemperaturePanelProps {
  temp?: number
  chart: ChartPoint[]
}

export function TemperaturePanel({ temp, chart }: TemperaturePanelProps) {
  if (temp == null) {
    return (
      <Panel id="temperature" title="Температура" className="span-5">
        <EmptyHint>Агент пока не присылает температуру.</EmptyHint>
      </Panel>
    )
  }
  const tone: Tone = temp >= 70 ? 'crit' : temp >= 55 ? 'warn' : 'ok'
  const clamped = Math.max(30, Math.min(90, temp))
  const markerPct = ((clamped - 30) / 60) * 100

  return (
    <Panel
      id="temperature"
      title="Температура"
      className="span-5"
      meta={<StatusBadge tone={tone}>{tone === 'ok' ? 'норма' : tone === 'warn' ? 'тепло' : 'горячо'}</StatusBadge>}
    >
      <div className="temp-top">
        <SevenSeg value={String(Math.round(temp))} height={72} ariaLabel={`Температура ${Math.round(temp)} градусов`} />
        <div className="temp-info">
          <div className="metric-label">SoC · soc_thermal</div>
          <div className="temp-exact">{formatTemp(temp)}</div>
          <div className="metric-sub">норма до 55 °C, критично после 70 °C</div>
        </div>
      </div>
      <div className="temp-scale-wrap">
        <div className="temp-scale" role="img" aria-label={`Температурная шкала, текущее значение ${Math.round(temp)} градусов`}>
          <span className="zone zone-ok" style={{ width: `${(25 / 60) * 100}%` }} />
          <span className="zone zone-warn" style={{ width: `${(15 / 60) * 100}%` }} />
          <span className="zone zone-crit" style={{ width: `${(20 / 60) * 100}%` }} />
          <span className="temp-marker" style={{ left: `${markerPct}%` }} />
        </div>
        <div className="temp-ticks">
          <span style={{ left: '0%' }}>30</span>
          <span style={{ left: `${(25 / 60) * 100}%` }}>55</span>
          <span style={{ left: `${(40 / 60) * 100}%` }}>70</span>
          <span style={{ left: '100%' }}>90</span>
        </div>
      </div>
      <HistoryChart
        points={chart}
        color="var(--color-led)"
        unit="°C"
        caption="Температура · последние 10 минут"
        ariaLabel="График температуры за последние 10 минут"
      />
    </Panel>
  )
}

interface StoragePanelProps {
  disks?: Disk[]
}

export function StoragePanel({ disks }: StoragePanelProps) {
  const main = disks?.find((d) => d.mount === '/data') ?? disks?.[0]
  if (!main) {
    return (
      <Panel id="storage" title="Хранилище" className="span-7">
        <EmptyHint>Агент пока не присылает данные о дисках.</EmptyHint>
      </Panel>
    )
  }
  const tmp = disks?.find((d) => d.mount === '/tmp')
  const showTmp = tmp != null && tmp.mount !== main.mount
  const availPct = ratioPct(main.avail_kb, main.total_kb)
  const tone: Tone = availPct < 10 ? 'crit' : availPct < 25 ? 'warn' : 'ok'
  const used = main.used_kb ?? Math.max(0, main.total_kb - main.avail_kb)
  const usedPct = Math.min(ratioPct(used, main.total_kb), 100 - availPct)

  return (
    <Panel
      id="storage"
      title="Хранилище"
      className="span-7"
      meta={<StatusBadge tone={tone}>{tone === 'ok' ? 'запас есть' : tone === 'warn' ? 'мало места' : 'критично'}</StatusBadge>}
    >
      <div className="disk-main">
        <div className="disk-head">
          <div>
            <div className="disk-mount">{main.mount}</div>
            <div className="metric-label">Флеш-память колонки</div>
          </div>
          <div className="disk-free">
            <span className="metric-number">{kbToMb(main.avail_kb)}</span>
            <span className="metric-unit">МБ свободно</span>
          </div>
        </div>
        <div
          className="alloc-bar"
          role="img"
          aria-label={`${main.mount}: занято ${formatPct(used, main.total_kb)}, свободно ${formatPct(main.avail_kb, main.total_kb)}`}
        >
          <span className="alloc-used" style={{ width: `${usedPct}%`, background: TONE_COLOR[tone] }} />
          <span className="alloc-avail" style={{ width: `${availPct}%` }} />
        </div>
        <div className="disk-sub">
          занято {kbToMb(used)} из {kbToMb(main.total_kb)} МБ · свободно {formatPct(main.avail_kb, main.total_kb, 1)}
        </div>
        {tone !== 'ok' ? (
          <div className={`insight tone-${tone}`}>
            <span className="led-dot" aria-hidden="true" />
            {tone === 'warn'
              ? 'Свободно меньше 25% — флеш почти заполнен, следите за кэшами и логами.'
              : 'Свободно меньше 10% — место заканчивается.'}
          </div>
        ) : null}
      </div>

      {showTmp && tmp ? (
        <div className="disk-row">
          <div className="disk-row-head">
            <span className="disk-mount">{tmp.mount}</span>
            <span className="disk-row-meta">
              tmpfs · {kbToMb(tmp.avail_kb)} МБ свободно из {kbToMb(tmp.total_kb)} МБ
            </span>
          </div>
          <div className="alloc-bar slim">
            <span
              className="alloc-used"
              style={{ width: `${ratioPct(tmp.total_kb - tmp.avail_kb, tmp.total_kb)}%`, background: 'var(--color-cyan)' }}
            />
          </div>
        </div>
      ) : null}
    </Panel>
  )
}

interface AudioPanelProps {
  audio?: Audio
}

export function AudioPanel({ audio }: AudioPanelProps) {
  if (!audio) {
    return (
      <Panel id="audio" title="Звук" className="span-5">
        <EmptyHint>Агент пока не присылает данные о звуке.</EmptyHint>
      </Panel>
    )
  }
  const max = audio.volume_max && audio.volume_max > 0 ? audio.volume_max : 20
  const volume = Math.max(0, Math.min(max, audio.volume))
  const volumePct = Math.round((volume / max) * 100)
  const steps = Array.from({ length: max }, (_, i) => i < volume)

  return (
    <Panel
      id="audio"
      title="Звук"
      className="span-5"
      meta={
        audio.muted ? (
          <StatusBadge tone="warn">выключен</StatusBadge>
        ) : (
          <StatusBadge tone="info">{playerLabel(audio.player)}</StatusBadge>
        )
      }
    >
      <div className="audio-top">
        <SevenSeg value={String(volumePct)} height={56} ariaLabel={`Громкость ${volumePct}%`} />
        <div className="audio-info">
          <div className="audio-level">
            <span className="metric-number">{volume}</span>
            <span className="metric-unit">из {max} шагов</span>
          </div>
          <div className="metric-label">Уровень громкости колонки</div>
        </div>
      </div>

      <div className="volume-steps" role="img" aria-label={`Громкость ${volume} из ${max} шагов`}>
        {steps.map((on, i) => (
          <span key={i} className={on ? 'vol-step on' : 'vol-step'} />
        ))}
      </div>

      <div className="audio-player">
        <div>
          <div className="metric-label">Источник</div>
          <div className="player-line">
            <span
              className="led-dot"
              style={{ background: audio.player && audio.player !== 'none' ? 'var(--color-lilac)' : 'var(--color-faint)' }}
              aria-hidden="true"
            />
            <span className="player-name">{playerLabel(audio.player)}</span>
            {audio.state ? <span className="player-state">· {playerStateLabel(audio.state)}</span> : null}
          </div>
        </div>
        {audio.player_volume != null ? (
          <div className="player-side">
            <div className="metric-label">Soloist</div>
            <div className="player-side-value">{audio.player_volume}%</div>
          </div>
        ) : null}
      </div>
    </Panel>
  )
}

interface ServicesPanelProps {
  services?: Service[]
  processes?: Process[]
}

export function ServicesPanel({ services, processes }: ServicesPanelProps) {
  if (!services || services.length === 0) {
    return (
      <Panel id="services" title="Сервисы" className="span-12">
        <EmptyHint>Агент пока не присылает список сервисов.</EmptyHint>
      </Panel>
    )
  }
  const active = services.filter((s) => s.active).length
  const total = services.length
  const tone: Tone = active === total ? 'ok' : active === 0 ? 'crit' : 'warn'
  const top = [...(processes ?? [])].sort((a, b) => b.rss_kb - a.rss_kb).slice(0, 6)
  const maxRss = top.length > 0 ? top[0].rss_kb : 1

  return (
    <Panel
      id="services"
      title="Сервисы"
      className="span-12"
      meta={<StatusBadge tone={tone}>{active} из {total} работают</StatusBadge>}
    >
      <div className={top.length > 0 ? 'services-grid' : 'services-grid single'}>
        <div className="table-wrap">
          <table className="services-table">
            <thead>
              <tr>
                <th scope="col">Сервис</th>
                <th scope="col">Состояние</th>
                <th scope="col" className="num">Память</th>
              </tr>
            </thead>
            <tbody>
              {services.map((svc) => (
                <tr key={svc.name}>
                  <td>
                    <div className="svc-name">
                      <span
                        className="led-dot"
                        style={{ background: svc.active ? 'var(--color-mint)' : 'var(--color-coral)' }}
                        aria-hidden="true"
                      />
                      <span>{svc.label || svc.name}</span>
                    </div>
                    {svc.label && svc.label !== svc.name ? <div className="svc-id">{svc.name}</div> : null}
                  </td>
                  <td className={svc.active ? 'svc-on' : 'svc-off'}>{svc.active ? 'работает' : 'остановлен'}</td>
                  <td className="num mono">{svc.rss_kb != null ? `${kbToMb(svc.rss_kb)} МБ` : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {top.length > 0 ? (
          <div className="proc-block">
            <h3 className="sub-title">Крупнейшие процессы</h3>
            <ul className="proc-list">
              {top.map((proc, index) => (
                <li key={`${proc.name}-${index}`} className="proc-row">
                  <div className="proc-head">
                    <span className="proc-name">{proc.name}</span>
                    <span className="proc-rss">{kbToMb(proc.rss_kb)} МБ</span>
                  </div>
                  <div className="proc-track">
                    <span
                      className="proc-fill"
                      style={{ width: `${Math.max(3, (proc.rss_kb / maxRss) * 100)}%` }}
                    />
                  </div>
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </div>
    </Panel>
  )
}
