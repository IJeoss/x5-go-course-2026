# order service

backend-сервис заказов, итоговый проект курса go от x5 tech в МИФИ

сервис позволяет создавать заказы, получать их список и содержимое, изменять статус и просматривать историю его изменений. REST API сохранен со времени текущего контроля, а данные теперь хранятся в postgreSQL

## что изменилось

относительно версии `current-control`:

- in-memory-хранилище заменено postgreSQL-репозиторием с миграциями goose и транзакциями
- контекст передается от входящего запроса до БД
- добавлен worker pool для фонового формирования чеков
- реализован graceful shutdown HTTP-сервера, gRPC-сервера и воркеров
- добавлены JWT-авторизация, docker compose и дополнительный gRPC-интерфейс
- добавлены тесты новой логики, включая интеграционные тесты postgreSQL

## запуск

требования: go 1.27.5, docker с compose v2, `curl`, `jq` и `openssl` для команд ниже. все команды выполняются из директории проекта

```bash
[ -f .env ] || cp .env.example .env
openssl rand -hex 32
printf '%s\n' 'demo-password' | go run ./cmd/hash-password
```

заполнить в `.env` поля `JWT_SECRET` (вывод `openssl`) и `AUTH_PASSWORD_HASH` (вывод `hash-password`, в одинарных кавычках). `demo-password` используется только как пример локального пароля; при необходимости заменить его своим. реальные секреты и `.env` не коммитятся

### переменные окружения

| переменная | значение по умолчанию / пример | назначение |
|---|---|---|
| `POSTGRES_PASSWORD` | `orders_dev` (локальный пример) | пароль postgreSQL для compose |
| `DATABASE_URL` | `postgres://orders:orders_dev@127.0.0.1:55415/orders?sslmode=disable` | обязательная строка подключения при локальном запуске go |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |
| `GRPC_ADDRESS` | `:9090` | адрес gRPC-сервера |
| `WORKER_COUNT` | `4` | число воркеров |
| `WORKER_QUEUE_SIZE` | `32` | размер буфера канала задач |
| `SHUTDOWN_TIMEOUT` | `10s` | общий таймаут остановки |
| `JWT_SECRET` | обязательная, не менее 32 байт | ключ подписи JWT |
| `JWT_TTL` | `15m` | срок действия токена |
| `AUTH_LOGIN` | `student` (пример в `.env.example`) | обязательный логин учебного пользователя при локальном запуске go |
| `AUTH_PASSWORD_HASH` | обязательная | bcrypt-хеш пароля |

при изменении пароля postgreSQL нужно согласовать его с локальным `DATABASE_URL`; для учебного окружения удобно использовать пароль без специальных символов URL. compose передает приложению собственный адрес БД внутри сети контейнеров и использует фиксированные внутренние порты HTTP и gRPC. `HTTP_ADDR` и `GRPC_ADDRESS` можно менять при локальном запуске go

### docker compose

```bash
docker compose up -d --build
docker compose ps -a
curl --retry 10 --retry-connrefused --retry-delay 1 -fsS http://localhost:8080/health
```

сначала запускается postgreSQL, после его healthcheck применяется миграция, затем запускается приложение. данные хранятся в volume `postgres_data`. порты опубликованы только на loopback-интерфейсе хоста: HTTP - 8080, gRPC - 9090, postgreSQL - 55415

в `Dockerfile` описаны multi-stage сборка, отдельный образ миграций, запуск от непривилегированного пользователя и healthcheck. в compose на остановку контейнера отводится 15 с; при увеличении `SHUTDOWN_TIMEOUT` нужно согласовать его со `stop_grace_period`

### локальный запуск go

```bash
set -a
. ./.env
set +a

docker compose stop app
docker compose up -d --wait postgres
docker compose run --rm migrate
go run ./cmd/api
```

## архитектура

![архитектура приложения](docs/images/architecture.png)

| пакет | ответственность |
|---|---|
| `cmd/api` | конфигурация, сборка компонентов, запуск и остановка серверов |
| `internal/order` | предметные модели, ошибки и интерфейс репозитория |
| `internal/handler` | HTTP API, JSON, middleware |
| `internal/grpcapi` | gRPC API, авторизация и преобразование ошибок |
| `internal/service` | валидация, расчет стоимости и правила смены статуса |
| `internal/repository/postgres` | SQL-запросы, транзакции и пул соединений |
| `internal/repository/memory` | хранилище для тестов |
| `internal/worker` | ограниченная очередь и обработка фоновых задач |
| `internal/auth` | проверка пароля и выпуск/проверка JWT |

HTTP и gRPC используют один сервисный слой. HTTP middleware обеспечивает идентификатор запроса, структурированное логирование через `slog` и восстановление после паники. бизнес-логика не зависит от транспорта и конкретной реализации хранилища. контекст запроса передается первым аргументом по цепочке до репозитория, на каждую операцию с БД устанавливается таймаут в 3 с

## хранение данных

