# Markdown Notes

**Go 1.26 + React 19 + TypeScript + PostgreSQL 16** — публикация Markdown-заметок и совместная работа. React собирается Vite и обслуживается Go через Nginx. Единственный опубликованный порт — `127.0.0.1:8080`.

Реализованы регистрация, вход, обновление и отзыв сессий, CRUD профиля, заметки на 7/30/90 дней, публичное чтение, владелец и редакторы, GFM, автосохранение через 2 секунды, защита от конфликтов, история и восстановление, удаление, READ/WRITE-ссылки, метрики, резервное копирование и CI.

## Быстрый запуск

Требуется запущенный Docker Engine / Docker Desktop с Compose v2.

```bash
bash deploy/init-env.sh
docker compose config --quiet
docker compose up --build -d --wait --wait-timeout 180
docker compose exec -T app smoke http://nginx:8080
```

Для Windows вместо первой команды:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/init-env.ps1
```

Откройте **http://127.0.0.1:8080** и зарегистрируйте аккаунт. Начальные пароли и демонстрационные аккаунты не встроены. Генераторы создают `.env` с уникальными секретами и отказываются перезаписывать существующий файл.

Данные находятся в именованном томе `pgdata`. `docker compose down` сохраняет их; флаг `-v` удаляет том и данные. После изменения пароля в `.env` пароль существующей роли PostgreSQL нужно менять отдельно: init-скрипт выполняется только для пустого тома.

## Разработка

Нужны Go **1.26.12**, Node.js **24** и отдельная PostgreSQL. Контейнерная БД на хост не публикуется. Для разработки:

```bash
docker run -d --name notes-dev-db -e POSTGRES_PASSWORD=dev-password -e POSTGRES_DB=notes_dev -p 127.0.0.1:15432:5432 postgres:16-alpine
export DATABASE_URL='postgres://postgres:dev-password@127.0.0.1:15432/notes_dev?sslmode=disable'
export JWT_SECRET="$(openssl rand -hex 32)"
go mod download
go run .
```

Во втором терминале:

```bash
cd frontend
npm ci
npm run dev
```

Интерфейс разработки — http://127.0.0.1:5173; Vite проксирует `/api` в Go на `:8080`. Предварительно остановите контейнерный `nginx`, если он занимает порт 8080. Для запуска Go с готовым интерфейсом выполните `cd frontend && npm ci && npm run build`, затем `go run .` из корня.

PowerShell использует `$env:DATABASE_URL='…'` и `$env:JWT_SECRET='…'` вместо `export`. `.env` автоматически читает Compose; при `go run` передайте переменные в окружение самостоятельно.

## Тесты, линтеры и CI

```bash
# Только выделенная тестовая БД: тесты очищают auth.users каскадно.
docker run -d --name notes-test-db -e POSTGRES_PASSWORD=test-password -e POSTGRES_DB=notes_test -p 127.0.0.1:15433:5432 postgres:16-alpine
export TEST_DATABASE_URL='postgres://postgres:test-password@127.0.0.1:15433/notes_test?sslmode=disable'
make test
make lint
cd frontend
npm ci
npm run test:coverage
npm run build
npx playwright install chromium firefox webkit
npm run test:e2e
```

`make test` запускает race detector и проверяет минимум **70%** покрытия серверной логики. Командные точки входа исключены из порога. Без `TEST_DATABASE_URL` интеграционные тесты пропускаются при прямом `go test`, а `make test` завершается ошибкой. В PowerShell используйте `go test '-coverprofile=coverage.out' . ./cmd/...`. Проверяются пакеты `. ./cmd/...`, чтобы не захватывать Go-исходники из `frontend/node_modules`.

Проверка задержки чтения/записи на работающем стенде: `node scripts/check-performance.mjs` (25 запросов каждого вида; максимум 500 мс, порог можно задать через `LATENCY_LIMIT_MS`). Playwright запускает Chromium, Firefox и WebKit; `TEST_EDGE=1` добавляет установленный Microsoft Edge.

Линтеры: golangci-lint **2.16.0** (`errcheck`, `govet`, `staticcheck`, `ineffassign`, `unused`), gofmt, ESLint с React Hooks, Prettier, ShellCheck и actionlint. Команды: `golangci-lint run . ./cmd/...`, `cd frontend && npm run lint && npm run format:check`.

[GitHub Actions](.github/workflows/ci.yml) проверяет Go с PostgreSQL 16, React, инфраструктуру и полный контейнерный стек с Playwright и восстановлением дампа. Запуск — push в main/master, pull request и вручную. Пороги покрытия обязательны, отчёты сохраняются как artifacts. [Dependabot](.github/dependabot.yml) проверяет Go, npm, Docker и Actions. Workflow начнёт работать после отправки файлов в GitHub; branch protection настраивает владелец в Settings → Rules.

## Доступ и сохранение

- Публичный `/notes/{id}` доступен без аккаунта. OWNER/EDITOR могут писать; историей, доступом и удалением управляет только OWNER.
- READ-ссылка всегда открывается в режиме чтения. WRITE разрешает зарегистрированному пользователю править только указанную заметку; каждая правка получает его `userId`. Это согласует ссылки из отчёта с требованием аудита из плана.
- Access JWT действует 15 минут; refresh — 7 дней. В браузере токены передаются в HttpOnly SameSite=Strict cookies. Refresh атомарно вращает оба токена; logout немедленно отзывает текущую сессию. Пароли: PBKDF2-HMAC-SHA256, 600 000 итераций и индивидуальная соль.
- Автосохранение с `expectedRevision` предотвращает перезапись чужих изменений. При ошибке черновик остаётся в редакторе и localStorage; доступны повтор и скачивание `.md`. Устаревший черновик после перезагрузки требует разрешения конфликта.
- История содержит начальное состояние, снимок предыдущего сеанса при паузе от 10 минут и состояния до/после восстановления. Полные снимки позволяют восстанавливать текст независимо от цепочки diff. Сохранение, авторство и история атомарны.
- Срок 7/30/90 дней обязателен и неизменяем. После истечения API возвращает `410`, затем очистка удаляет данные в пределах 24 часов; после физического удаления возвращается `404`.
- GFM поддерживает таблицы, задачи и зачёркивание. HTML отключён, опасные URL блокируются, внешние изображения допускаются только по HTTPS. Лимит текста — 1 МиБ UTF-8.

## Документация

- [Ubuntu, SSH, UFW, мониторинг, backup и откат](docs/DEPLOYMENT.md).
- [Соответствие плану и отчёту, проверки и ограничения](docs/REQUIREMENTS.md).
- [Архитектура и структура данных](docs/ARCHITECTURE.md).
- [Результаты выполненных проверок](docs/VALIDATION.md).
- [OpenAPI 3.0.3](Api-Contract.json): `/api`, совместимые псевдонимы `/api/v1`.
- [Исходный план](PLAN.md).

`/health/live` — процесс, `/healthz` и `/health/ready` — БД, `/metrics` — Prometheus. Логи содержат ID запроса и пользователя; токены, пароли и текст заметок не записываются. Обновление OpenAPI: `node scripts/generate-openapi.mjs`; проверка актуальности: та же команда с `--check`.

Файлы для Ubuntu находятся в `deploy/`. Их наличие не означает установку служб на удалённую ВМ: для фактической установки нужен доступ к выбранному Ubuntu-хосту.
