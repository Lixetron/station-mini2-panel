import { useEffect, useState } from 'react'
import type { Health, HistoryResponse, Point, State } from '../types'

const POLL_MS = 2000
const HISTORY_CAP = 300
const GAP_MS = 6000

function mergePoints(existing: Point[], incoming: Point[]): Point[] {
  if (incoming.length === 0) return existing
  const byT = new Map<number, Point>()
  for (const p of existing) byT.set(p.t, p)
  for (const p of incoming) {
    if (p && typeof p.t === 'number' && Number.isFinite(p.t)) byT.set(p.t, p)
  }
  const merged = [...byT.values()].sort((a, b) => a.t - b.t)
  return merged.length > HISTORY_CAP ? merged.slice(merged.length - HISTORY_CAP) : merged
}

export function usePanelData() {
  const [state, setState] = useState<State | null>(null)
  const [history, setHistory] = useState<Point[]>([])
  const [health, setHealth] = useState<Health | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [clockOffset, setClockOffset] = useState(0)

  useEffect(() => {
    let stopped = false
    let timer: number | undefined
    let stream: EventSource | null = null
    const controller = new AbortController()
    let lastT = 0

    const merge = (points: Point[]) => {
      if (points.length === 0) return
      for (const p of points) if (p.t > lastT) lastT = p.t
      setHistory((prev) => mergePoints(prev, points))
    }

    const fetchHistory = async (since: number) => {
      try {
        const res = await fetch(`/api/history?since=${since}`, {
          cache: 'no-store',
          signal: controller.signal,
        })
        if (!res.ok) return
        const data = (await res.json()) as HistoryResponse
        if (stopped) return
        merge(data.points ?? [])
      } catch {
        // The next state update retries a gap fetch if points were missed.
      }
    }

    const applyState = async (data: State) => {
      setState(data)
      setClockOffset(data.now - Date.now())
      setError(null)
      setLoading(false)
      const p = data.point
      if (p && typeof p.t === 'number') {
        if (lastT === 0) {
          merge([p])
        } else if (p.t > lastT) {
          if (p.t - lastT > GAP_MS) {
            await fetchHistory(lastT)
          } else {
            merge([p])
          }
        }
      }
    }

    // Fallback when SSE is unavailable or closed by the server.
    const startPolling = () => {
      const load = async () => {
        try {
          const res = await fetch('/api/state', { cache: 'no-store', signal: controller.signal })
          if (!res.ok) throw new Error(`HTTP ${res.status}`)
          const data = (await res.json()) as State
          if (stopped) return
          await applyState(data)
        } catch (err) {
          if (stopped || (err instanceof DOMException && err.name === 'AbortError')) return
          setError(err instanceof Error ? err.message : 'нет связи')
          setLoading(false)
        } finally {
          if (!stopped) timer = window.setTimeout(load, POLL_MS)
        }
      }
      load()
    }

    const startStream = () => {
      const es = new EventSource('/api/state/stream')
      es.addEventListener('state', (ev) => {
        if (stopped) return
        try {
          void applyState(JSON.parse((ev as MessageEvent).data) as State)
        } catch {
          // Ignore a malformed frame; the next state update replaces it.
        }
      })
      es.onerror = () => {
        if (stopped) return
        if (es.readyState === EventSource.CLOSED) {
          es.close()
          stream = null
          startPolling()
        } else {
          // CONNECTING: EventSource reconnects on its own.
          setError('нет связи')
          setLoading(false)
        }
      }
      return es
    }

    if (typeof EventSource !== 'undefined') {
      stream = startStream()
    } else {
      startPolling()
    }
    fetchHistory(0)
    fetch('/api/health', { cache: 'no-store', signal: controller.signal })
      .then((res) => (res.ok ? res.json() : null))
      .then((data) => {
        if (!stopped && data) setHealth(data as Health)
      })
      .catch(() => {})

    return () => {
      stopped = true
      controller.abort()
      stream?.close()
      if (timer) window.clearTimeout(timer)
    }
  }, [])

  return { state, history, health, error, loading, clockOffset }
}

export function useNow(intervalMs = 1000) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), intervalMs)
    return () => window.clearInterval(id)
  }, [intervalMs])
  return now
}
