import { useCallback, useEffect, useState } from 'react'
import { BarChart3, MessageSquare, RefreshCw, ShieldCheck } from 'lucide-react'
import { api } from './api'
import './insights.css'

interface Feedback {
  id: string
  category: string
  message: string
  rating: number
  status: string
  response: string
  createdAt: string
}
interface Summary {
  consent: boolean
  events: number
  sessions: number
  activeSeconds: number
  byAction: Record<string, number>
  byDevice: Record<string, number>
  byPage: Record<string, number>
  feedbackByCategory: Record<string, number>
  feedbackByStatus: Record<string, number>
  averageRating: number
}
interface Data {
  summary: Summary
  feedback: Feedback[]
  maintainer: boolean
}
const labels: Record<string, string> = {
  page_view: 'Открытия страниц',
  note_created: 'Создания заметок',
  note_saved: 'Сохранения',
  save_conflict: 'Конфликты',
  save_error: 'Ошибки сохранения',
  mode_changed: 'Смена режима',
  session_heartbeat: 'Активность',
  desktop: 'Компьютер',
  tablet: 'Планшет',
  mobile: 'Смартфон',
  library: 'Библиотека',
  editor: 'Редактор',
  shared: 'Ссылка',
  insights: 'Аналитика',
  bug: 'Ошибка',
  feature: 'Предложение',
  ux: 'Интерфейс',
  other: 'Другое',
  new: 'Новое',
  planned: 'В плане',
  resolved: 'Решено',
  declined: 'Отклонено',
}
function Counts({ title, values }: { title: string; values: Record<string, number> }) {
  return (
    <section className="insight-panel">
      <h3>{title}</h3>
      {Object.entries(values).length ? (
        Object.entries(values)
          .sort((a, b) => b[1] - a[1])
          .map(([key, count]) => (
            <div className="insight-count" key={key}>
              <span>{labels[key] ?? key}</span>
              <strong>{count}</strong>
            </div>
          ))
      ) : (
        <p className="muted small">Данных пока нет.</p>
      )}
    </section>
  )
}
export default function InsightsPage({ signedIn, signIn }: { signedIn: boolean; signIn: () => void }) {
  const [consentBusy, setConsentBusy] = useState(false)
  const [data, setData] = useState<Data | null>(null),
    [error, setError] = useState(''),
    [scope, setScope] = useState('me'),
    [success, setSuccess] = useState(''),
    [busy, setBusy] = useState(false)
  const load = useCallback(() => {
    if (!signedIn) return
    void api<Data>(`/insights/me?scope=${scope}`)
      .then((r) => {
        setData(r)
        setError('')
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : 'Ошибка загрузки'))
  }, [scope, signedIn])
  useEffect(load, [load])
  if (!signedIn)
    return (
      <div className="library">
        <h1>Аналитика и обратная связь</h1>
        <p className="muted">Войдите, чтобы отправить отзыв и управлять своими данными.</p>
        <button className="primary" onClick={signIn}>
          Войти в аккаунт
        </button>
      </div>
    )
  return (
    <div className="library">
      <div className="page-heading">
        <div>
          <div className="eyebrow">РАЗВИВАЕМ ПРОЕКТ ВМЕСТЕ</div>
          <h1>Аналитика и отзывы</h1>
          <p>События за 30 дней и обратная связь о работе приложения.</p>
        </div>
        <button className="secondary" onClick={load}>
          <RefreshCw size={15} />
          Обновить
        </button>
        {data && (
          <button
            className="secondary"
            onClick={() => {
              const blob = new Blob(
                [JSON.stringify({ scope, exportedAt: new Date().toISOString(), ...data }, null, 2)],
                { type: 'application/json' },
              )
              const url = URL.createObjectURL(blob)
              const a = document.createElement('a')
              a.href = url
              a.download = 'markdown-notes-insights.json'
              a.click()
              URL.revokeObjectURL(url)
            }}
          >
            Скачать мой отчёт
          </button>
        )}
      </div>
      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}
      {success && (
        <p className="success" role="status">
          {success}
        </p>
      )}
      <section className="insight-panel consent-panel">
        <ShieldCheck size={23} />
        <div>
          <h3>Вы управляете сбором данных</h3>
          <p className="muted small">
            По умолчанию аналитика выключена. При согласии сохраняются только категории действий и страниц,
            тип устройства и активное время. Текст заметок, адреса ссылок и ввод с клавиатуры не собираются.
            Отключение удаляет ваши события; отзывы сохраняются до удаления аккаунта.
          </p>
          {scope === 'me' && data && (
            <label className="consent-control">
              <input
                type="checkbox"
                disabled={consentBusy}
                checked={data.summary.consent}
                onChange={async (e) => {
                  const enabled = e.target.checked
                  setConsentBusy(true)
                  setData((previous) =>
                    previous ? { ...previous, summary: { ...previous.summary, consent: enabled } } : previous,
                  )
                  try {
                    await api('/insights/consent', 'PATCH', { enabled })
                    window.dispatchEvent(new CustomEvent('analytics-consent', { detail: enabled }))
                    load()
                  } catch (e) {
                    setData((previous) =>
                      previous
                        ? { ...previous, summary: { ...previous.summary, consent: !enabled } }
                        : previous,
                    )
                    setError(e instanceof Error ? e.message : 'Ошибка сохранения')
                  } finally {
                    setConsentBusy(false)
                  }
                }}
              />
              Разрешить аналитику моих действий
            </label>
          )}
        </div>
      </section>
      {data?.maintainer && (
        <label>
          Область отчёта
          <select value={scope} onChange={(e) => setScope(e.target.value)}>
            <option value="me">Только мои данные</option>
            <option value="all">Общий отчёт сопровождающего</option>
          </select>
        </label>
      )}
      {data && (
        <>
          <div className="insight-kpis">
            {[
              ['События', data.summary.events],
              ['Сеансы', data.summary.sessions],
              ['Активное время, мин', Math.round(data.summary.activeSeconds / 60)],
              ['Средняя оценка', data.summary.averageRating.toFixed(1)],
            ].map(([label, value]) => (
              <div key={label} className="insight-panel">
                <small>{label}</small>
                <strong>{value}</strong>
              </div>
            ))}
          </div>
          <div className="insight-grid">
            <Counts title="Популярные действия" values={data.summary.byAction} />
            <Counts title="Разделы" values={data.summary.byPage} />
            <Counts title="Типы устройств" values={data.summary.byDevice} />
            <Counts title="Категории обратной связи" values={data.summary.feedbackByCategory} />
          </div>
        </>
      )}
      <section className="insight-panel feedback-form">
        <h2>
          <MessageSquare size={20} />
          Обратная связь
        </h2>
        <p className="muted small">
          Сообщите об ошибке или предложите улучшение. Не включайте пароли, токены и личные данные.
        </p>
        <form
          onSubmit={async (e) => {
            e.preventDefault()
            setBusy(true)
            setSuccess('')
            const form = e.currentTarget,
              f = new FormData(form)
            try {
              await api('/feedback', 'POST', {
                category: f.get('category'),
                page: f.get('page'),
                rating: Number(f.get('rating')),
                message: f.get('message'),
              })
              form.reset()
              setSuccess('Спасибо! Отзыв зарегистрирован.')
              load()
            } catch (e) {
              setError(e instanceof Error ? e.message : 'Не удалось отправить')
            } finally {
              setBusy(false)
            }
          }}
        >
          <div className="form-columns">
            <label>
              Категория
                <select name="category" aria-label="Категория">
                <option value="bug">Ошибка</option>
                <option value="feature">Предложение</option>
                <option value="ux">Интерфейс</option>
                <option value="other">Другое</option>
              </select>
            </label>
            <label>
              Раздел
                <select name="page" aria-label="Раздел">
                <option value="editor">Редактор</option>
                <option value="library">Библиотека</option>
                <option value="shared">Публичная ссылка</option>
                <option value="insights">Аналитика и отзывы</option>
              </select>
            </label>
          </div>
          <label>
            Оценка
            <select name="rating" defaultValue="5">
              {[5, 4, 3, 2, 1].map((n) => (
                <option key={n} value={n}>
                  {n} из 5
                </option>
              ))}
            </select>
          </label>
          <label>
            Ваш отзыв
            <textarea
              name="message"
              required
              minLength={5}
              maxLength={2000}
              rows={4}
              placeholder="Что произошло или что стоит улучшить?"
            />
          </label>
          <button className="primary" disabled={busy}>
            {busy ? 'Отправляем…' : 'Отправить отзыв'}
          </button>
        </form>
      </section>
      <section className="insight-panel">
        <h2>
          <BarChart3 size={20} />
          Обращения и план улучшений
        </h2>
        {data?.feedback.length === 0 && <p className="muted">Обращений пока нет.</p>}
        {data?.feedback.map((f) => (
          <article className="feedback-item" key={f.id}>
            <div>
              <strong>
                {labels[f.category]} · {f.rating}/5
              </strong>
              <span className="role-badge">{labels[f.status]}</span>
            </div>
            <p>{f.message}</p>
            <small className="muted">{new Date(f.createdAt).toLocaleString('ru-RU')}</small>
            {f.response && <p className="feedback-response">Ответ команды: {f.response}</p>}
            {data.maintainer && scope === 'all' && (
              <form
                className="triage-form"
                onSubmit={async (e) => {
                  e.preventDefault()
                  const form = new FormData(e.currentTarget)
                  try {
                    await api(`/feedback/${f.id}`, 'PATCH', {
                      status: form.get('status'),
                      response: form.get('response'),
                    })
                    load()
                  } catch (e) {
                    setError(e instanceof Error ? e.message : 'Ошибка изменения')
                  }
                }}
              >
                <select name="status" defaultValue={f.status} aria-label="Статус обращения">
                  {['new', 'planned', 'resolved', 'declined'].map((s) => (
                    <option key={s} value={s}>
                      {labels[s]}
                    </option>
                  ))}
                </select>
                <input
                  name="response"
                  defaultValue={f.response}
                  maxLength={1000}
                  placeholder="Ответ или следующий шаг"
                  aria-label="Ответ команды"
                />
                <button className="secondary">Обновить статус</button>
              </form>
            )}
          </article>
        ))}
      </section>
    </div>
  )
}
