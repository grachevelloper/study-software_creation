import { useCallback, useEffect, useRef, useState } from 'react'
import {
  ArrowLeft,
  ArrowUpRight,
  BookOpen,
  Check,
  ChevronRight,
  Clock3,
  Code2,
  Copy,
  Download,
  FileText,
  History,
  Link2,
  LoaderCircle,
  LogOut,
  Menu,
  Plus,
  Search,
  Settings2,
  Share2,
  ShieldCheck,
  Sparkles,
  Trash2,
  Users,
  X,
} from 'lucide-react'
import { api, ApiError } from './api'
import Markdown from './Markdown'
import { draftStorageKey, useAutosave, type Draft } from './useAutosave'
import type { Editor, Note, Share, User, Version } from './types'
import InsightsPage from './InsightsPage'
import { useProductAnalytics } from './useProductAnalytics'
import { productAction } from './telemetry'

const formatDate = (date: string) =>
  new Date(date).toLocaleDateString('ru-RU', { day: 'numeric', month: 'short', year: 'numeric' })
const message = (e: unknown) => (e instanceof Error ? e.message : 'Не удалось выполнить операцию')
function download(draft: Draft) {
  const url = URL.createObjectURL(new Blob([draft.markdown], { type: 'text/markdown;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = `${draft.title.replace(/[^\p{L}\p{N}_. -]/gu, '_') || 'note'}.md`
  a.click()
  URL.revokeObjectURL(url)
}
function Modal({ title, children, close }: { title: string; children: React.ReactNode; close: () => void }) {
  const dialog = useRef<HTMLElement>(null)
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    const element = dialog.current
    element?.querySelector<HTMLElement>('input:not(:disabled), select, button')?.focus()
    const trap = (e: KeyboardEvent) => {
      if (e.key !== 'Tab' || !element) return
      const controls = Array.from(
        element.querySelectorAll<HTMLElement>(
          'button:not(:disabled), input:not(:disabled), select:not(:disabled), a[href], textarea:not(:disabled)',
        ),
      )
      const first = controls[0],
        last = controls.at(-1)
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault()
        last?.focus()
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault()
        first?.focus()
      }
    }
    document.addEventListener('keydown', trap)
    return () => {
      document.removeEventListener('keydown', trap)
      previous?.focus()
    }
  }, [])
  useEffect(() => {
    const escape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close()
    }
    document.addEventListener('keydown', escape)
    return () => document.removeEventListener('keydown', escape)
  }, [close])
  return (
    <div className="overlay" onClick={close}>
      <section
        ref={dialog}
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="modal-heading">
          <h2>{title}</h2>
          <button className="icon-button" onClick={close} aria-label="Закрыть">
            <X size={20} />
          </button>
        </div>
        {children}
      </section>
    </div>
  )
}
function ErrorBox({ error }: { error: string }) {
  return error ? (
    <div className="error" role="alert">
      {error}
    </div>
  ) : null
}

