import { randomBytes } from 'node:crypto'
import { setTimeout as delay } from 'node:timers/promises'
const base = process.env.BASE_URL ?? 'http://127.0.0.1:8080'
const limit = Number(process.env.LATENCY_LIMIT_MS ?? 500)
const login = 'perf' + randomBytes(10).toString('hex')
const password = randomBytes(24).toString('hex')
let token = ''
async function request(path, method = 'GET', body, status = 200) {
  // Keep the sequential probe below Nginx's 20 requests/s limit.
  await delay(60)
  const start = performance.now()
  const result = await fetch(base + '/api' + path, { method, signal: AbortSignal.timeout(10000), headers: { ...(token ? { Authorization: 'Bearer ' + token } : {}), ...(body ? { 'Content-Type': 'application/json' } : {}) }, body: body ? JSON.stringify(body) : undefined })
  if (result.status !== status) throw new Error(`${method} ${path}: expected ${status}, received ${result.status}`)
  const data = status === 204 ? undefined : await result.json()
  return { data, ms: performance.now() - start }
}
try {
  await request('/auth/register', 'POST', { login, password }, 201)
  token = (await request('/auth/login', 'POST', { login, password })).data.accessToken
  let note = (await request('/notes', 'POST', { title: 'Latency check', markdown: '# Measurement\n'.repeat(100), lifetimeDays: 7 }, 201)).data
  const path = '/notes/' + note.id
  // Warm up the pool and HTTP connections; auth/password hashing is outside the note latency budget.
  for (let i=0;i<3;i++) await request(path)
  const reads = [], writes = []
  for (let i=0;i<25;i++) {
    reads.push((await request(path)).ms)
    const result = await request(path, 'PUT', { expectedRevision: note.revision, markdown: '# Measurement\n'.repeat(100) + i })
    writes.push(result.ms); note = result.data
  }
  for (const [name, values] of [['Read', reads], ['Write', writes]]) {
    values.sort((a,b) => a-b)
    console.log(`${name}: p95=${values[Math.ceil(values.length*.95)-1].toFixed(1)} ms, max=${values.at(-1).toFixed(1)} ms (${values.length} requests)`)
    if (values.at(-1) > limit) throw new Error(`${name} latency exceeds ${limit} ms on this host`)
  }
} finally {
  if (token) await request('/users/me', 'DELETE', { confirm: true, password }, 204)
}
