import { useEffect } from 'react'
import { api } from './api'
import { pageCategory } from './telemetry'
import type { User } from './types'

export function useProductAnalytics(user: User | null, path: string) {
  useEffect(() => {
    if (!user) return
    let enabled = false,
      disposed = false
    const key = `analytics-session:${user.id}`
    let sessionId: string = crypto.randomUUID()
    try {
      const saved = JSON.parse(sessionStorage.getItem(key) ?? 'null') as { id: string; seen: number } | null
      if (saved && Date.now() - saved.seen < 1800000) sessionId = saved.id
      sessionStorage.setItem(key, JSON.stringify({ id: sessionId, seen: Date.now() }))
    } catch {
      /* Browsers may disable session storage. */
    }
    let activeAt = Date.now()
    const activity = () => {
      activeAt = Date.now()
    }
    const send = (name: string, page = pageCategory(), durationSeconds = 0) => {
      if (!enabled || disposed) return
      try {
        sessionStorage.setItem(key, JSON.stringify({ id: sessionId, seen: Date.now() }))
      } catch {
        /* Analytics must never interrupt editing. */
      }
      const device = innerWidth < 600 ? 'mobile' : innerWidth < 1000 ? 'tablet' : 'desktop'
      // Never send paths, note IDs, titles, Markdown, keystrokes or user-agent strings.
      void api('/insights/events', 'POST', {
        id: crypto.randomUUID(),
        sessionId,
        name,
        page,
        device,
        durationSeconds,
      }).catch(() => undefined)
    }
    const action = (event: Event) => {
      const detail = (event as CustomEvent<{ name: string }>).detail
      send(detail.name)
    }
    const consent = (event: Event) => {
      enabled = (event as CustomEvent<boolean>).detail
      if (enabled) send('page_view')
    }
    void api<{ summary: { consent: boolean } }>('/insights/me')
      .then((r) => {
        if (!disposed) {
          enabled = r.summary.consent
          send('page_view')
        }
      })
      .catch(() => undefined)
    window.addEventListener('product-action', action)
    window.addEventListener('analytics-consent', consent)
    window.addEventListener('pointerdown', activity)
    window.addEventListener('keydown', activity)
    const timer = setInterval(() => {
      if (document.visibilityState === 'visible' && Date.now() - activeAt < 60000)
        send('session_heartbeat', pageCategory(), 30)
    }, 30000)
    return () => {
      disposed = true
      clearInterval(timer)
      window.removeEventListener('product-action', action)
      window.removeEventListener('analytics-consent', consent)
      window.removeEventListener('pointerdown', activity)
      window.removeEventListener('keydown', activity)
    }
  }, [user, path])
}