export default function App() {
  const [user, setUser] = useState<User | null>(null)
  const [ready, setReady] = useState(false)
  const [path, setPath] = useState(location.pathname)
  const [auth, setAuth] = useState(false)
  const [profile, setProfile] = useState(false)
  const [create, setCreate] = useState(false)
  const [menu, setMenu] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const [initialError, setInitialError] = useState('')
  useProductAnalytics(user, path)
  const navigate = useCallback((to: string) => {
    history.pushState({}, '', to)
    setPath(to)
    setMenu(false)
  }, [])
  useEffect(() => {
    const pop = () => setPath(location.pathname)
    window.addEventListener('popstate', pop)
    return () => window.removeEventListener('popstate', pop)
  }, [])
  useEffect(() => {
    api<User>('/users/me')
      .then(setUser)
      .catch((e: unknown) => {
        if (!(e instanceof ApiError && e.status === 401)) setInitialError(message(e))
      })
      .finally(() => setReady(true))
  }, [])
  const signOut = async () => {
    try {
      await api('/auth/logout', 'POST')
      setUser(null)
      setRefresh((v) => v + 1)
      navigate('/')
    } catch (e) {
      setInitialError(message(e))
    }
  }
  const isNote = /^\/(notes|shared)\/[^/]+$/.test(path)
  return (
    <div className="app-shell">
      <aside className={`sidebar ${menu ? 'sidebar-open' : ''}`}>
        <a
          className="brand"
          href="/"
          onClick={(e) => {
            e.preventDefault()
            navigate('/')
          }}
        >
          <span className="brand-mark">
            <Code2 size={22} />
          </span>
          <span>
            markdown<span className="brand-light">notes</span>
            <small>ПРОСТРАНСТВО ДЛЯ МЫСЛЕЙ</small>
          </span>
        </a>
        <button className="primary new-note" onClick={() => (user ? setCreate(true) : setAuth(true))}>
          <Plus size={18} /> Новая заметка <kbd>+</kbd>
        </button>
        <div className="nav-caption">РАБОЧЕЕ ПРОСТРАНСТВО</div>
        <button className={`nav-item ${path === '/' ? 'active' : ''}`} onClick={() => navigate('/')}>
          <FileText size={18} /> Все заметки <ChevronRight className="nav-arrow" size={16} />
        </button>
        <button
          className={`nav-item ${path === '/insights' ? 'active' : ''}`}
          onClick={() => navigate('/insights')}
        >
          <History size={18} />
          Аналитика и отзывы
        </button>
        <div className="sidebar-info">
          <span className="small-icon">
            <BookOpen size={19} />
          </span>
          <strong>Мысли обретают форму</strong>
          <p>Пишите в Markdown, делитесь идеями и создавайте вместе.</p>
          <span className="info-link">Просто текст. Больше возможностей.</span>
        </div>
        <div className="sidebar-bottom">
          <div className="secure-label">
            <ShieldCheck size={14} /> Сохранено под вашим контролем
          </div>
          {user ? (
            <>
              <button className="account" onClick={() => setProfile(true)}>
                <span className="avatar">{user.displayName.slice(0, 1).toUpperCase()}</span>
                <span>
                  <strong>{user.displayName}</strong>
                  <small>@{user.login}</small>
                </span>
                <Settings2 size={17} />
              </button>
              <button className="logout" onClick={() => void signOut()}>
                <LogOut size={14} /> Выйти из аккаунта
              </button>
            </>
          ) : (
            <button className="account guest-account" onClick={() => setAuth(true)}>
              <span className="avatar">Г</span>
              <span>
                <strong>Гостевой доступ</strong>
                <small>Войти в пространство</small>
              </span>
              <ArrowUpRight size={17} />
            </button>
          )}
        </div>
      </aside>
      <main className="workspace">
        <header className="topbar">
          <div className="breadcrumb">
            <button
              className="icon-button mobile-menu"
              onClick={() => setMenu(!menu)}
              aria-label="Открыть меню"
            >
              <Menu size={20} />
            </button>
            <span>Рабочее пространство</span>
            <ChevronRight size={14} />
            <strong>
              {isNote ? 'Заметка' : path === '/insights' ? 'Аналитика и отзывы' : 'Все заметки'}
            </strong>
          </div>
          <div className="topbar-right">
            <span className="local-badge">
              <span /> Личное пространство
            </span>
            {!user && (
              <button className="text-button" onClick={() => setAuth(true)}>
                Войти <ArrowUpRight size={15} />
              </button>
            )}
          </div>
        </header>
        {initialError && (
          <div className="page-error">
            <ErrorBox error={initialError} />
            <button className="text-button" onClick={() => location.reload()}>
              Повторить подключение
            </button>
          </div>
        )}
        {!ready ? (
          <div className="loading">
            <LoaderCircle className="spin" /> Подключаем пространство…
          </div>
        ) : path === '/insights' ? (
          <InsightsPage signedIn={!!user} signIn={() => setAuth(true)} />
        ) : isNote ? (
          <NotePage
            key={`${path}:${user?.id ?? 'guest'}:${refresh}`}
            path={path}
            user={user}
            navigate={navigate}
            signIn={() => setAuth(true)}
          />
        ) : (
          <Library
            key={`${user?.id}:${refresh}`}
            user={user}
            open={navigate}
            create={() => (user ? setCreate(true) : setAuth(true))}
          />
        )}
      </main>
      {auth && (
        <Modal title="Ваше пространство для идей" close={() => setAuth(false)}>
          <AuthForm
            done={(u) => {
              setUser(u)
              setAuth(false)
              setInitialError('')
            }}
          />
        </Modal>
      )}
      {create && (
        <Modal title="Новая заметка" close={() => setCreate(false)}>
          <CreateForm
            done={(n) => {
              setCreate(false)
              setRefresh((v) => v + 1)
              navigate(`/notes/${n.id}`)
            }}
          />
        </Modal>
      )}
      {profile && user && (
        <Modal title="Настройки профиля" close={() => setProfile(false)}>
          <ProfileForm
            user={user}
            update={setUser}
            deleted={() => {
              setUser(null)
              setProfile(false)
              navigate('/')
            }}
          />
        </Modal>
      )}
    </div>
  )
}

