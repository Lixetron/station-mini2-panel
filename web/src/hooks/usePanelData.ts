import { useEffect, useState } from 'react'
import type { Health, State } from '../types'

const POLL_MS = 2000

export function usePanelData() {
  const [state, setState] = useState<State | null>(null)
  const [health, setHealth] = useState<Health | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [clockOffset, setClockOffset] = useState(0)

  useEffect(() => {
    let stopped = false
    let timer: number | undefined
    const controller = new AbortController()

    const load = async () => {
      try {
        const res = await fetch('/api/state', { cache: 'no-store', signal: controller.signal })
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        const data = (await res.json()) as State
        if (stopped) return
        setState(data)
        setClockOffset(data.now - Date.now())
        setError(null)
        setLoading(false)
      } catch (err) {
        if (stopped || (err instanceof DOMException && err.name === 'AbortError')) return
        setError(err instanceof Error ? err.message : 'нет связи')
        setLoading(false)
      } finally {
        if (!stopped) timer = window.setTimeout(load, POLL_MS)
      }
    }

    load()
    fetch('/api/health', { cache: 'no-store', signal: controller.signal })
      .then((res) => (res.ok ? res.json() : null))
      .then((data) => {
        if (!stopped && data) setHealth(data as Health)
      })
      .catch(() => {})

    return () => {
      stopped = true
      controller.abort()
      if (timer) window.clearTimeout(timer)
    }
  }, [])

  return { state, health, error, loading, clockOffset }
}

export function useNow(intervalMs = 1000) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), intervalMs)
    return () => window.clearInterval(id)
  }, [intervalMs])
  return now
}
