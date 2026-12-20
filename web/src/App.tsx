import { useMemo } from 'react'
import type { ChartPoint } from './components/HistoryChart'
import { AudioPanel, MemoryPanel, ServicesPanel, StoragePanel, TemperaturePanel } from './components/Panels'
import { StatusRing } from './components/StatusRing'
import type { RingZone } from './components/StatusRing'
import { useNow, usePanelData } from './hooks/usePanelData'
import {
  diskTone,
  formatAgo,
  formatTempShort,
  formatTime,
  formatUptime,
  kbToMb,
  kbToMbNumber,
  memoryTone,
  ratioPct,
  rssiTone,
  tempTone,
} from './lib/format'

export default function App() {
  const { state, health, error, loading, clockOffset } = usePanelData()
  const localNow = useNow(1000)
  const serverNow = localNow + clockOffset
  const snap = state?.snapshot ?? null
  const online = Boolean(state?.online && snap)
  const demo = Boolean(health?.demo)

  const device = snap?.device
  const memory = snap?.memory
  const temp = snap?.temperature_c
  const audio = snap?.audio
  const disks = snap?.disks
  const dataDisk = disks?.find((d) => d.mount === '/data') ?? disks?.[0]
  const rssi = snap?.network?.rssi_dbm
  const history = state?.history ?? []

  const memPct = memory ? ratioPct(memory.available_kb, memory.total_kb) : null
  const diskPct = dataDisk ? ratioPct(dataDisk.avail_kb, dataDisk.total_kb) : null
  const memTone = memPct != null ? memoryTone(memPct) : 'muted'
  const dTone = diskPct != null ? diskTone(diskPct) : 'muted'
  const tTone = temp != null ? tempTone(temp) : 'muted'
  const netTone = rssi != null ? rssiTone(rssi) : 'muted'
  const totalServices = snap?.services?.length ?? 0
  const activeServices = snap?.services?.filter((s) => s.active).length ?? 0
  const svcTone = totalServices === 0 ? 'muted' : activeServices === totalServices ? 'ok' : activeServices === 0 ? 'crit' : 'warn'
  const volumePct = audio ? Math.round((audio.volume / (audio.volume_max && audio.volume_max > 0 ? audio.volume_max : 20)) * 100) : null

  const zones: RingZone[] = [
    { id: 'memory', label: 'ОЗУ', value: memory ? `${kbToMb(memory.available_kb)} МБ` : '—', tone: memTone },
    { id: 'storage', label: 'Диск', value: dataDisk ? `${kbToMb(dataDisk.avail_kb)} МБ` : '—', tone: dTone },
    { id: 'temperature', label: 'Темп', value: temp != null ? formatTempShort(temp) : '—', tone: tTone },
    { id: 'audio', label: 'Звук', value: audio ? (audio.muted ? 'выкл' : `${volumePct}%`) : '—', tone: audio ? 'info' : 'muted' },
    { id: 'device', label: 'Сеть', value: rssi != null ? `${rssi} дБм` : (device?.ip ?? '—'), tone: netTone },
    { id: 'services', label: 'Сервисы', value: totalServices > 0 ? `${activeServices}/${totalServices}` : '—', tone: svcTone },
  ]

  const memChart = useMemo<ChartPoint[]>(
    () => history.filter((p) => typeof p.mem_avail_kb === 'number').map((p) => ({ t: p.t, v: kbToMbNumber(p.mem_avail_kb as number) })),
    [history],
  )
  const tempChart = useMemo<ChartPoint[]>(
    () => history.filter((p) => typeof p.temp_c === 'number').map((p) => ({ t: p.t, v: p.temp_c as number })),
    [history],
  )

  return (
    <div className="min-h-screen bg-ground font-sans text-ink">
      <a href="#main" className="skip-link">Перейти к содержимому</a>
      <div className="app-shell">
        <aside className="sidebar">
          <div className="brand">
            <BrandMark />
            <div>
              <div className="brand-name">Станция Мини 2</div>
              <div className="brand-sub">панель состояния</div>
            </div>
          </div>

          <div className="sidebar-section">
            <h2 className="sidebar-heading">Кольцо состояния</h2>
            <StatusRing zones={zones} online={online} demo={demo} centerTime={formatTime(serverNow)} />
          </div>

          <div className="sidebar-section device-card" id="device">
            <h2 className="sidebar-heading">Устройство</h2>
            <dl className="device-list">
              <div>
                <dt>IP</dt>
                <dd>{device?.ip ?? '—'}</dd>
              </div>
              <div>
                <dt>Прошивка</dt>
                <dd title={device?.firmware}>{shortFirmware(device?.firmware)}</dd>
              </div>
              <div>
                <dt>Uptime</dt>
                <dd>{formatUptime(snap?.uptime_s)}</dd>
              </div>
              <div>
                <dt>Load avg</dt>
                <dd>{snap?.load1 != null ? snap.load1.toFixed(2).replace('.', ',') : '—'}</dd>
              </div>
              <div>
                <dt>Wi-Fi</dt>
                <dd>
                  {rssi != null
                    ? `${rssi} дБм${snap?.network?.ssid ? ` · ${snap.network.ssid}` : ''}`
                    : '—'}
                </dd>
              </div>
            </dl>
          </div>
        </aside>

        <main id="main" className="main">
          <header className="topbar">
            <div>
              <h1 className="page-title">Обзор</h1>
              <p className="page-sub">
                {device?.name ?? 'Станция Мини 2'}
                {device?.ip ? ` · ${device.ip}` : ''}
              </p>
            </div>
            <div className="topbar-right">
              {demo ? <span className="demo-badge">демо-данные</span> : null}
              <span className={`status-pill ${online ? 'is-online' : snap ? 'is-offline' : 'is-idle'}`}>
                <span className="led-dot" aria-hidden="true" />
                {online ? 'на связи' : snap ? 'не в сети' : 'ожидание'}
              </span>
              <span className="updated-at">
                {state?.last_seen ? `обновлено ${formatAgo(state.last_seen, serverNow)}` : 'ожидание данных'}
              </span>
            </div>
          </header>

          {error && !state ? (
            <div className="banner banner-error" role="alert">
              Сервер панели недоступен: {error}. Проверьте, что он запущен.
            </div>
          ) : null}
          {error && state ? (
            <div className="banner banner-error" role="status">
              Нет связи с сервером панели, показаны последние полученные данные.
            </div>
          ) : null}
          {state && snap && !online ? (
            <div className="banner banner-warn" role="status">
              Колонка не на связи · последние данные {formatAgo(state.last_seen, serverNow)}
            </div>
          ) : null}

          {loading && !state ? <div className="loading-block">Загрузка данных…</div> : null}
          {!loading && !snap ? <EmptyState error={error} /> : null}

          {snap ? (
            <>
              <div className="panels-grid grid grid-cols-12 gap-4">
                <MemoryPanel memory={snap.memory} chart={memChart} />
                <TemperaturePanel temp={snap.temperature_c} chart={tempChart} />
                <StoragePanel disks={snap.disks} />
                <AudioPanel audio={snap.audio} />
                <ServicesPanel services={snap.services} processes={snap.processes} />
              </div>
              <footer className="page-foot">
                <span>station-mini2-panel {health?.version ?? '0.1.0'}</span>
                <span>
                  приём данных: POST /api/ingest · обновление каждые 2 с
                  {demo ? ' · демо-режим' : ''}
                </span>
              </footer>
            </>
          ) : null}
        </main>
      </div>
    </div>
  )
}