function Library({
  user,
  open,
  create,
}: {
  user: User | null
  open: (path: string) => void
  create: () => void
}) {
  const [notes, setNotes] = useState<Note[]>([])
  const [filter, setFilter] = useState('all')
  const [search, setSearch] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(!!user)
  const load = useCallback(() => {
    if (!user) return
    api<{ items: Note[] }>('/notes')
      .then((r) => {
        setNotes(r.items)
        setError('')
      })
      .catch((e: unknown) => setError(message(e)))
      .finally(() => setLoading(false))
  }, [user])
  useEffect(load, [load])
  const filtered = notes.filter(
    (n) =>
      (filter === 'all' || (filter === 'mine' ? n.role === 'OWNER' : n.role === 'EDITOR')) &&
      n.title.toLowerCase().includes(search.toLowerCase()),
  )
  return (
    <div className="library">
      <div className="page-heading">
        <div>
          <div className="eyebrow">ВАШИ ИДЕИ, В ОДНОМ МЕСТЕ</div>
          <h1>
            Все заметки<span className="heading-dot">.</span>
          </h1>
          <p>Освободите мысли. Сохраните главное.</p>
        </div>
        <button className="primary heading-create" onClick={create}>
          <Plus size={18} /> Создать заметку
        </button>
      </div>
      <section className="welcome-card">
        <div>
          <span className="welcome-label">
            <Sparkles size={14} /> МЕНЬШЕ ШУМА. БОЛЬШЕ СМЫСЛА.
          </span>
          <h2>
            Большие идеи начинаются
            <br />с простой заметки.
          </h2>
          <p>
            От первого наброска до общего проекта —<br />
            пространство, в котором удобно думать.
          </p>
          <button className="welcome-action" onClick={create}>
            Записать первую мысль <ArrowUpRight size={17} />
          </button>
        </div>
        <div className="note-illustration" aria-hidden="true">
          <div className="paper paper-back" />
          <div className="paper paper-front">
            <span className="illustration-tag"># мои идеи</span>
            <div className="ink-line long" />
            <div className="ink-line" />
            <div className="ink-line short" />
            <div className="check-line">
              <Check size={14} />
              <span />
            </div>
            <div className="check-line">
              <Check size={14} />
              <span />
            </div>
            <div className="paper-footer">
              <span>Markdown</span>
              <Code2 size={17} />
            </div>
          </div>
          <span className="floating-star">✦</span>
          <span className="floating-dot" />
        </div>
      </section>
      <div className="library-toolbar">
        <div className="tabs">
          {[
            ['all', 'Все заметки'],
            ['mine', 'Мои'],
            ['shared', 'Доступные мне'],
          ].map(([key, label]) => (
            <button key={key} className={filter === key ? 'selected' : ''} onClick={() => setFilter(key)}>
              {label}
              {key === 'all' && <span className="count">{notes.length}</span>}
            </button>
          ))}
        </div>
        <label className="search">
          <Search size={16} />
          <input
            placeholder="Найти по названию…"
            aria-label="Поиск по названию"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <kbd>⌕</kbd>
        </label>
      </div>
      <ErrorBox error={error} />
      {error && (
        <button className="secondary" onClick={load}>
          Повторить
        </button>
      )}
      {loading ? (
        <div className="loading">
          <LoaderCircle className="spin" /> Загружаем заметки…
        </div>
      ) : (
        <div className="notes-grid">
          {filtered.map((n) => (
            <button key={n.id} className="note-card" onClick={() => open(`/notes/${n.id}`)}>
              <div className="card-top">
                <span className="file-icon">
                  <FileText size={22} />
                </span>
                <span className={`role-badge ${n.role === 'EDITOR' ? 'editor-badge' : ''}`}>
                  {n.role === 'OWNER' ? 'Моя заметка' : 'Совместная'}
                </span>
              </div>
              <h3>{n.title}</h3>
              <div className="card-meta">
                <span>
                  <Clock3 size={13} /> {formatDate(n.updatedAt)}
                </span>
                <ArrowUpRight size={17} />
              </div>
              <div className="expiry">Доступна до {formatDate(n.expiredAt)}</div>
            </button>
          ))}
          <button className="create-card" onClick={create}>
            <span>
              <Plus size={23} />
            </span>
            <strong>{notes.length ? 'Ещё одна идея?' : 'Начните с чистого листа'}</strong>
            <small>{user ? 'Создать новую заметку' : 'Войдите, чтобы сохранить заметку'}</small>
          </button>
        </div>
      )}
      {!loading && notes.length > 0 && filtered.length === 0 && (
        <p className="empty-result">По вашему запросу заметок нет.</p>
      )}
      <footer className="library-footer">
        <span>
          <Code2 size={15} /> Сделано для ваших мыслей
        </span>
        <span>Markdown · Совместная работа · История версий</span>
      </footer>
    </div>
  )
}

