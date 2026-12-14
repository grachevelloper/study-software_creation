import { test, expect, type APIRequestContext } from '@playwright/test'
const password = 'browser-test-password'
async function setup(request: APIRequestContext) {
  const login = `e2e${Date.now()}${Math.random().toString(16).slice(2, 6)}`
  expect((await request.post('/api/auth/register', { data: { login, password } })).status()).toBe(201)
  expect((await request.post('/api/auth/login', { data: { login, password } })).ok()).toBe(true)
  const response = await request.post('/api/notes', {
    data: { title: 'Проверка заметки', markdown: '# Исходный текст', lifetimeDays: 30 },
  })
  expect(response.status()).toBe(201)
  return { login, note: (await response.json()) as { id: string; revision: number } }
}
test('registration, note creation, autosave, public preview and profile', async ({ page, browser }) => {
  const login = `ui${Date.now()}`
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Все заметки.' })).toBeVisible()
  await page.getByRole('button', { name: 'Войти', exact: false }).first().click()
  await page.getByRole('button', { name: 'Регистрация', exact: true }).click()
  await page.getByLabel('Логин', { exact: true }).fill(login)
  await page.getByLabel('Как к вам обращаться').fill('Пользователь теста')
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Создать аккаунт' }).click()
  await expect(page.getByRole('dialog')).not.toBeVisible()
  await page.getByRole('button', { name: 'Создать заметку', exact: true }).click()
  await page.getByRole('textbox', { name: 'Название', exact: true }).fill('Планы на неделю')
  await page.getByLabel('Срок жизни').selectOption('7')
  await page.getByRole('dialog').getByRole('button', { name: 'Создать заметку' }).click()
  await page
    .getByLabel('Markdown-текст')
    .fill(
      '# Важные мысли\n\n- [x] Написать заметку\n- [ ] Поделиться идеей\n\n| Дело | Статус |\n| --- | --- |\n| Проект | Готов |',
    )
  await expect(page.getByRole('status')).toHaveText('Сохранено', { timeout: 15000 })
  await expect(page.getByRole('heading', { name: 'Важные мысли' })).toBeVisible()
  const publicURL = page.url()
  const guest = await browser.newContext({ ignoreHTTPSErrors: process.env.LOCAL_TLS_TEST === '1' })
  const visitor = await guest.newPage()
  await visitor.goto(publicURL)
  await expect(visitor.getByRole('heading', { name: 'Важные мысли' })).toBeVisible()
  await expect(visitor.getByLabel('Markdown-текст')).toHaveCount(0)
  await expect(visitor.getByRole('button', { name: 'История', exact: true })).toHaveCount(0)
  await guest.close()
  await page.getByRole('button', { name: 'Пользователь теста' }).click()
  await page.getByLabel('Отображаемое имя').fill('Обновлённое имя')
  await page.getByRole('button', { name: 'Сохранить профиль' }).click()
  await expect(page.getByText('Профиль обновлён')).toBeVisible()
})
test('two tabs detect conflicts and preserve the local draft', async ({ page, context }) => {
  const { note } = await setup(context.request)
  const { id: userId } = (await (await context.request.get('/api/users/me')).json()) as { id: string }
  await page.goto(`/notes/${note.id}`)
  await expect(page.getByLabel('Markdown-текст')).toHaveValue('# Исходный текст')
  const second = await context.newPage()
  await second.goto(`/notes/${note.id}`)
  await second.getByLabel('Markdown-текст').fill('# Правка второй вкладки')
  await expect(second.getByRole('status')).toHaveText('Сохранено')
  await page.getByLabel('Markdown-текст').fill('# Мой локальный черновик')
  await expect(page.getByRole('status')).toHaveText('Конфликт версий')
  await expect(page.getByLabel('Markdown-текст')).toHaveValue('# Мой локальный черновик')
  expect(await page.evaluate((key) => localStorage.getItem(key), `draft:${userId}:${note.id}`)).toContain(
    'Мой локальный черновик',
  )
  const stored = (await (await context.request.get(`/api/notes/${note.id}`)).json()) as { markdown: string }
  expect(stored.markdown).toBe('# Правка второй вкладки')
  page.once('dialog', (d) => void d.accept())
  await page.reload()
  await expect(page.getByRole('status')).toHaveText('Конфликт версий')
  await expect(page.getByLabel('Markdown-текст')).toHaveValue('# Мой локальный черновик')
})

