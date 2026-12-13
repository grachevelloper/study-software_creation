import fs from 'node:fs'

const ref = (name) => ({ $ref: `#/components/schemas/${name}` })
const string = { type: 'string' }
const date = { type: 'string', format: 'date-time' }
const object = (properties, required = Object.keys(properties)) => ({ type: 'object', additionalProperties: false, properties, required })
const list = (schema) => object({ items: { type: 'array', items: schema } })
const schemas = {
  Error: object({ error: string, status: { type: 'integer' }, requestId: string }, ['error']),
  Credentials: object({ login: { type: 'string', minLength: 3, maxLength: 40 }, password: { type: 'string', minLength: 8, maxLength: 256 } }),
  Registration: object({ login: { type: 'string', pattern: '^[A-Za-z0-9_.-]{3,40}$' }, password: { type: 'string', minLength: 8, maxLength: 256 }, displayName: { type: 'string', maxLength: 80 } }, ['login', 'password']),
  User: object({ id: string, login: string, displayName: string, createdAt: date, updatedAt: date }),
  ProfileUpdate: object({ displayName: { type: 'string', minLength: 1, maxLength: 80 } }),
  AccountDeletion: object({ password: string, confirm: { type: 'boolean', enum: [true] } }),
  Confirmation: object({ confirm: { type: 'boolean', enum: [true] } }),
  Session: object({ accessToken: string, refreshToken: string, expiresAt: date }),
  Refresh: object({ refreshToken: string }),
  Note: object({ id: string, ownerUserId: string, title: string, markdown: string, revision: { type: 'integer', minimum: 1 }, updatedByUserId: string, createdAt: date, updatedAt: date, expiredAt: date, role: { type: 'string', enum: ['OWNER', 'EDITOR', 'READER'] } }),
  CreateNote: object({ title: { type: 'string', minLength: 1, maxLength: 200 }, markdown: { type: 'string', description: 'UTF-8 content, at most 1048576 bytes' }, lifetimeDays: { type: 'integer', enum: [7, 30, 90] } }, ['title', 'lifetimeDays']),
  UpdateNote: object({ title: { type: 'string', minLength: 1, maxLength: 200 }, markdown: { type: 'string', description: 'At most 1048576 UTF-8 bytes' }, expectedRevision: { type: 'integer', minimum: 1 } }, ['expectedRevision']),
  Restore: object({ expectedRevision: { type: 'integer', minimum: 1 } }),
  Version: object({ id: string, number: { type: 'integer' }, revision: { type: 'integer' }, title: string, markdown: string, source: { type: 'string', enum: ['INITIAL', 'SESSION', 'BEFORE_RESTORE', 'RESTORE'] }, createdByUserId: string, authorName: string, createdAt: date }),
  Editor: object({ userId: string, login: string, displayName: string, grantedAt: date }),
  InviteEditor: object({ login: string }),
  CreateShare: object({ type: { type: 'string', enum: ['READ', 'WRITE'] }, expiresInMinutes: { type: 'integer', minimum: 1, maximum: 129600 } }, ['type']),
  Share: object({ id: string, type: { type: 'string', enum: ['READ', 'WRITE'] }, expiresAt: date }),
  NewShare: object({ id: string, token: string, type: { type: 'string', enum: ['READ', 'WRITE'] }, expiresAt: date, path: string }),
}
const paths = {}
schemas.AnalyticsEvent=object({id:string,sessionId:string,name:{type:'string',enum:['page_view','note_created','note_saved','save_conflict','save_error','mode_changed','session_heartbeat']},page:{type:'string',enum:['library','editor','shared','insights','profile']},device:{type:'string',enum:['desktop','tablet','mobile']},durationSeconds:{type:'integer',minimum:0,maximum:60}})
schemas.AnalyticsConsent=object({enabled:{type:'boolean'}})
schemas.FeedbackInput=object({category:{type:'string',enum:['bug','feature','ux','other']},page:string,message:{type:'string',minLength:5,maxLength:2000},rating:{type:'integer',minimum:1,maximum:5}})
schemas.Feedback=object({id:string,category:string,page:string,message:string,rating:{type:'integer'},status:string,response:string,createdAt:date,updatedAt:date})
schemas.FeedbackUpdate=object({status:{type:'string',enum:['new','planned','resolved','declined']},response:{type:'string',maxLength:1000}},['status'])
schemas.InsightsSummary={type:'object',properties:{summary:{type:'object'},feedback:{type:'array',items:ref('Feedback')},maintainer:{type:'boolean'}}}
function operation(path, method, summary, request, response, { status = 200, publicAccess = false, cookieRefresh = false } = {}) {
  const parameters = [...path.matchAll(/\{(\w+)\}/g)].map(([,name]) => ({ name, in: 'path', required: true, schema: string }))
  const responses = { [status]: { description: status === 204 ? 'No content' : 'Success', ...(response ? { content: { 'application/json': { schema: typeof response === 'string' ? ref(response) : response } } } : {}) } }
  for (const [code, description] of Object.entries({ 400: 'Invalid JSON, unknown fields or invalid lifetime', 401: 'Session/link invalid or expired', 403: 'Insufficient permission or invalid Origin', 404: 'Resource not found', 409: 'Revision conflict or duplicate login', 410: 'Note lifetime expired', 413: 'Markdown or request too large', 422: 'Validation error', 429: 'Rate limit exceeded; Retry-After header', 503: 'Service temporarily unavailable' })) responses[code] = { description, content: { 'application/json': { schema: ref('Error') } } }
  paths[path] ??= {}
  paths[path][method] = {
    operationId: method + path.replace(/[^A-Za-z0-9]+/g, '_'), summary,
    tags: [path.includes('/auth/') || path.includes('/users/') ? 'Auth' : 'Notes'],
    security: publicAccess ? [] : cookieRefresh ? [{ refreshCookie: [] }] : [{ bearerAuth: [] }, { sessionCookie: [] }],
    ...(parameters.length ? { parameters } : {}),
    ...(request ? { requestBody: { required: !cookieRefresh, content: { 'application/json': { schema: ref(request) } } } } : {}),
    responses,
  }
}
operation('/api/insights/me','get','Private activity and feedback summary; ?scope=all requires ADMIN_LOGINS',null,'InsightsSummary')
operation('/api/insights/consent','patch','Opt in or withdraw consent and delete own analytics events','AnalyticsConsent',null,{status:204})
operation('/api/insights/events','post','Record bounded, content-free activity with explicit consent','AnalyticsEvent',null,{status:204})
operation('/api/feedback','post','Send categorized feedback, independent of analytics consent','FeedbackInput','Feedback',{status:201})
operation('/api/feedback/{feedback}','patch','Maintainer-only triage and reply','FeedbackUpdate','Feedback')
operation('/api/auth/register','post','Register a unique, case-insensitive login','Registration','User',{status:201,publicAccess:true})
operation('/api/auth/login','post','Create a revocable session and HttpOnly SameSite cookies','Credentials','Session',{publicAccess:true})
operation('/api/auth/refresh','post','Atomically rotate refresh and access session (cookie or JSON body)','Refresh','Session',{cookieRefresh:true})
operation('/api/auth/logout','post','Revoke the current session immediately',null,null,{status:204})
operation('/api/users/me','get','Read own profile',null,'User')
operation('/api/users/me','patch','Update own display name','ProfileUpdate','User')
operation('/api/users/me','delete','Permanently delete account, owned notes and sessions','AccountDeletion',null,{status:204})
operation('/api/notes','get','List up to 100 active owned or editable notes (markdown omitted)',null,list(ref('Note')))
operation('/api/notes','post','Create note and its initial history snapshot','CreateNote','Note',{status:201})
operation('/api/notes/{id}','get','Public note read; optional session adds OWNER/EDITOR role',null,'Note',{publicAccess:true})
operation('/api/notes/{id}','put','Atomically save as OWNER or EDITOR','UpdateNote','Note')
operation('/api/notes/{id}','delete','Owner-only deletion, including editors, links and history','Confirmation',null,{status:204})
operation('/api/notes/{id}/versions','get','Owner-only version history, newest first',null,list(ref('Version')))
operation('/api/notes/{id}/versions/{version}/restore','post','Owner-only restore; preserves current state and audits the actor','Restore','Note')
operation('/api/notes/{id}/editors','get','Owner-only editor roster',null,list(ref('Editor')))
operation('/api/notes/{id}/editors','post','Owner grants access to a registered login','InviteEditor',object({userId:string}),{status:201})
operation('/api/notes/{id}/editors/{user}','delete','Owner immediately revokes editor access',null,null,{status:204})
operation('/api/notes/{id}/tokens','get','Owner lists active shares without their secret values',null,list(ref('Share')))
operation('/api/notes/{id}/tokens','post','Owner creates READ or WRITE link, bounded by note expiration','CreateShare','NewShare',{status:201})
operation('/api/notes/{id}/tokens/{tokenId}','delete','Owner revokes a share capability',null,null,{status:204})
operation('/api/notes/shared/{token}','get','Read a shared note; READ never grants editor UI',null,'Note',{publicAccess:true})
operation('/api/notes/shared/{token}','put','Save with WRITE link AND authenticated session; audits current user','UpdateNote','Note')
for (const path of ['/healthz','/health/live','/health/ready']) {
  paths[path] = { get: { summary: path === '/health/live' ? 'Liveness' : 'Database readiness', responses: { 200: { description: 'Healthy' }, 503: { description: 'Database unavailable' } } } }
}
paths['/metrics'] = { get: { summary: 'Prometheus text exposition', responses: { 200: { description: 'Metrics', content: { 'text/plain': { schema: string } } } } } }
const document = { openapi: '3.0.3', info: { title: 'Markdown Notes API', version: '1.0.0', description: 'Go + PostgreSQL 16. /api/v1 aliases and PATCH note updates remain supported for compatibility. Browser clients use HttpOnly cookies and same-origin requests. READ/WRITE links expire no later than their note. WRITE requires login. All timestamps are UTC. Full snapshots preserve history across 10-minute editing sessions.' }, servers: [{url:'http://127.0.0.1:8080'}], tags: [{name:'Auth'},{name:'Notes'}], paths, components: { schemas, securitySchemes: { bearerAuth: { type:'http',scheme:'bearer',bearerFormat:'JWT' },sessionCookie:{type:'apiKey',in:'cookie',name:'access_token'},refreshCookie:{type:'apiKey',in:'cookie',name:'refresh_token'} } } }
const text = JSON.stringify(document,null,2)+'\n'
if (process.argv.includes('--check')) {
  if (fs.readFileSync('Api-Contract.json','utf8') !== text) { console.error('OpenAPI contract is stale. Run node scripts/generate-openapi.mjs'); process.exit(1) }
} else fs.writeFileSync('Api-Contract.json',text)