function AuthForm({ done }: { done: (u: User) => void }) {
  const [register, setRegister] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault()
        setBusy(true)
        setError('')
        const f = new FormData(e.currentTarget)
        const body = { login: f.get('login'), password: f.get('password') }
        try {
          if (register) await api('/auth/register', 'POST', { ...body, displayName: f.get('displayName') })
          await api('/auth/login', 'POST', body)
          done(await api<User>('/users/me'))
        } catch (e) {
          setError(message(e))
        } finally {
          setBusy(false)
        }
      }}
    >
      <p className="muted">Сохраняйте заметки и приглашайте соавторов.</p>
      <div className="auth-tabs">
        <button
          type="button"
          className={!register ? 'selected' : ''}
          onClick={() => {
            setRegister(false)
            setError('')
          }}
        >
          Вход
        </button>
        <button
          type="button"
          className={register ? 'selected' : ''}
          onClick={() => {
            setRegister(true)
            setError('')
          }}
        >
          Регистрация
        </button>
      </div>
      <label>
        Логин
        <input
          name="login"
          autoComplete="username"
          required
          minLength={3}
          maxLength={40}
          pattern="[A-Za-z0-9_.\-]+"
          placeholder="your.name"
        />
      </label>
      {register && (
        <label>
          Как к вам обращаться
          <input name="displayName" maxLength={80} autoComplete="nickname" placeholder="Ваше имя" />
        </label>
      )}
      <label>
        Пароль
        <input
          name="password"
          type="password"
          minLength={8}
          maxLength={256}
          required
          autoComplete={register ? 'new-password' : 'current-password'}
          placeholder="Не менее 8 символов"
        />
      </label>
      <ErrorBox error={error} />
      <button className="primary full" disabled={busy}>
        {busy ? 'Подождите…' : register ? 'Создать аккаунт' : 'Войти'}
      </button>
    </form>
  )
}
function CreateForm({ done }: { done: (n: Note) => void }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault()
        setBusy(true)
        const f = new FormData(e.currentTarget)
        try {
          done(
            await api<Note>('/notes', 'POST', {
              title: f.get('title'),
              markdown: '',
              lifetimeDays: Number(f.get('lifetime')),
            }),
          )
        } catch (e) {
          setError(message(e))
        } finally {
          setBusy(false)
        }
      }}
    >
      <label>
        Название
        <input name="title" placeholder="О чём будет ваша заметка?" required maxLength={200} autoFocus />
      </label>
      <label>
        Срок жизни
        <select name="lifetime" defaultValue="" required>
          <option disabled value="">
            Выберите срок хранения
          </option>
          <option value="7">7 дней</option>
          <option value="30">30 дней</option>
          <option value="90">90 дней</option>
        </select>
      </label>
      <p className="muted small">
        После окончания срока заметка и история станут недоступны. Срок нельзя изменить.
      </p>
      <ErrorBox error={error} />
      <button className="primary full" disabled={busy}>
        {busy ? 'Создаём…' : 'Создать заметку'}
      </button>
    </form>
  )
}
function ProfileForm({
  user,
  update,
  deleted,
}: {
  user: User
  update: (u: User) => void
  deleted: () => void
}) {
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [deleting, setDeleting] = useState(false)
  const [busy, setBusy] = useState(false)
  return (
    <>
      <form
        onSubmit={async (e) => {
          e.preventDefault()
          setBusy(true)
          const f = new FormData(e.currentTarget)
          try {
            update(await api<User>('/users/me', 'PATCH', { displayName: f.get('displayName') }))
            setSuccess('Профиль обновлён')
            setError('')
          } catch (e) {
            setError(message(e))
          } finally {
            setBusy(false)
          }
        }}
      >
        <label>
          Логин
          <input value={user.login} disabled />
        </label>
        <label>
          Отображаемое имя
          <input name="displayName" defaultValue={user.displayName} maxLength={80} required />
        </label>
        <button className="primary full" disabled={busy}>
          Сохранить профиль
        </button>
      </form>
      <p className="success" role="status">
        {success}
      </p>
      <ErrorBox error={error} />
      <div className="danger-zone">
        <h3>Удаление аккаунта</h3>
        <p className="muted small">Все ваши заметки, версии и ссылки будут удалены безвозвратно.</p>
        {!deleting ? (
          <button className="danger" onClick={() => setDeleting(true)}>
            Удалить аккаунт
          </button>
        ) : (
          <form
            onSubmit={async (e) => {
              e.preventDefault()
              const f = new FormData(e.currentTarget)
              setBusy(true)
              try {
                await api('/users/me', 'DELETE', { confirm: true, password: f.get('password') })
                deleted()
              } catch (e) {
                setError(message(e))
              } finally {
                setBusy(false)
              }
            }}
          >
            <label>
              Подтвердите пароль
              <input name="password" type="password" required autoComplete="current-password" />
            </label>
            <button className="danger" disabled={busy}>
              Подтверждаю удаление аккаунта
            </button>
          </form>
        )}
      </div>
    </>
  )
}