postgreSQL 16, `sqlx` и драйвер `pgx`. при старте выполняется проверка соединения через `PingContext`. пул ограничен 10 открытыми соединениями, из них не более 5 простаивающих; максимальное время жизни соединения составляет 30 мин

![структура базы данных](docs/images/database.png)

целостность обеспечивают внешние ключи, ограничения `CHECK` и составной первичный ключ `(order_id, position)` для позиций. наличие хотя бы одной позиции и первой записи истории обеспечивается логикой приложения и транзакцией. для получения истории используется индекс по `(order_id, id)`

цены хранятся целыми числами (`int64`) в минимальных денежных единицах. при расчете суммы проверяется переполнение. новый заказ создается со статусом `new`

![переходы между статусами заказа](docs/images/order-states.png)

`completed` и `cancelled` - конечные статусы

создание заказа, его позиций и первой записи истории выполняется в одной транзакции. при смене статуса обновление заказа и добавление записи истории также атомарны. условие `WHERE id = $2 AND status = $3` защищает от конкурентного изменения статуса: если ожидаемый статус уже изменился, возвращается конфликт. при чтении заказа и списка используется `repeatable read` для получения согласованного снимка данных

## REST API

swagger UI: [localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html)

для обновления спецификации после изменений API:

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/api/main.go -o docs --parseInternal
```

| метод | маршрут | JWT |
|---|---|---|
| GET | `/health` | нет |
| POST | `/api/v1/auth/login` | нет |
| POST | `/api/v1/orders` | да |
| GET | `/api/v1/orders` | да |
| GET | `/api/v1/orders/{id}` | да |
| PATCH | `/api/v1/orders/{id}/status` | да |
| GET | `/api/v1/orders/{id}/history` | да |

ошибки возвращаются в едином JSON-формате с полями `error` и `code`: 400 - некорректный запрос, 401 - отсутствие авторизации, 404 - заказ не найден, 409 - недопустимый переход или конкурентное изменение статуса, 500 - внутренняя ошибка без раскрытия деталей БД

для ручной проверки есть [коллекция postman](postman/README.md) и [orders.http](orders.http), адаптированные под JWT. после успешной авторизации токен автоматически сохраняется и подставляется в защищенные запросы

для HTTP-клиента goland создать рядом с `orders.http` локальный файл `http-client.private.env.json`:

```json
{
  "local": {
    "auth_login": "student",
    "auth_password": "demo-password"
  }
}
```

выбрать окружение `local`, указать свои учетные данные и выполнить запрос авторизации. после создания заказа подставить полученный ID в переменную `@id` в начале `orders.http`. сам файл с учетными данными добавлен в `.gitignore`

### авторизация и проверка API

в сценарии ниже используются учебные учетные данные из примера (если логин или пароль были изменены, заменить их в запросе авторизации)

пароль проверяется через bcrypt, токены подписываются HS256. middleware проверяет подпись и срок действия токена, защищенные запросы используют заголовок `Authorization: Bearer <token>`

```bash
BASE_URL=http://localhost:8080

#проверка запроса без токена (401)
curl -i "$BASE_URL/api/v1/orders"