test('switching accounts preserves each editor’s own draft', async ({ page, context }) => {
  const { note } = await setup(context.request)
  const path = `/notes/${note.id}`
  const collaborator = `editor${Date.now()}`
  const credentials = { login: collaborator, password }
  await context.request.post('/api/auth/register', { data: credentials })
  await context.request.post(`/api${path}/editors`, { data: { login: collaborator } })
  const ownerCookies = await context.cookies()
  await page.goto(path)
  const editor = page.getByLabel('Markdown-текст')
  await page.route(`**/api${path}`, (route) =>
    route.request().method() === 'PUT' ? route.abort() : route.continue(),
  )
  await editor.fill('# Черновик владельца')
  await expect(page.getByRole('status')).toHaveText('Не сохранено')
  await context.request.post('/api/auth/login', { data: credentials })
  page.once('dialog', (dialog) => void dialog.accept())
  await page.reload()
  await expect(editor).toHaveValue('# Исходный текст')

  await context.addCookies(ownerCookies)
  await page.reload()
  await expect(editor).toHaveValue('# Черновик владельца')
})
test('offline autosave can be retried without losing text', async ({ page, context }) => {
  const { note } = await setup(context.request)
  await page.goto(`/notes/${note.id}`)
  await page.route(`**/api/notes/${note.id}`, async (route) =>
    route.request().method() === 'PUT' ? route.abort() : route.continue(),
  )
  await page.getByLabel('Markdown-текст').fill('# Сохраняемый черновик')
  await expect(page.getByRole('status')).toHaveText('Не сохранено')
  await expect(page.getByLabel('Markdown-текст')).toHaveValue('# Сохраняемый черновик')
  await page.unroute(`**/api/notes/${note.id}`)
  await page.getByRole('button', { name: 'Повторить сохранение' }).click()
  await expect(page.getByRole('status')).toHaveText('Сохранено')
})
test('owner can restore history and revoke a WRITE link', async ({ page, context, browser }) => {
  const { note } = await setup(context.request)
  await page.goto(`/notes/${note.id}`)
  await page.getByLabel('Markdown-текст').fill('# Новая версия')
  await expect(page.getByRole('status')).toHaveText('Сохранено')
  await page.getByRole('button', { name: 'История', exact: true }).click()
  await page.getByRole('button', { name: /Версия 1 ·/ }).click()
  page.once('dialog', (d) => void d.accept())
  await page.getByRole('button', { name: 'Восстановить версию 1' }).click()
  await expect(page.getByLabel('Markdown-текст')).toHaveValue('# Исходный текст')
  const share = (await (
    await context.request.post(`/api/notes/${note.id}/tokens`, {
      data: { type: 'WRITE', expiresInMinutes: 60 },
    })
  ).json()) as { id: string; path: string }
  const guest = await browser.newContext({ ignoreHTTPSErrors: process.env.LOCAL_TLS_TEST === '1' })
  const visitor = await guest.newPage()
  await visitor.goto(share.path)
  await expect(visitor.getByLabel('Markdown-текст')).toHaveCount(0)
  await expect(visitor.getByRole('heading', { name: 'Исходный текст' })).toBeVisible()
  await context.request.delete(`/api/notes/${note.id}/tokens/${share.id}`)
  await visitor.reload()
  await expect(visitor.getByRole('alert')).toContainText('Ссылка отозвана')
  await guest.close()
})
test('mobile layout, GFM and HTML safety', async ({ page, context }) => {
  const { note } = await setup(context.request)
  await context.request.put(`/api/notes/${note.id}`, {
    data: {
      expectedRevision: 1,
      markdown:
        '# Безопасная заметка\n\n<script>window.xssExecuted=true</script>\n\n[опасная ссылка](javascript:alert%281%29)\n\n~~зачёркнуто~~',
    },
  })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`/notes/${note.id}`)
  await expect(page.getByRole('heading', { name: 'Безопасная заметка' })).toBeVisible()
  await expect(page.locator('.markdown del')).toHaveText('зачёркнуто')
  expect(
    await page.evaluate(() => (window as unknown as { xssExecuted?: boolean }).xssExecuted),
  ).toBeUndefined()
  expect(await page.getByRole('link', { name: 'опасная ссылка' }).getAttribute('href')).not.toContain(
    'javascript:',
  )
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.getByRole('button', { name: 'Открыть меню' }).click()
  await expect(page.getByRole('button', { name: /Новая заметка/ })).toBeVisible()
})