function NotePage({
  path,
  user,
  navigate,
  signIn,
}: {
  path: string
  user: User | null
  navigate: (p: string) => void
  signIn: () => void
}) {
  const [note, setNote] = useState<Note | null>(null)
  const [error, setError] = useState('')
  const [code, setCode] = useState(0)
  const [reload, setReload] = useState(0)
  const endpoint = path.startsWith('/shared/') ? '/notes/shared/' + path.split('/')[2] : path
  useEffect(() => {
    let alive = true
    api<Note>(endpoint)
      .then((n) => {
        if (alive) {
          setNote(n)
          setError('')
        }
      })
      .catch((e: unknown) => {
        if (alive) {
          setError(message(e))
          setCode(e instanceof ApiError ? e.status : 0)
        }
      })
    return () => {
      alive = false
    }
  }, [endpoint, reload])
  if (error)
    return (
      <div className="note-error">
        <span className="file-icon">
          <FileText />
        </span>
        <h1>
          {code === 410
            ? 'Срок заметки истёк'
            : code === 404
              ? 'Заметка не найдена'
              : 'Не удалось открыть заметку'}
        </h1>
        <ErrorBox error={error} />
        <button className="secondary" onClick={() => setReload((n) => n + 1)}>
          Повторить
        </button>
        <button className="text-button" onClick={() => navigate('/')}>
          Вернуться к заметкам
        </button>
      </div>
    )
  if (!note)
    return (
      <div className="loading">
        <LoaderCircle className="spin" /> Открываем заметку…
      </div>
    )
  return (
    <NoteWorkspace
      key={`${note.id}:${reload}`}
      note={note}
      endpoint={endpoint}
      user={user}
      back={() => navigate('/')}
      signIn={signIn}
      reload={() => setReload((n) => n + 1)}
    />
  )
}
function NoteWorkspace({
  note,
  endpoint,
  user,
  back,
  signIn,
  reload,
}: {
  note: Note
  endpoint: string
  user: User | null
  back: () => void
  signIn: () => void
  reload: () => void
}) {
  const storageKey = user && note.role !== 'READER' ? draftStorageKey(user.id, note.id) : undefined
  const editable = storageKey !== undefined
  const [draft, setDraft] = useState<Draft>(() => {
    if (storageKey) {
      try {
        const data = JSON.parse(localStorage.getItem(storageKey) ?? 'null') as Draft | null
        if (data && typeof data.title === 'string' && typeof data.markdown === 'string') return data
      } catch {
        /* Invalid local drafts do not prevent opening a note. */
      }
    }
    return { title: note.title, markdown: note.markdown }
  })
  const [mode, setMode] = useState(editable ? 'split' : 'preview')
  const [panel, setPanel] = useState('')
  const [copied, setCopied] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState(false)
  const [error, setError] = useState('')
  const autosave = useAutosave(note, endpoint, draft, storageKey)
  const bytes = new TextEncoder().encode(draft.markdown).length
  const statusLabels = {
    saved: 'Сохранено',
    pending: 'Ожидание ввода…',
    saving: 'Сохранение…',
    error: 'Не сохранено',
    conflict: 'Конфликт версий',
  }
  const leave = () => {
    if (
      !autosave.dirty ||
      confirm('Изменения ещё не сохранены на сервере. Черновик останется в браузере. Выйти?')
    )
      back()
  }
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(location.origin + '/notes/' + note.id)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      setError('Не удалось скопировать ссылку. Используйте адрес страницы.')
    }
  }
  return (
    <div className="note-workspace">
      <div className="note-toolbar">
        <button className="text-button" onClick={leave}>
          <ArrowLeft size={16} /> Все заметки
        </button>
        <div className="note-actions">
          {editable && (
            <span className={`save-status ${autosave.status}`} role="status">
              {autosave.status === 'saved' ? (
                <Check size={14} />
              ) : autosave.status === 'saving' ? (
                <LoaderCircle size={14} className="spin" />
              ) : (
                <Clock3 size={14} />
              )}
              {statusLabels[autosave.status]}
            </span>
          )}
          <button
            className="icon-button"
            title="Скачать Markdown"
            aria-label="Скачать Markdown"
            onClick={() => download(draft)}
          >
            <Download size={18} />
          </button>
          <button className="secondary" onClick={() => void copy()}>
            {copied ? <Check size={15} /> : <Link2 size={15} />}
            {copied ? 'Скопировано' : 'Ссылка'}
          </button>
          {note.role === 'OWNER' && (
            <button className="primary" onClick={() => setPanel('share')}>
              <Share2 size={15} /> Поделиться
            </button>
          )}
        </div>
      </div>
      <div className="document-heading">
        {editable ? (
          <input
            className="title-input"
            aria-label="Название заметки"
            maxLength={200}
            value={draft.title}
            onChange={(e) => setDraft({ ...draft, title: e.target.value })}
          />
        ) : (
          <h1>{note.title}</h1>
        )}
        <div className="document-meta">
          <span>
            <Clock3 size={13} /> До {formatDate(note.expiredAt)}
          </span>
          <span>Ревизия {autosave.revision}</span>
          <span className="role-badge">
            {note.role === 'OWNER' ? 'Владелец' : note.role === 'EDITOR' ? 'Редактор' : 'Публичный просмотр'}
          </span>
        </div>
      </div>
      {!user && (
        <div className="reader-banner">
          <BookOpen size={17} />
          <span>Вы просматриваете опубликованную заметку.</span>
          <button className="text-button" onClick={signIn}>
            Войти в аккаунт <ArrowUpRight size={14} />
          </button>
        </div>
      )}
      {editable && (
        <>
          <ErrorBox error={autosave.error} />
          {(autosave.status === 'error' || autosave.status === 'conflict') && (
            <div className="recovery-actions">
              <button className="secondary" onClick={() => download(draft)}>
                Скачать мой черновик
              </button>
              {autosave.status === 'error' ? (
                <button className="primary" onClick={() => void autosave.save()}>
                  Повторить сохранение
                </button>
              ) : (
                <button
                  className="secondary"
                  onClick={() => {
                    if (
                      confirm('Загрузить актуальную версию? Сначала скачайте свой черновик для сравнения.')
                    ) {
                      if (storageKey) localStorage.removeItem(storageKey)
                      reload()
                    }
                  }}
                >
                  Загрузить актуальную версию
                </button>
              )}
            </div>
          )}
        </>
      )}
      <ErrorBox error={error} />
      <div className="editor-bar">
        <div className="tabs">
          {editable && (
            <>
              <button
                className={mode === 'edit' ? 'selected' : ''}
                onClick={() => {
                  setMode('edit')
                  productAction('mode_changed')
                }}
              >
                <Code2 size={15} /> Редактор
              </button>
              <button
                className={mode === 'split' ? 'selected' : ''}
                onClick={() => {
                  setMode('split')
                  productAction('mode_changed')
                }}
              >
                Рядом
              </button>
            </>
          )}
          <button
            className={mode === 'preview' ? 'selected' : ''}
            onClick={() => {
              setMode('preview')
              productAction('mode_changed')
            }}
          >
            <BookOpen size={15} /> Просмотр
          </button>
        </div>
        {note.role === 'OWNER' && (
          <div className="owner-actions">
            <button className="text-button" onClick={() => setPanel('history')}>
              <History size={15} /> История
            </button>
            <button
              className="icon-button danger-text"
              aria-label="Удалить заметку"
              onClick={() => setDeleteConfirm(true)}
            >
              <Trash2 size={16} />
            </button>
          </div>
        )}
      </div>
      <div className={`editor-surface mode-${mode}`}>
        {mode !== 'preview' && editable && (
          <div className="source-pane">
            <div className="pane-label">MARKDOWN</div>
            <textarea
              className="markdown-editor"
              aria-label="Markdown-текст"
              value={draft.markdown}
              spellCheck={false}
              placeholder={'# Здесь начинается ваша мысль\n\nПишите, создавайте списки, добавляйте ссылки…'}
              onChange={(e) => setDraft({ ...draft, markdown: e.target.value })}
            />
          </div>
        )}
        {mode !== 'edit' && (
          <div className="preview-pane">
            <div className="pane-label">ПРЕДПРОСМОТР</div>
            {draft.markdown ? (
              <Markdown>{draft.markdown}</Markdown>
            ) : (
              <div className="preview-empty">
                <FileText size={28} />
                <p>Место для ваших идей</p>
                <small>Здесь появится оформленная заметка</small>
              </div>
            )}
          </div>
        )}
      </div>
      <div className="editor-footer">
        <span>
          {draft.markdown.length.toLocaleString('ru-RU')} символов · {Math.ceil(bytes / 1024)} КБ / 1024 КБ
        </span>
        <span>
          {bytes > 1048576
            ? 'Превышен допустимый размер'
            : editable
              ? 'Автосохранение через 2 секунды'
              : 'GitHub Flavored Markdown'}
        </span>
      </div>
      {panel === 'share' && (
        <Modal title="Доступ к заметке" close={() => setPanel('')}>
          <Sharing note={note} />
        </Modal>
      )}
      {panel === 'history' && (
        <Modal title="История версий" close={() => setPanel('')}>
          <VersionHistory
            note={note}
            revision={autosave.revision}
            dirty={autosave.dirty}
            restored={() => {
              if (storageKey) localStorage.removeItem(storageKey)
              setPanel('')
              reload()
            }}
          />
        </Modal>
      )}
      {deleteConfirm && (
        <Modal title="Удалить заметку?" close={() => setDeleteConfirm(false)}>
          <p className="muted">Заметка, её история и ссылки будут удалены безвозвратно.</p>
          <button
            className="danger full"
            onClick={async () => {
              try {
                await api(`/notes/${note.id}`, 'DELETE', { confirm: true })
                if (storageKey) localStorage.removeItem(storageKey)
                back()
              } catch (e) {
                setError(message(e))
                setDeleteConfirm(false)
              }
            }}
          >
            Подтверждаю удаление заметки
          </button>
        </Modal>
      )}
    </div>
  )
}

