# Развёртывание и эксплуатация

## ВМ и доступ

Учебный стенд: VirtualBox, Ubuntu Server **24.04 LTS x86-64**, 2 CPU, 4 ГБ RAM, 25 ГБ диска. Адаптер NAT; проброс `127.0.0.1:2222` хоста → `22` гостя. Локальный bind важен: он не открывает SSH всему внешнему интерфейсу хоста.

Установите Ubuntu с OpenSSH Server. Через консоль ВМ обновите систему и запустите bootstrap из копии исходников:

```bash
sudo apt update && sudo apt upgrade -y
sudo bash deploy/setup-ubuntu.sh
sudo passwd deploy
```

Пароль `deploy` нужен для локального sudo. SSH будет принимать только ключи. Команды Docker выполняются через sudo; членство в группе docker пользователю не выдаётся.

Установите открытый ключ в `/home/deploy/.ssh/authorized_keys` (каталог 700, файл 600, владелец deploy). С хоста проверьте во втором сеансе:

```bash
ssh -p 2222 deploy@127.0.0.1
```

После успешной проверки ключа установите настройки SSH из проекта. Сохраняйте открытую консоль ВМ до повторной проверки подключения:

```bash
sudo install -m 600 deploy/ssh/00-markdown-notes.conf /etc/ssh/sshd_config.d/00-markdown-notes.conf
sudo sshd -t
sudo sshd -T | grep -E 'permitrootlogin|passwordauthentication|kbdinteractiveauthentication|allowusers|permitopen'
sudo systemctl reload ssh
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp
sudo ufw enable
sudo ufw status verbose
```

`AllowUsers deploy` ограничивает вход этим пользователем; если на сервере нужны другие администраторы, перечислите их до установки drop-in. `PermitOpen` разрешает туннели только к приложению и Prometheus. Префикс `00` обеспечивает приоритет перед `50-cloud-init.conf`: OpenSSH использует первое значение. Проверьте фактический вывод `sshd -T`, а не только синтаксис.

## Перенос и запуск

Передайте исходники, включая скрытые файлы, без `.env`, `.git`, `.tools` и `node_modules`. Например, из корня проекта на хосте:

```bash
tar --exclude=.git --exclude=.env --exclude=.tools --exclude=frontend/node_modules --exclude=frontend/dist -czf /tmp/markdown-notes.tar.gz .
scp -P 2222 /tmp/markdown-notes.tar.gz deploy@127.0.0.1:/tmp/
```

В SSH-сеансе:

```bash
cd /opt/markdown-notes
tar -xzf /tmp/markdown-notes.tar.gz
umask 077
bash deploy/init-env.sh
chmod 600 .env
sudo docker compose config --quiet
sudo docker compose up --build -d --wait --wait-timeout 180
sudo docker compose ps
sudo docker compose exec -T app smoke http://nginx:8080
```

При запуске архивной команды выбирайте выходной архив **вне** текущего каталога, например `/tmp/markdown-notes.tar.gz`, чтобы не включить архив в самого себя. На Windows можно использовать `git archive -o ../markdown-notes.tar.gz HEAD` после фиксации необходимых файлов или передать рабочую копию SCP. Секреты генерируйте на ВМ.

В `.env` адрес БД — **db:5432**, а не localhost. PostgreSQL создаёт отдельную роль notes с `NOSUPERUSER NOCREATEDB NOCREATEROLE`. Сам PostgreSQL не публикует порт. Проверка роли:

```bash
sudo docker compose exec -T db psql -U notes -d notes -c 'SELECT current_user, rolsuper, rolcreatedb, rolcreaterole FROM pg_roles WHERE rolname=current_user;'
sudo ss -lnt
```

Go работает как UID 10001, Nginx как UID 101; файловые системы read-only, capabilities удалены. Контейнерные журналы ограничены тремя файлами по 10 МБ. PostgreSQL использует `pgdata:/var/lib/postgresql/data`; пересоздание контейнера сохраняет том.

На хосте откройте туннель:

```bash
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 -p 2222 deploy@127.0.0.1
```

Откройте http://127.0.0.1:8080. Передача до ВМ шифруется SSH. Для внешнего размещения потребуется TLS на внешнем reverse proxy, `SECURE_COOKIES=true` и корректная передача Host. Публичное размещение не входит в учебный MVP.

Go нужен на ВМ только для разработки/интеграционных тестов: runtime и smoke уже содержатся в образе. Если запускаете `make test`, установите Go 1.26.12 из официального архива с проверкой SHA-256 и создайте отдельную БД с именем, содержащим `test`. `TEST_DATABASE_URL` должен указывать на эту выделенную БД, а не на рабочую notes. Node 24 нужен только для разработки; контейнерная сборка включает его автоматически.

## Мониторинг

```bash
sudo bash deploy/install-operations.sh
sudo systemctl status prometheus prometheus-node-exporter --no-pager
sudo journalctl -u prometheus --since '10 minutes ago'
```

