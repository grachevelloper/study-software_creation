import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError } from './api'
import type { Note } from './types'

export type Draft = { title: string; markdown: string; baseRevision?: number }
export type SaveStatus = 'saved' | 'pending' | 'saving' | 'error' | 'conflict'
export function useAutosave(note: Note, endpoint: string, draft: Draft) {
  const restoredConflict =
    draft.baseRevision !== undefined &&
    draft.baseRevision !== note.revision &&
    (draft.title !== note.title || draft.markdown !== note.markdown)
  const [status, setStatus] = useState<SaveStatus>(restoredConflict ? 'conflict' : 'saved')
  const [error, setError] = useState(
    restoredConflict
      ? 'Черновик создан для другой ревизии. Скачайте его и сравните с актуальной версией.'
      : '',
  )
  const revision = useRef(note.revision)
  const saved = useRef<Draft>({ title: note.title, markdown: note.markdown })
  const [persisted, setPersisted] = useState<Draft>({ title: note.title, markdown: note.markdown })
  const [displayRevision, setDisplayRevision] = useState(note.revision)
  const [completed, setCompleted] = useState(0)
  const latest = useRef(draft)
  const inFlight = useRef(false)
  const mounted = useRef(true)
  const blocked = useRef(restoredConflict)
  const storageKey = `draft:${note.id}`
  const dirty =
    draft.title !== persisted.title || draft.markdown !== persisted.markdown || status === 'saving'
  useEffect(() => {
    latest.current = draft
  }, [draft])
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
    }
  }, [])
  const save = useCallback(async () => {
    if (inFlight.current || blocked.current) return
    const sent = { ...latest.current }
    if (sent.title === saved.current.title && sent.markdown === saved.current.markdown) return
    inFlight.current = true
    setStatus('saving')
    setError('')
    try {
      const result = await api<Note>(endpoint, 'PUT', { ...sent, expectedRevision: revision.current })
      if (!mounted.current) return
      revision.current = result.revision
      saved.current = sent
      setPersisted(sent)
      setDisplayRevision(result.revision)
      const current = latest.current
      if (current.title === sent.title && current.markdown === sent.markdown) {
        localStorage.removeItem(storageKey)
        setStatus('saved')
      } else {
        setStatus('pending')
        setCompleted((v) => v + 1)
      }
    } catch (e) {
      if (!mounted.current) return
      blocked.current = e instanceof ApiError && e.status === 409
      setStatus(blocked.current ? 'conflict' : 'error')
      setError(e instanceof Error ? e.message : 'Не удалось сохранить')
    } finally {
      inFlight.current = false
    }
  }, [endpoint, storageKey])
  useEffect(() => {
    if (!dirty) return
    try {
      localStorage.setItem(
        storageKey,
        JSON.stringify({
          title: draft.title,
          markdown: draft.markdown,
          baseRevision: blocked.current ? (draft.baseRevision ?? revision.current) : revision.current,
        }),
      )
    } catch {
      /* Editor remains available when storage is full. */
    }
    if (blocked.current) return
    setStatus((s) => (s === 'saving' ? s : 'pending'))
    const timer = setTimeout(() => {
      void save()
    }, 2000)
    return () => clearTimeout(timer)
  }, [draft.title, draft.markdown, draft.baseRevision, dirty, storageKey, save, completed])
  useEffect(() => {
    const warn = (e: BeforeUnloadEvent) => {
      if (
        inFlight.current ||
        latest.current.title !== saved.current.title ||
        latest.current.markdown !== saved.current.markdown
      ) {
        e.preventDefault()
        e.returnValue = ''
      }
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [])
  return { status, error, save, revision: displayRevision, dirty }
}