function Sharing({ note }: { note: Note }) {
  const [editors, setEditors] = useState<Editor[]>([])
  const [tokens, setTokens] = useState<Share[]>([])
  const [link, setLink] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const base = `/notes/${note.id}`
  const load = useCallback(
    () =>
      Promise.all([api<{ items: Editor[] }>(base + '/editors'), api<{ items: Share[] }>(base + '/tokens')])
        .then(([e, t]) => {
          setEditors(e.items)
          setTokens(t.items)
        })
        .catch((e: unknown) => setError(message(e))),
    [base],
  )
  useEffect(() => {
    void load()
  }, [load])
  const revoke = async (path: string) => {
    try {
      await api(path, 'DELETE')
      await load()
    } catch (e) {
      setError(message(e))
    }
  }
  return (
    <>
      <p className="muted small">
        Просмотр по публичному адресу доступен всем. Для редактирования нужен аккаунт.
      </p>
      <form
        onSubmit={async (e) => {
          e.preventDefault()
          setBusy(true)
          setError('')
          const f = new FormData(e.currentTarget)
          try {
            await api(base + '/editors', 'POST', { login: f.get('login') })
            await load()
          } catch (e) {
            setError(message(e))
          } finally {
            setBusy(false)
          }
        }}
      >
        <label>
          Пригласить редактора
          <div className="inline-form">
            <input name="login" required placeholder="Логин зарегистрированного пользователя" />
            <button className="primary" disabled={busy}>
              <Users size={16} /> Добавить
            </button>
          </div>
        </label>
      </form>
      <div className="member-list">
        {editors.map((e) => (
          <div key={e.userId}>
            <span>
              <strong>{e.displayName}</strong>
              <small>@{e.login}</small>
            </span>
            <button
              className="text-button danger-text"
              onClick={() => void revoke(base + '/editors/' + e.userId)}
            >
              Убрать
            </button>
          </div>
        ))}
        {editors.length === 0 && <p className="muted small">Редакторы ещё не добавлены.</p>}
      </div>
      <h3 className="section-title">Временная ссылка</h3>
      <form
        onSubmit={async (e) => {
          e.preventDefault()
          setBusy(true)
          setError('')
          const f = new FormData(e.currentTarget)
          try {
            const result = await api<{ path: string }>(base + '/tokens', 'POST', {
              type: f.get('type'),
              expiresInMinutes: Number(f.get('minutes')),
            })
            setLink(location.origin + result.path)
            await load()
          } catch (e) {
            setError(message(e))
          } finally {
            setBusy(false)
          }
        }}
      >
        <div className="form-columns">
          <label>
            Права
            <select name="type">
              <option value="READ">READ — просмотр</option>
              <option value="WRITE">WRITE — правка после входа</option>
            </select>
          </label>
          <label>
            Срок
            <select name="minutes">
              <option value="60">1 час</option>
              <option value="1440">1 день</option>
              <option value="10080">7 дней</option>
            </select>
          </label>
        </div>
        <button className="secondary full" disabled={busy}>
          <Link2 size={16} /> Создать ссылку
        </button>
      </form>
      {link && (
        <label className="generated-link">
          Скопируйте ссылку сейчас
          <input readOnly value={link} onFocus={(e) => e.target.select()} />
          <button
            className="text-button"
            onClick={() => {
              void navigator.clipboard
                .writeText(link)
                .catch(() => setError('Выделите и скопируйте ссылку вручную'))
            }}
          >
            <Copy size={14} /> Скопировать
          </button>
        </label>
      )}
      <div className="member-list">
        {tokens.map((t) => (
          <div key={t.id}>
            <span>
              <strong>{t.type}</strong>
              <small>До {formatDate(t.expiresAt)}</small>
            </span>
            <button className="text-button danger-text" onClick={() => void revoke(base + '/tokens/' + t.id)}>
              Отозвать
            </button>
          </div>
        ))}
      </div>
      <ErrorBox error={error} />
    </>
  )
}
function VersionHistory({
  note,
  revision,
  dirty,
  restored,
}: {
  note: Note
  revision: number
  dirty: boolean
  restored: () => void
}) {
  const [versions, setVersions] = useState<Version[]>([])
  const [selected, setSelected] = useState<Version | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    api<{ items: Version[] }>(`/notes/${note.id}/versions`)
      .then((r) => setVersions(r.items))
      .catch((e: unknown) => setError(message(e)))
  }, [note.id])
  return (
    <>
      <p className="muted small">
        Начальная версия и снимки между сеансами с перерывом от 10 минут. Перед восстановлением сохраняется
        текущий текст.
      </p>
      <ErrorBox error={error} />
      <div className="version-list">
        {versions.map((v) => (
          <button
            key={v.id}
            className={`version-item ${selected?.id === v.id ? 'chosen' : ''}`}
            onClick={() => setSelected(v)}
          >
            <History size={17} />
            <span>
              <strong>
                Версия {v.number} · {v.title}
              </strong>
              <small>
                {formatDate(v.createdAt)} · {v.authorName} · ревизия {v.revision}
              </small>
            </span>
            <ChevronRight size={16} />
          </button>
        ))}
      </div>
      {selected && (
        <div className="version-preview">
          <h3>{selected.title}</h3>
          <Markdown>{selected.markdown}</Markdown>
          <button
            className="primary full"
            disabled={busy || dirty}
            onClick={async () => {
              if (!confirm('Восстановить эту версию? Текущее состояние останется в истории.')) return
              setBusy(true)
              try {
                await api(`/notes/${note.id}/versions/${selected.id}/restore`, 'POST', {
                  expectedRevision: revision,
                })
                restored()
              } catch (e) {
                setError(message(e))
              } finally {
                setBusy(false)
              }
            }}
          >
            Восстановить версию {selected.number}
          </button>
          {dirty && <p className="muted small">Дождитесь сохранения текущих изменений.</p>}
        </div>
      )}
    </>
  )
}
