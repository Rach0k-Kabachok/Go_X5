# Сервис заказов

## Запуск

```bash
go mod download
go run ./cmd/api
```

По умолчанию сервер слушает `:8080`. Адрес задаётся переменной окружения:

```bash
HTTP_ADDR=127.0.0.1:9090 go run ./cmd/api
```

Проверка: `curl http://localhost:8080/health` вернёт `{"status":"ok"}`.
Swagger UI доступен по адресу <http://localhost:8080/swagger/index.html>.
Документация и ресурсы UI поставляются с приложением.

## API

Запросы и ответы используют JSON. Денежные суммы — целые числа в минимальных
денежных единицах (например, копейках), время — UTC в формате RFC3339.

| Метод | Путь | Результат | Код |
|---|---|---|---:|
| GET | `/health` | Доступность сервера | 200 |
| POST | `/api/v1/orders` | Созданный заказ | 201 |
| GET | `/api/v1/orders` | Массив заказов в порядке создания; `[]`, если пусто | 200 |
| GET | `/api/v1/orders/{id}` | Один заказ | 200 |
| PATCH | `/api/v1/orders/{id}/status` | Заказ с новым статусом | 200 |
| GET | `/api/v1/orders/{id}/history` | История статусов в хронологическом порядке | 200 |

Пример последовательности запросов к только что запущенному серверу:

```bash
curl -i -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":500000},{"name":"Mouse","quantity":1,"price":150000}]}'

curl http://localhost:8080/api/v1/orders
curl http://localhost:8080/api/v1/orders/1

curl -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' -d '{"status":"processing"}'

curl -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' -d '{"status":"completed"}'

curl http://localhost:8080/api/v1/orders/1/history
```

В этом примере итоговая стоимость равна `1150000`. Заказ содержит поля `id`,
`items`, `total_price`, `status`, `created_at`. История выдаётся отдельным
маршрутом; каждая запись содержит `status` и `changed_at`. Первая запись —
`new` с временем создания заказа. При создании также возвращается заголовок
`Location` с URL заказа. Идентификаторы — положительные `int64`, выдаются по порядку.

## Бизнес-правила и ошибки

Заказ должен содержать хотя бы одну позицию. У каждой позиции название должно
содержать символы, отличные от пробелов, `quantity > 0`, `price > 0`.
Стоимость вычисляется как сумма `quantity × price` с проверкой переполнения `int64`.
JSON-тело ограничено 1 МиБ; неизвестные поля, неверные типы, пустое тело и несколько
JSON-значений в одном запросе отклоняются с кодом 400.

Начальный статус — `new`. Разрешены только переходы:

- `new → processing`;
- `new → cancelled`;
- `processing → completed`;
- `processing → cancelled`.

`completed` и `cancelled` — конечные. Повтор текущего статуса считается
недопустимым переходом. Отклонённый переход не меняет заказ и историю.

Все ошибки имеют одинаковый формат:

```json
{"error":"status transition is not allowed","code":"INVALID_STATUS_TRANSITION"}
```

| HTTP-код | `code` | Причина |
|---|---|---|
| 400 | `INVALID_JSON` | Ошибка формата или размера тела |
| 400 | `INVALID_ID` | Идентификатор не является положительным `int64` |
| 400 | `INVALID_ORDER` | Невалидные позиции или переполнение стоимости |
| 400 | `INVALID_STATUS` | Неизвестный или пустой статус |
| 404 | `ORDER_NOT_FOUND` | Заказ отсутствует |
| 404 | `NOT_FOUND` | Маршрут отсутствует |
| 405 | `METHOD_NOT_ALLOWED` | Метод не поддерживается маршрутом |
| 409 | `INVALID_STATUS_TRANSITION` | Переход запрещён |
| 500 | `INTERNAL_ERROR` | Внутренняя ошибка или паника |

Причины предметных ошибок распознаются через `errors.Is`, включая обёрнутые ошибки.
Внутренние подробности и стек паники попадают только в логи.

## Устройство проекта

```text
cmd/api/                     сборка зависимостей и запуск HTTP-сервера
internal/order/              модели, предметные ошибки, интерфейс Repository
internal/handler/            маршруты, JSON, HTTP-коды, middleware
internal/service/            валидация, стоимость, переходы и история
internal/repository/memory/  хранение заказов в памяти
docs/                        сгенерированные docs.go, swagger.json, swagger.yaml
```

Поток запроса: `handler → service → repository`. Зависимости передаются через
конструкторы; сервис работает с интерфейсом репозитория. HTTP-слой использует
`chi`, документация — `swaggo`, тесты — `testing` и `testify/require`.

`log/slog` пишет JSON-логи в stdout. Для каждого запроса
записываются `method`, `path`, `status`, `duration`, `request_id`
## Проверки

```bash
go test ./...
go test ./internal/service/... -cover
go test -race ./...
go vet ./...
go build ./...
```

`make check` выполняет форматирование, vet, тесты и сборку. `make cover` выводит
покрытие сервисного слоя и сохраняет локальный `coverage.out`, исключённый из Git.

API-тесты в `internal/handler/api_test.go` запускают локальный HTTP-сервер
с настоящими обработчиками, сервисом и in-memory-хранилищем. Проверяют создание,
чтение, список, все разрешённые переходы, конечные статусы, историю, невалидные
запросы, HTTP-коды и доступность Swagger. Входят в обычный `go test ./...`.
Ошибки 500 и recovery проверяются в `middleware_test.go`.

## Обновление Swagger

Аннотации находятся в `cmd/api/main.go` и у HTTP-обработчиков. После изменения API:

```bash
make swagger
```

Команда запускает закреплённую версию генератора:

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.4 init -g cmd/api/main.go -o docs --requiredByDefault
```

Сгенерированные файлы находятся в репозитории и нужны для сборки.
Обычный запуск не требует повторной генерации. JSON-спецификация доступна
по `/swagger/doc.json`. После изменений документации выполните `make check`.
