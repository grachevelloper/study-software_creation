import { productAction } from './telemetry'
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}
let refreshing: Promise<boolean> | null = null
async function renew() {
  refreshing ??= fetch('/api/auth/refresh', { method: 'POST', credentials: 'same-origin' })
    .then((r) => r.ok)
    .catch(() => false)
    .finally(() => {
      refreshing = null
    })
  return refreshing
}
export async function api<T>(path: string, method = 'GET', body?: unknown, retry = true): Promise<T> {
  let response: Response
  try {
    response = await fetch('/api' + path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    if (method === 'PUT' && path.startsWith('/notes/')) productAction('save_error')
    throw new ApiError(0, 'Нет соединения с сервером. Черновик сохранён в этом браузере.')
  }
  if (response.status === 401 && retry && !path.startsWith('/auth/')) {
    if (await renew()) return api<T>(path, method, body, false)
  }
  if (!response.ok) {
    if (method === 'PUT' && path.startsWith('/notes/'))
      productAction(response.status === 409 ? 'save_conflict' : 'save_error')
    const data = (await response.json().catch(() => ({}))) as { error?: string }
    throw new ApiError(response.status, data.error ?? `Ошибка сервера (${response.status})`)
  }
  if (path === '/notes' && method === 'POST') productAction('note_created')
  if (path.startsWith('/notes/') && method === 'PUT') productAction('note_saved')
  return response.status === 204 ? (undefined as T) : (response.json() as Promise<T>)
}
