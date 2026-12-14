import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './api'
import { draftStorageKey, useAutosave } from './useAutosave'
import type { Note } from './types'
vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof import('./api')>('./api')
  return { ...actual, api: vi.fn() }
})
const note: Note = {
  id: 'id',
  title: 'Title',
  markdown: 'old',
  revision: 1,
  role: 'OWNER',
  ownerUserId: 'owner',
  updatedByUserId: 'owner',
  createdAt: '',
  updatedAt: '',
  expiredAt: '',
}
const storageKey = draftStorageKey('owner', note.id)
const tick = async (ms: number) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}
beforeEach(() => {
  vi.useFakeTimers()
  vi.mocked(api).mockReset()
})
afterEach(() => vi.useRealTimers())
describe('autosave', () => {
  it('saves a restored draft without sending local metadata to the server', async () => {
    const draft = { title: note.title, markdown: 'restored', baseRevision: note.revision }
    vi.mocked(api).mockResolvedValue({ ...note, revision: 2, markdown: draft.markdown })
    renderHook(() => useAutosave(note, '/notes/id', draft, storageKey))

    await tick(2000)

    expect(api).toHaveBeenCalledWith('/notes/id', 'PUT', {
      title: note.title,
      markdown: draft.markdown,
      expectedRevision: note.revision,
    })
  })

  it('clears the draft and status when the user reverts before saving', async () => {
    const { result, rerender } = renderHook(
      ({ markdown }) => useAutosave(note, '/notes/id', { title: note.title, markdown }, storageKey),
      { initialProps: { markdown: 'temporary edit' } },
    )
    expect(localStorage.getItem(storageKey)).toContain('temporary edit')

    rerender({ markdown: note.markdown })
    await tick(2000)

    expect(api).not.toHaveBeenCalled()
    expect(localStorage.getItem(storageKey)).toBeNull()
    expect(result.current.status).toBe('saved')
  })

  it('retains a revert made while an earlier save is still in flight', async () => {
    let resolve!: (value: Note) => void
    vi.mocked(api).mockImplementationOnce(
      () =>
        new Promise<Note>((r) => {
          resolve = r
        }),
    )
    const { result, rerender, unmount } = renderHook(
      ({ markdown }) => useAutosave(note, '/notes/id', { title: 'Title', markdown }, storageKey),
      { initialProps: { markdown: 'intermediate' } },
    )
    await tick(2000)
    rerender({ markdown: 'old' })
    expect(result.current.dirty).toBe(true)
    expect(JSON.parse(localStorage.getItem(storageKey)!).markdown).toBe('old')
    unmount()
    await act(async () => {
      resolve({ ...note, revision: 2 })
    })
    expect(JSON.parse(localStorage.getItem(storageKey)!).markdown).toBe('old')
  })
  it('does not silently overwrite a newer revision when restoring an old local draft', async () => {
    const { result } = renderHook(() =>
      useAutosave(
        { ...note, revision: 3 },
        '/notes/id',
        {
          title: 'Title',
          markdown: 'old local draft',
          baseRevision: 1,
        },
        storageKey,
      ),
    )
    await tick(5000)
    expect(api).not.toHaveBeenCalled()
    expect(result.current.status).toBe('conflict')
    expect(localStorage.getItem(storageKey)).toContain('"baseRevision":1')
  })
  it('debounces typing for two seconds and persists the new revision', async () => {
    vi.mocked(api).mockResolvedValue({ ...note, revision: 2 })
    const { result, rerender } = renderHook(
      ({ markdown }) => useAutosave(note, '/notes/id', { title: 'Title', markdown }, storageKey),
      { initialProps: { markdown: 'old' } },
    )
    await tick(3000)
    expect(api).not.toHaveBeenCalled()
    rerender({ markdown: 'first' })
    await tick(1500)
    rerender({ markdown: 'final' })
    await tick(1999)
    expect(api).not.toHaveBeenCalled()
    await tick(1)
    expect(api).toHaveBeenCalledWith('/notes/id', 'PUT', {
      title: 'Title',
      markdown: 'final',
      expectedRevision: 1,
    })
    expect(result.current.status).toBe('saved')
    expect(result.current.revision).toBe(2)
    expect(result.current.dirty).toBe(false)
    expect(localStorage.getItem(storageKey)).toBeNull()
  })
  it('retains the draft offline and lets the user retry', async () => {
    vi.mocked(api)
      .mockRejectedValueOnce(new ApiError(0, 'offline'))
      .mockResolvedValueOnce({ ...note, revision: 2 })
    const { result } = renderHook(() =>
      useAutosave(note, '/notes/id', { title: 'Title', markdown: 'draft' }, storageKey),
    )
    await tick(2000)
    expect(result.current.status).toBe('error')
    expect(localStorage.getItem(storageKey)).toContain('draft')
    await act(async () => {
      await result.current.save()
    })
    expect(result.current.status).toBe('saved')
  })
  it('blocks stale writes after 409 and keeps local content', async () => {
    vi.mocked(api).mockRejectedValue(new ApiError(409, 'conflict'))
    const { result, rerender } = renderHook(
      ({ markdown }) => useAutosave(note, '/notes/id', { title: 'Title', markdown }, storageKey),
      { initialProps: { markdown: 'draft' } },
    )
    await tick(2000)
    expect(result.current.status).toBe('conflict')
    rerender({ markdown: 'my final draft' })
    await tick(10000)
    await act(async () => {
      await result.current.save()
    })
    expect(api).toHaveBeenCalledTimes(1)
    expect(localStorage.getItem(storageKey)).toContain('my final draft')
  })
  it('saves edits made during an in-flight request using the returned revision', async () => {
    let resolve!: (value: Note) => void
    vi.mocked(api)
      .mockImplementationOnce(
        () =>
          new Promise<Note>((r) => {
            resolve = r
          }),
      )
      .mockResolvedValueOnce({ ...note, revision: 3 })
    const { result, rerender } = renderHook(
      ({ markdown }) => useAutosave(note, '/notes/id', { title: 'Title', markdown }, storageKey),
      { initialProps: { markdown: 'first' } },
    )
    await tick(2000)
    rerender({ markdown: 'second' })
    await tick(2000)
    expect(api).toHaveBeenCalledTimes(1)
    await act(async () => {
      resolve({ ...note, revision: 2 })
      await Promise.resolve()
    })
    await tick(2000)
    expect(api).toHaveBeenLastCalledWith(
      '/notes/id',
      'PUT',
      expect.objectContaining({ expectedRevision: 2, markdown: 'second' }),
    )
    expect(result.current.status).toBe('saved')
  })
  it('warns before leaving with unsaved edits and ignores completed requests after unmount', async () => {
    let resolve!: (value: Note) => void
    vi.mocked(api).mockImplementation(
      () =>
        new Promise<Note>((r) => {
          resolve = r
        }),
    )
    const { unmount } = renderHook(() =>
      useAutosave(note, '/notes/id', { title: 'Title', markdown: 'draft' }, storageKey),
    )
    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    await tick(2000)
    unmount()
    await act(async () => {
      resolve({ ...note, revision: 2 })
    })
    expect(localStorage.getItem(storageKey)).toContain('draft')
  })
})
