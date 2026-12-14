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

### Локальный стенд на macOS с Colima

Из корня проекта запустите отдельный профиль Colima. Если файла `.env` ещё нет, создайте его командой `bash deploy/init-env.sh`. Установите в нём `HTTP_PORT=18080`, чтобы использовать отдельный порт.

```bash
colima start --profile markdown-notes --activate=false --cpus 2 --memory 4 --disk 25
docker --context colima-markdown-notes compose -p markdown-notes-local up --build -d --wait --wait-timeout 180
docker --context colima-markdown-notes compose -p markdown-notes-local exec -T app smoke http://nginx:8080
```

Откройте **http://127.0.0.1:18080**. Чтобы применить изменения из рабочей копии, повторите команду `up --build`. Остановить контейнеры с сохранением данных можно командой `docker --context colima-markdown-notes compose -p markdown-notes-local down`.

После успешного CI для пуша в `main` или `master` [Delivery](.github/workflows/delivery.yml) публикует Docker-образ. Развёртывание через SSH включается переменной репозитория `ENABLE_SSH_DEPLOY=true` и требует настроенных серверов и SSH-секретов. Для локального стенда эти настройки не нужны.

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

Из корня проекта установите зависимости фронтенда и запустите линтеры. Перед запуском добавьте каталог с Go-инструментами (`go env GOPATH` + `/bin` по умолчанию) в `PATH`.

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
npm ci --prefix frontend
make lint
```

```bash
# Только выделенная тестовая БД: тесты очищают auth.users каскадно.
docker run -d --name notes-test-db -e POSTGRES_PASSWORD=test-password -e POSTGRES_DB=notes_test -p 127.0.0.1:15433:5432 postgres:16-alpine
# Дождитесь сообщения «accepting connections».
docker exec notes-test-db pg_isready -h 127.0.0.1 -U postgres -d notes_test
export TEST_DATABASE_URL='postgres://postgres:test-password@127.0.0.1:15433/notes_test?sslmode=disable'
make test
npm --prefix frontend run test:coverage
npm --prefix frontend run build
```

Для браузерных тестов сначала запустите приложение через Docker Compose по инструкции выше. Playwright по умолчанию открывает `http://127.0.0.1:8080`.

```bash
cd frontend
npx playwright install chromium firefox webkit
npm run test:e2e
```

`make test` запускает проверку на гонки данных и требует минимум **70%** покрытия серверной логики. Командные точки входа исключены из порога. Без `TEST_DATABASE_URL` интеграционные тесты пропускаются при прямом `go test`, а `make test` завершается ошибкой. В PowerShell команды из `make test` можно запустить вручную:

```powershell
go test -race '-coverpkg=markdown-notes,markdown-notes/internal/insights' '-coverprofile=coverage.out' . ./internal/... ./cmd/...
if ($LASTEXITCODE -eq 0) { go run ./cmd/coverage -file coverage.out -min 70 }
```

Playwright запускает Chromium, Firefox и WebKit. `TEST_EDGE=1` добавляет установленный Microsoft Edge.

На работающем стенде можно замерить задержку. Скрипт отправляет по 25 запросов чтения и записи. Порог `LATENCY_LIMIT_MS` по умолчанию равен 500 мс.

```bash
node scripts/check-performance.mjs
```

`make lint` проверяет форматирование Go через gofmt, запускает go vet, golangci-lint, ESLint и Prettier. В CI также запускаются ShellCheck для `deploy/*.sh` и actionlint для всех файлов в `.github/workflows/`.

[GitHub Actions](.github/workflows/ci.yml) проверяет Go с PostgreSQL 16, React, инфраструктуру и полный контейнерный стек с Playwright и восстановлением дампа. CI запускается при push в main/master, при обновлении pull request и вручную. Результаты запусков и отчёты о покрытии доступны во вкладке Actions. Обязательные проверки для слияния настраиваются отдельно в Settings → Rules. [Dependabot](.github/dependabot.yml) проверяет обновления Go, npm, Docker и Actions.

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
