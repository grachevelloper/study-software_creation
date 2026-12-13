import { test, expect } from '@playwright/test'
test('analytics is opt-in, records actions, exports data and accepts feedback', async ({ page, context }) => {
  const password = 'insights-test-password',
    login = 'insight' + Date.now()
  await context.request.post('/api/auth/register', { data: { login, password } })
  await context.request.post('/api/auth/login', { data: { login, password } })
  const note = (await (
    await context.request.post('/api/notes', {
      data: { title: 'Analytics scenario', markdown: '# Test', lifetimeDays: 7 },
    })
  ).json()) as { id: string }
  await page.goto('/insights')
  const consent = page.getByRole('checkbox', { name: 'Разрешить аналитику моих действий' })
  await expect(consent).not.toBeChecked()
  await consent.check()
  await expect
    .poll(async () => {
      const r = (await (await context.request.get('/api/insights/me')).json()) as {
        summary: { events: number }
      }
      return r.summary.events
    })
    .toBeGreaterThan(0)
  await page.goto(`/notes/${note.id}`)
  await page.getByLabel('Markdown-текст').fill('# Controlled analytics scenario')
  await expect(page.getByRole('status')).toHaveText('Сохранено')
  await page.getByRole('button', { name: 'Аналитика и отзывы', exact: true }).click()
  await expect(page.getByText('Сохранения', { exact: true })).toBeVisible()
  await page.getByLabel('Категория', { exact: true }).selectOption('feature')
  await page.getByLabel('Ваш отзыв').fill('Контрольный сценарий: нужен экспорт отчёта аналитики в JSON.')
  await page.getByRole('button', { name: 'Отправить отзыв' }).click()
  await expect(page.getByRole('status')).toHaveText('Спасибо! Отзыв зарегистрирован.')
  await expect(
    page.getByText('Контрольный сценарий: нужен экспорт отчёта аналитики в JSON.', { exact: true }),
  ).toBeVisible()
  const downloaded = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Скачать мой отчёт' }).click()
  expect((await downloaded).suggestedFilename()).toBe('markdown-notes-insights.json')
  await consent.uncheck()
  await expect
    .poll(async () => {
      const r = (await (await context.request.get('/api/insights/me')).json()) as {
        summary: { events: number }
      }
      return r.summary.events
    })
    .toBe(0)
  await context.request.delete('/api/users/me', { data: { confirm: true, password } })
})