TOKEN=$(curl -fsS -X POST "$BASE_URL/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"login":"student","password":"demo-password"}' | jq -er .access_token)

#создание заказа
ORDER_ID=$(curl -fsS -X POST "$BASE_URL/api/v1/orders" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":500}]}' | jq -er .id)

curl -fsS "$BASE_URL/api/v1/orders/$ORDER_ID" \
  -H "Authorization: Bearer $TOKEN" | jq

curl -fsS "$BASE_URL/api/v1/orders" \
  -H "Authorization: Bearer $TOKEN" | jq

#изменение статуса
curl -fsS -X PATCH "$BASE_URL/api/v1/orders/$ORDER_ID/status" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"status":"processing"}' | jq

curl -fsS "$BASE_URL/api/v1/orders/$ORDER_ID/history" \
  -H "Authorization: Bearer $TOKEN" | jq
```

при использовании compose можно проверить сохранение данных после перезапуска приложения:

```bash
docker compose restart app
curl --retry 10 --retry-connrefused --retry-delay 1 -fsS "$BASE_URL/health"
curl -fsS "$BASE_URL/api/v1/orders/$ORDER_ID" \
  -H "Authorization: Bearer $TOKEN" | jq
curl -fsS "$BASE_URL/api/v1/orders/$ORDER_ID/history" \
  -H "Authorization: Bearer $TOKEN" | jq
```

ожидаемый результат: прежний ID и время создания, две единицы товара, сумма 1000, статус `processing` и история `new -> processing`. если токен истек, повторить запрос авторизации

## gRPC

контракт: [proto/orders/v1/orders.proto](proto/orders/v1/orders.proto), сгенерированный go-код находится в `gen/orders/v1`

сервис `orders.v1.OrderService` предоставляет два RPC-метода: `GetOrder` и `GetOrderHistory`. запросы передают JWT в metadata, контекст доходит до сервисного слоя, предметные ошибки преобразуются в gRPC status codes

проверка через собственный клиент (с токеном и ID из REST-сценария):

```bash
export ORDER_API_TOKEN="$TOKEN"

go run ./cmd/grpc-client -address localhost:9090 -id "$ORDER_ID"
go run ./cmd/grpc-client -address localhost:9090 -id "$ORDER_ID" -history
```

REST остается основным интерфейсом для создания и изменения заказов; gRPC использует то же хранилище и бизнес-логику для операций чтения

## worker pool и остановка

после успешного коммита создания заказа в буферизованный канал передается его ID. четыре воркера по умолчанию имитируют формирование чека; результат записывается в структурированный лог с `order_id` и `worker_id`

постановка задачи неблокирующая (`TrySubmit`). если очередь заполнена или пул остановлен, необязательный чек пропускается с записью предупреждения в лог, а успешно сохраненный заказ остается доступным. ошибка транзакции задачу не создает

```bash
docker compose logs --tail=50 app
```

при `SIGINT` или `SIGTERM`:

<img src="docs/images/graceful-shutdown.png" alt="порядок остановки приложения" width="360">

1. HTTP и gRPC прекращают прием новых запросов и ожидают завершения активных
2. при истечении таймаута соединения серверов закрываются принудительно
3. отменяется контекст воркеров; завершение пула ожидается через `WaitGroup` и канал в пределах оставшегося времени общего таймаута
4. закрывается пул соединений postgreSQL

для остановки контейнера:

```bash
docker compose stop app
docker compose logs --tail=20 app
docker compose down
```

обычный `down` сохраняет volume с данными

## миграции и тесты

миграции хранятся в `migrations/`. при штатном запуске compose автоматически выполняет `up`. отдельное применение:

```bash
docker compose run --rm migrate
```

интеграционные тесты запускаются на отдельной учебной БД. настроить ее один раз (если база уже создана, команду `createdb` пропустить):

```bash
set -a
. ./.env
set +a

docker compose up -d --wait postgres
docker compose exec -T postgres createdb -U orders orders_test

export TEST_DATABASE_URL="postgres://orders:${POSTGRES_PASSWORD}@127.0.0.1:55415/orders_test?sslmode=disable"
TEST_MIGRATION_URL="postgres://orders:${POSTGRES_PASSWORD}@postgres:5432/orders_test?sslmode=disable"

docker compose run --rm --no-deps migrate -dir /migrations postgres "$TEST_MIGRATION_URL" up
docker compose run --rm --no-deps migrate -dir /migrations postgres "$TEST_MIGRATION_URL" down
docker compose run --rm --no-deps migrate -dir /migrations postgres "$TEST_MIGRATION_URL" up
```

`down` удаляет таблицы миграции, поэтому выполняется только на отдельной пустой тестовой БД, не на БД с заказами

```bash
go test -count=1 ./...
go test -race -count=1 -cover ./...
go vet ./...
go build ./...
```

без `TEST_DATABASE_URL` интеграционные тесты postgreSQL пропускаются. для отдельной проверки их выполнения:

```bash
go test -v -count=1 ./internal/repository/postgres
```

### что проверяется тестами

| сценарий | проверка |
|---|---|
| расчет суммы и допустимые переходы | [`TestCreateOrder`, `TestCreateOrderInvalid`, `TestUpdateStatus`](internal/service/order_service_test.go) |
| REST-контракт и ошибки API | [`TestOrderLifecycle`, `TestOrderAPIErrors`](internal/handler/router_test.go) |
| сохранение заказа, чтение и конфликт статуса | [`TestCreateGetList`, `TestUpdateStatus`](internal/repository/postgres/order_repository_test.go) |
| откат при сбое создания или изменения статуса | [`TestCreateRollback`, `TestUpdateStatusRollback`](internal/repository/postgres/order_repository_test.go) |
| постановка задачи только после успешной записи | [`TestCreateSubmitsReceiptAfterSave`, `TestCreateDoesNotSubmitReceiptOnFailure`](internal/service/order_service_test.go) |
| ограничение параллелизма, переполнение очереди и отмена | [`TestPoolLimitsConcurrencyAndQueue`, `TestPoolStopsOnCancellation`](internal/worker/pool_test.go) |
| проверка JWT и чтение через gRPC | [`TestIssueAndVerify`](internal/auth/jwt_test.go), [`TestOrderRPC`, `TestOrderRPCRequiresJWT`](internal/grpcapi/server_test.go) |

сохранение данных именно после перезапуска процесса проверяется отдельным REST-сценарием выше

## ограничения

- один учебный пользователь, без регистрации, ролей и refresh-токенов
- REST и gRPC без TLS, рассчитаны на локальное окружение
- формирование чека имитируется, очередь не сохраняется в БД; при переполнении и остановке возможна потеря фоновых задач
- список заказов возвращается без пагинации