Prometheus и NodeExporter устанавливаются как systemd-службы, интерфейсы привязаны к `127.0.0.1:9090` и `127.0.0.1:9100`. Приложение опрашивается через Nginx на `127.0.0.1:8080/metrics` каждые 15 секунд. По умолчанию HTTP_PORT должен оставаться 8080; при его изменении обновите scrape target и SSH drop-in.

Для просмотра:

```bash
ssh -N -L 127.0.0.1:9090:127.0.0.1:9090 -p 2222 deploy@127.0.0.1
```

На http://127.0.0.1:9090 выполните `up`: должны быть `app=1`, `node=1`. Правила: `up{job="app"} == 0` в течение 2 минут; свободное место `/` менее 15% в течение 5 минут. Тестирование правил без остановки стенда:

```bash
cd /opt/markdown-notes/deploy/prometheus
promtool test rules alerts.test.yml
```

Проверка отказа на учебном стенде: `sudo docker compose stop app`, дождаться firing, затем `sudo docker compose start app` и проверить recovery. Правила видны в интерфейсе Prometheus; доставка уведомлений в почту/мессенджер требует отдельного Alertmanager и канала получателя. Внешний blackbox/HTTP-наблюдатель с другого узла нужен для обнаружения отказа всей ВМ: локальный Prometheus при этом тоже остановится.

## Копирование и восстановление

`install-operations.sh` включает ежедневный systemd timer. Копии по умолчанию находятся в `/var/backups/markdown-notes`, каталог 700, файлы 600, хранение 7 дней. `pg_dump -Fc` создаёт согласованный архив; `pg_restore --list` проверяет оглавление до переименования `.partial` в `.dump`. `flock` исключает параллельные задания.

```bash
sudo systemctl start markdown-notes-backup.service
sudo journalctl -u markdown-notes-backup.service --no-pager
sudo systemctl list-timers markdown-notes-backup.timer
sudo bash deploy/backup.sh
sudo bash deploy/restore-check.sh /var/backups/markdown-notes/notes-YYYYMMDDTHHMMSSZ.dump
```

`restore-check.sh` создаёт уникальную временную БД, восстанавливает с `--exit-on-error`, проверяет таблицы и удаляет только эту временную БД. Для полного теста сохранности тома и приложения:

```bash
sudo bash deploy/verify-recovery.sh
```

Он создаёт контрольную заметку, пересоздаёт **контейнер** db с сохранением тома, сравнивает ответ HTTP, создаёт/восстанавливает дамп и запускает отдельный Go-контейнер на восстановленной БД. Чтение выполняется из Nginx-контейнера по внутренней сети; основной backend на восстановленную БД не переключается. Контрольные ресурсы удаляются автоматически. Во время пересоздания db будет краткая недоступность; выполняйте упражнение в учебном окне обслуживания.

Для копии вне ВМ настройте SSH-ключ и known_hosts для root и создайте `/etc/markdown-notes-backup.env` с режимом 600:

```text
BACKUP_REMOTE=backup@backup-host:/srv/backups/markdown-notes
```

Адрес задаётся администратором. SCP выполняется до применения локальной ротации; при ошибке передачи задание завершается ошибкой. Проверяйте таймер и журнал, регулярно восстанавливайте копию на отдельном стенде. Секреты БД и `.env` сохраняйте отдельно в защищённом месте; pg_dump не сохраняет роли кластера.

## Диагностика, обновление и откат

```bash
sudo docker compose logs --tail=100 app nginx
sudo docker compose logs --tail=100 db
sudo journalctl -u docker -u prometheus -u markdown-notes-backup.service --since today
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/metrics
```

Перед обновлением сделайте проверенный дамп и сохраните текущий образ с уникальным тегом, Compose, SQL-миграции и `.env` в защищённой копии. Например:

```bash
sudo bash deploy/backup.sh
sudo docker image tag markdown-notes:local markdown-notes:rollback-20261213
sudo docker compose build
sudo docker compose up -d --wait --wait-timeout 180
sudo docker compose exec -T app smoke http://nginx:8080
```

При ошибке верните старую рабочую копию конфигурации и `APP_IMAGE=markdown-notes:rollback-20261213` в `.env`, затем `sudo docker compose up -d --no-build --wait`. Совместимость старого бинарника со схемой необходимо проверить. Для несовместимого изменения схемы сначала остановите app/nginx, восстановите предобновленческий дамп в **новую** базу под notes, замените имя базы в DATABASE_URL и запустите старый образ без сборки. Старую БД сохраните до проверки; данные после момента дампа в такой ветке отката будут потеряны.

После отказа ВМ подготовьте резервную Ubuntu, восстановите защищённые конфигурации и образ, создайте роль notes и новую БД, загрузите внешнюю копию через `pg_restore --exit-on-error --no-owner`, запустите приложение, выполните health и smoke, затем переключите туннель/точку доступа. Для успешного ежедневного копирования целевой RPO — около 24 часов. Фактический RTO измеряется упражнением восстановления. `restart: unless-stopped` обеспечивает перезапуск процессов и после перезагрузки ВМ, но не заменяет резервный хост и внешнюю копию.