function shortFirmware(fw: string | undefined): string {
  if (!fw) return '—'
  return fw.length > 22 ? `${fw.slice(0, 10)}…${fw.slice(-3)}` : fw
}

function BrandMark() {
  return (
    <svg className="brand-mark" viewBox="0 0 40 40" aria-hidden="true">
      <circle cx="20" cy="20" r="13" fill="none" stroke="var(--color-line)" strokeWidth="5" />
      <g fill="none" strokeWidth="5" strokeLinecap="round" transform="rotate(-90 20 20)">
        <circle cx="20" cy="20" r="13" stroke="var(--color-mint)" strokeDasharray="9 45" />
        <circle cx="20" cy="20" r="13" stroke="var(--color-amber)" strokeDasharray="9 45" strokeDashoffset="-13.6" />
        <circle cx="20" cy="20" r="13" stroke="var(--color-lilac)" strokeDasharray="9 45" strokeDashoffset="-27.2" />
        <circle cx="20" cy="20" r="13" stroke="var(--color-cyan)" strokeDasharray="9 45" strokeDashoffset="-40.8" />
      </g>
    </svg>
  )
}

function EmptyState({ error }: { error: string | null }) {
  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost:8080'
  const curl = `curl -X POST ${origin}/api/ingest \\\n  -H "Authorization: Bearer $PANEL_TOKEN" \\\n  -H "Content-Type: application/json" \\\n  -d @snapshot.json`
  return (
    <section className="panel empty-state">
      <h2 className="panel-title">{error ? 'Сервер панели недоступен' : 'Данные ещё не пришли'}</h2>
      <p className="empty-text">
        {error
          ? `Не удалось получить состояние с ${origin}. Проверьте, что сервер запущен.`
          : 'Панель работает, но колонка ещё не присылала телеметрию. Запустите агент на колонке или отправьте тестовый снимок:'}
      </p>
      {!error ? (
        <pre className="code-block">
          <code>{curl}</code>
        </pre>
      ) : null}
      <p className="empty-note">
        Для отладки дизайна без колонки запустите сервер с флагом <code>--demo</code>.
      </p>
    </section>
  )
}
