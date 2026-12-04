# Итоговый проект: сервис заказов

Проект основан на копии текущего контроля из `Control_work`.
REST-контракт заказов сохранён; рабочее хранилище заменено на PostgreSQL.
Расширения из критериев: JWT, Docker Compose, каталог и корзина как отдельные
процессы с gRPC и HTTP-шлюзом. Подробное объяснение и таблица соответствия:
[REPORT.md](../materials/REPORT.md). Слайды: [DEFENSE.html](../materials/DEFENSE.html).
Пошаговый сценарий выступления с командами и ожидаемыми результатами:
[DEFENSE_PIPELINE.md](../materials/DEFENSE_PIPELINE.md).

## Запуск из чистого клона

Нужны Docker с Compose v2+; для локальных проверок — Go 1.22.0+ и make.
Все команды ниже выполняются из `Resume_work/order-service`.

```bash
cp .env.example .env
```

Заполните в `.env` значения `POSTGRES_PASSWORD`, `JWT_SECRET`, `AUTH_PASSWORD`.
Для каждого можно сгенерировать случайную строку командой `openssl rand -hex 32`.
`JWT_SECRET` должен содержать не менее 32 байт. Используйте шестнадцатеричные
строки: они не требуют экранирования в URL и при чтении `.env` оболочкой.
Настоящий `.env` исключён из Git и контекста Docker. Пример содержит пустые
секреты, поэтому без их заполнения Compose сообщит об ошибке.

```bash
docker compose up --build -d --wait
docker compose ps
curl http://127.0.0.1:8080/health
```

Если порт занят, измените `HTTP_PORT` в `.env`. По умолчанию health вернёт
`{"status":"ok"}`. Swagger: <http://127.0.0.1:8080/swagger/index.html>.
Порт HTTP опубликован только на loopback. PostgreSQL и gRPC доступны внутри сети
Compose. `health` означает доступность HTTP-процесса; соединение с БД проверяется
при старте. Отдельная готовность gRPC-процессов проверяется gRPC Health Checking.

Compose запускает PostgreSQL → миграцию → каталог и корзину → HTTP API.
Данные находятся в именованном томе `pgdata` и сохраняются после перезапуска.
Миграция повторно не меняет уже применённую версию.

```bash
docker compose logs api catalog cart migrate
docker compose stop api catalog cart
docker compose down
```

`stop` отправляет SIGTERM, обработчики завершают активные запросы (до 5 секунд),
затем закрывают соединения с БД. Compose даёт процессам 10 секунд.
`down` сохраняет том. `docker compose down -v` **удаляет данные этого проекта**;
эта команда нужна только для намеренного повтора демонстрации с чистой БД.

## JWT и демонстрация

Учётная запись задаётся `AUTH_USER` и `AUTH_PASSWORD`; регистрации пользователей
нет. Получите токен в Swagger через `POST /auth/token`:

```json
{"username":"student","password":"<AUTH_PASSWORD из .env>","scope":"write"}
```

Токен действует один час, алгоритм HS256. Нажмите Authorize и введите
`Bearer <access_token>`. `scope=write` позволяет читать и изменять данные,
`scope=read` — только читать. Поле `scope` необязательно, по умолчанию `write`.
Пользователь может выпустить себе токен с меньшими правами для демонстрации 403.
Отсутствующий, просроченный или неверно подписанный токен даёт 401;
запись с `read` даёт 403. `/health`, `/auth/token` и `/swagger/*` открыты.
В лабораторном окружении обмен идёт по HTTP и внутреннему gRPC сети Compose.

Пример заказа (POST `/api/v1/orders`, ответ 201):

```json
{"items":[{"name":"Keyboard","quantity":2,"price":500000},{"name":"Mouse","quantity":1,"price":150000}]}
```

Итог — `1150000` копеек. Возьмите `id` из ответа, получите заказ и историю,
измените статус на `processing`, затем `completed`. Попытка сменить конечный
статус даст 409. Перезапустите API и повторите чтение: данные останутся в БД.

## REST API

Все запросы и ответы — JSON, суммы — целые числа минимальных денежных единиц,
время — RFC3339, UTC. Идентификаторы заказов — положительные int64;
после откатов транзакций возможны пропуски в последовательности.

