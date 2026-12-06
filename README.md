# Микросервис управления пользователями

Приложение на Go 1.26 хранит пользователей в оперативной памяти. После успешных `POST`, `PUT` и `DELETE` фоновый обработчик сохраняет в S3 один JSON-объект на операцию. Объект содержит действие, ID пользователя и время события в UTC. Буфер очереди вмещает 256 событий. При переполнении события могут быть пропущены, а ошибки записи в S3 регистрируются в журнале приложения.

## Запуск

Для запуска из каталога проекта выполните эту команду.

```bash
docker compose up -d --build --wait
```

API доступен на `http://localhost:8080`, метрики на `http://localhost:8080/metrics`, консоль Silo на `http://localhost:9001`. Для учебного запуска используйте логин `auditadmin` и пароль `audit-local-password`. Их можно заменить переменными `SILO_USER` и `SILO_PASSWORD`. Бакет `user-audit` создаётся при запуске API. Объекты находятся под префиксом `audit/` и сохраняются в томе `silo-data` при пересоздании контейнера.

Для запуска из GoLand откройте корень проекта, выберите SDK Go 1.26 и запустите `main.go`. Без `S3_ENDPOINT` фоновый обработчик пишет аудит только в консоль. Для подключения внешнего хранилища задайте `S3_ENDPOINT` (HTTP(S) URL), `S3_ACCESS_KEY`, `S3_SECRET_KEY` и, при необходимости, `S3_BUCKET`.

## Проверка API

```bash
base='http://localhost:8080/api/users'

curl -i -X POST "$base" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Andrew","email":"andrew@example.com"}'

# Подставьте ID из ответа на POST.
id=1
curl -i "$base"
curl -i "$base/$id"

curl -i -X PUT "$base/$id" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Andrew Updated","email":"andrew@example.com"}'

curl -i -X DELETE "$base/$id"
curl -i "$base/$id"
```

После этих запросов в консоли Silo можно открыть бакет `user-audit` и найти JSON-объекты операций `CREATE`, `UPDATE` и `DELETE`.

## Нагрузочное тестирование

Команды ниже предназначены для Bash с доступом к Docker. Для каждого прогона `wrk` запускается в сетевом пространстве API-контейнера, поэтому адрес `localhost:8080` указывает на тестируемый сервис.

Если в WSL доступна только команда `docker.exe`, используйте её в командах ниже. Чтобы передать параметры из Bash в Windows, задайте `WSLENV`.

```bash
export WSLENV="${WSLENV:+${WSLENV}:}RATE_LIMIT:RATE_BURST"
```

```bash
RATE_LIMIT=1000000 RATE_BURST=100 docker compose up -d --wait api
docker run --rm --network "container:$(docker compose ps -q api | tr -d '\r')" alpine:3.23 \
  sh -c 'apk add --no-cache wrk >/dev/null && wrk -t2 -c20 -d30s http://localhost:8080/api/users'
```

В первом прогоне ожидаются более 1000 запросов/с, средняя задержка менее 10 мс и отсутствие строк `Socket errors` и `Non-2xx`.

```bash
RATE_LIMIT=1000 RATE_BURST=100 docker compose up -d --wait api
docker run --rm --network "container:$(docker compose ps -q api | tr -d '\r')" alpine:3.23 \
  sh -c 'apk add --no-cache wrk >/dev/null && wrk -t2 -c20 -d10s http://localhost:8080/api/users'
docker compose exec -T api wget -qO- http://127.0.0.1:8080/metrics |
  grep -E '^http_requests_total.*status="429"'
```

Во втором прогоне `wrk` должен показать `Non-2xx`, а счётчик `http_requests_total` — серию с `status="429"`.