| Метод | Путь | Результат | Код |
|---|---|---|---:|
| GET | `/health` | Доступность HTTP-процесса | 200 |
| POST | `/auth/token` | JWT | 200 |
| POST | `/api/v1/orders` | Созданный заказ, заголовок Location | 201 |
| GET | `/api/v1/orders` | Список по id, при отсутствии `[]` | 200 |
| GET | `/api/v1/orders/{id}` | Заказ с текущим статусом | 200 |
| PATCH | `/api/v1/orders/{id}/status` | Заказ с новым статусом | 200 |
| GET | `/api/v1/orders/{id}/history` | История, включая начальный new | 200 |
| GET | `/api/v1/catalog` | Каталог из Catalog по gRPC | 200 |
| GET | `/api/v1/cart` | Корзина субъекта JWT | 200 |
| PUT | `/api/v1/cart/items` | Установить количество товара | 200 |
| DELETE | `/api/v1/cart` | Очистить корзину субъекта JWT | 200 |

PUT корзины: `{"product_id":1,"quantity":2}`. Повторный PUT заменяет количество.
Шлюз проверяет наличие товара через Catalog. Каталог содержит два демонстрационных
товара, добавляемых миграцией. Изменение каталога, регистрация, оплата,
автоматическое оформление корзины и привязка заказов к пользователям не входят
в задание: заказ создаётся прежним POST с позициями. Корзина хранит выбор товаров,
каталог — названия и цены; они демонстрируют требуемую декомпозицию и gRPC.

При создании нужен непустой список, непустые названия, `quantity > 0`, `price > 0`.
Стоимость — сумма `quantity × price`, переполнение int64 отклоняется.
Статусы: `new → processing/cancelled`, `processing → completed/cancelled`;
`completed` и `cancelled` конечные, повтор статуса запрещён.
JSON заказа ограничен 1 МиБ, выдачи токена — 4 КиБ. Неизвестные поля и несколько
JSON-значений в теле отклоняются.

Единый формат ошибки:

```json
{"error":"status transition is not allowed","code":"INVALID_STATUS_TRANSITION"}
```

| Код | Причины / машинные коды |
|---:|---|
| 400 | INVALID_JSON, INVALID_ID, INVALID_ORDER, INVALID_STATUS, INVALID_SCOPE, INVALID_CART_ITEM |
| 401 | UNAUTHORIZED |
| 403 | FORBIDDEN |
| 404 | ORDER_NOT_FOUND, PRODUCT_NOT_FOUND, NOT_FOUND |
| 405 | METHOD_NOT_ALLOWED |
| 409 | INVALID_STATUS_TRANSITION |
| 500 | INTERNAL_ERROR: ошибка хранилища заказов или panic |
| 503 | SERVICE_UNAVAILABLE: ошибка обращения к каталогу/корзине |

Подробности внутренних ошибок пишутся только в логи. Каждый HTTP-запрос получает
`X-Request-ID`; JSON-логи включают method, path, status, duration, request_id.

## Устройство

```text
cmd/api/          HTTP API и gRPC-клиенты (шлюз)
cmd/catalog/      отдельный gRPC-процесс Catalog
cmd/cart/         отдельный gRPC-процесс Cart
cmd/migrate/      запуск up/down
cmd/healthcheck/  проверки HTTP/gRPC для Compose
internal/order/   модели, интерфейс Repository, предметные ошибки
internal/service/ валидация, стоимость, переходы статусов, история
internal/handler/ HTTP-контракт и преобразование gRPC-ответов
internal/auth/    выдача JWT, проверка и ограничение доступа
internal/repository/postgres/ SQL-хранилище заказов
internal/repository/memory/   хранилище для быстрых API-тестов
internal/remote/  gRPC-серверы каталога/корзины и их жизненный цикл
internal/config/  конфигурация и пул PostgreSQL
migrations/       версия схемы и SQL up/down
proto/            исходный .proto и сгенерированный Go
```

Заказы: handler → service → Repository → PostgreSQL.
Каталог и корзина: HTTP handler → gRPC client → отдельный сервер → PostgreSQL.
Один сервер PostgreSQL выбран для простоты запуска; таблицы принадлежат своим
сервисам, запросов к чужим таблицам и SQL JOIN между сервисами нет.
Простейшие чтение/запись каталога и корзины не требуют отдельного слоя бизнес-логики.

## Миграции

Версия 1 создаёт `orders`, `order_items`, `order_status_history`,
`catalog_products`, `cart_items`. `schema_migrations` хранит применённую версию.
DDL и номер версии изменяются одной транзакцией под advisory lock.
`down` удаляет таблицы и данные этой версии, таблица учёта версий остаётся пустой.
Миграции запускаются отдельной командой, API не меняет схему сам.

Демонстрировать down следует на учебной БД, предварительно остановив процессы:

```bash
docker compose stop api catalog cart
docker compose run --rm migrate down
docker compose run --rm migrate up
docker compose up -d --wait
```

Успех, повторный up, down, повторный down и создание заново проверяются тестом.

## Проверки

```bash
go test ./...
go test ./internal/service -cover
make check
```

`make check` проверяет форматирование, vet, тесты с `-race` и сборку.
API-тесты в `internal/handler` запускают локальный HTTP-сервер с сервисом и
in-memory-хранилищем. Модульные тесты сервиса подменяют Repository;
тесты JWT проверяют подпись, алгоритм, срок действия и 401/403.

Интеграционные тесты используют **отдельную БД с именем, оканчивающимся на `_test`**
и пересоздают её таблицы. Ниже пароль берётся из локального `.env`:

```bash
set -a
. ./.env
set +a
docker run --name go-x5-orders-test -d -e POSTGRES_PASSWORD -e POSTGRES_DB=orders_test -p 127.0.0.1:15432:5432 postgres:17-alpine
docker exec go-x5-orders-test pg_isready -U postgres -d orders_test
```

Дождитесь ответа `accepting connections`, затем:

```bash
TEST_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:15432/orders_test?sslmode=disable" make integration
docker rm -f go-x5-orders-test
```

Проверяются HTTP → SQL, сохранение, миграции up/down, откат при ошибке,
конкуренция двух репозиториев и отмена/таймаут БД. Обычный `go test ./...`
не требует БД. Интеграционные тесты включаются тегом `integration` и не пропускаются
молча при отсутствии конфигурации.

Проверка уже запущенного Compose целиком (в той же оболочке с переменными из `.env`):

```bash
API_BASE_URL="http://127.0.0.1:${HTTP_PORT:-8080}" make api-test
```

Это отдельные тесты с тегом `blackbox`: HTTP, JWT, заказы, история, каталог и корзина
через реальные gRPC и PostgreSQL. Они создают заказ и очищают корзину тестового
пользователя; запускайте на демонстрационном окружении.
CI в корневом `.github/workflows/go-projects.yml` повторяет проверки Go для обеих
работ и интеграционные тесты итогового проекта на чистой PostgreSQL.

## Переменные окружения

| Переменная | Где используется | Значение |
|---|---|---|
| POSTGRES_USER | Compose | По умолчанию orders |
| POSTGRES_DB | Compose | По умолчанию orders |
| POSTGRES_PASSWORD | Compose | Обязательный локальный секрет |
| JWT_SECRET | API | Обязательно, от 32 байт |
| AUTH_USER | API | Обязательно; в примере student |
| AUTH_PASSWORD | API | Обязательный локальный секрет |
| HTTP_PORT | Compose | По умолчанию 8080, внешний порт |
| DATABASE_URL | Все Go-процессы с БД | Обязательно; Compose составляет сам |
| HTTP_ADDR | API | По умолчанию :8080 |
| CATALOG_ADDR | API | По умолчанию localhost:50051; Compose: catalog:50051 |
| CART_ADDR | API | По умолчанию localhost:50052; Compose: cart:50052 |
| GRPC_ADDR | Catalog / Cart | По умолчанию :50051 / :50052 |
| TEST_DATABASE_URL | Интеграционные тесты | URL отдельной БД с суффиксом _test |
| API_BASE_URL | Проверка запущенного проекта | URL HTTP API |

Для запуска без Docker установите переменные в оболочке (Go сам `.env` не читает),
обеспечьте PostgreSQL, выполните `go run ./cmd/migrate up`, затем в отдельных
терминалах `go run ./cmd/catalog`, `go run ./cmd/cart`, `go run ./cmd/api`.
Пул каждого процесса: минимум 1, максимум 10 соединений, таймаут БД 3 секунды.
HTTP-таймауты заданы явно; ожидание остановки — 5 секунд.

## Генерация

`make swagger` обновляет Swagger 2.0. `make proto` обновляет Go из proto
(нужен установленный protoc). Версии обоих Go-генераторов закреплены в Makefile.
Генерируемые файлы включены в проект: для обычной сборки генераторы не нужны.
