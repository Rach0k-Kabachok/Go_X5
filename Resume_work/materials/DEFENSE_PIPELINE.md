# Полный сценарий защиты сервиса заказов

Это последовательность выступления и живой демонстрации именно этого проекта.
В каждом этапе указано, что открыть, что сказать и какой результат показать.
Блока вопросов и ответов здесь нет.

Презентация предусмотрена в материалах семинара, поэтому используйте готовые
[слайды DEFENSE.html](DEFENSE.html). Откройте их в браузере: переключение стрелками
←/→, кнопка «Печать / PDF» позволяет сохранить презентацию в PDF.
Команды выполняйте в одном терминале, чтобы сохранялись переменные с токенами
и идентификатором заказа. Браузер со Swagger и редактор кода держите рядом.

## 0. Подготовить до начала выступления

Понадобятся Docker с Compose v2+, Go 1.22.0+, make, curl и Python 3.
Python используется только для формирования JSON и чтения полей ответов;
для самого приложения он не нужен.

Откройте в редакторе:

- `cmd/api/main.go` — запуск и остановка API;
- `internal/service/order_service.go` — бизнес-правила;
- `internal/repository/postgres/order_repository.go` — SQL и транзакции;
- `migrations/001_init.up.sql` и `001_init.down.sql` — схема и откат;
- `proto/shop.proto` — контракты каталога и корзины;
- `compose.yaml` — процессы и порядок запуска.

Подготовьте терминал:

```bash
cd /home/ivan/Programming_repos/Go_X5/Resume_work/order-service
```

Если локального `.env` ещё нет, скопируйте `.env.example` в `.env` и заполните
`POSTGRES_PASSWORD`, `JWT_SECRET`, `AUTH_PASSWORD`. Для каждого секрета подойдёт
результат отдельного запуска `openssl rand -hex 32`. Существующий `.env`
перезаписывать не нужно. Подготовьте его до демонстрации экрана.

Загрузите настройки, выделите отдельный проект Compose и каталог для ответов:

```bash
set -a
. ./.env
set +a
export COMPOSE_PROJECT_NAME=go-x5-defense
export HTTP_PORT=18080
BASE_URL="http://127.0.0.1:${HTTP_PORT}"
umask 077
DEMO_DIR=$(mktemp -d)
```

Порт `18080` должен быть свободен; при необходимости выберите другой.
Для интеграционных тестов далее также понадобится свободный порт `15432`.
Имя `go-x5-defense` используйте только для этой демонстрации. Оно отделяет
контейнеры и том от обычного запуска проекта `go-x5-final`.

Если в этом демонстрационном окружении уже была репетиция, перед новым показом
можно очистить **только его**:

```bash
docker compose -p go-x5-defense down -v
```

Команда удаляет данные тома `go-x5-defense`. Это подготовка чистой учебной БД;
не подставляйте сюда имя окружения с нужными данными.

Заранее выполните один полный прогон сценария. Это загрузит зависимости Go
и Docker-образы. На самой защите всё равно покажите сборку и запуск; повторное
использование кеша не мешает демонстрации.

Подготовьте ссылку на репозиторий и ветку с отправленной версией:

```text
https://github.com/Rach0k-Kabachok/Go_X5
Папка: Resume_work/order-service
```

Ветку уточните командой `git branch --show-current`. Перед сдачей изменения
должны находиться в удалённом репозитории; локальный сценарий этого не делает.
Не открывайте `.env` и файлы токенов на демонстрации экрана.

## 1. Представить задачу — слайд 1

**Показать:** первый слайд презентации.

**Сказать:**

> Мой проект — сервис заказов на Go. Он создаёт заказы, рассчитывает стоимость,
> возвращает заказ и список заказов, меняет статус по заданным правилам
> и хранит историю изменений.
>
> За основу взята моя работа текущего контроля. В итоговой версии хранение
> в памяти заменено на PostgreSQL, добавлены миграции, транзакции, передача
> контекста и корректная остановка. Из расширений реализованы JWT, контейнерный
> запуск и отдельные сервисы каталога и корзины с gRPC.

## 2. Объяснить архитектуру — слайд 2

**Показать:** второй слайд, затем дерево `cmd/` и `internal/` в редакторе.

**Сказать:**

> Для заказов используются три слоя: HTTP-обработчик, сервис бизнес-логики
> и репозиторий. Обработчик отвечает за JSON и HTTP-коды. Сервис проверяет
> позиции, считает стоимость и определяет допустимость переходов статуса.
> Репозиторий отвечает за SQL и транзакции. Зависимости собираются в cmd/api,
> сервис работает через интерфейс Repository.
>
> API одновременно служит HTTP-шлюзом к каталогу и корзине. Каталог и корзина
> запускаются отдельными процессами и доступны шлюзу через gRPC. Каталог хранит
> названия и цены товаров, корзина — выбор пользователя из JWT.
>
> Для учебного запуска используется один PostgreSQL. У сервисов свои таблицы,
> они не читают таблицы друг друга. Корзина не оформляет заказ автоматически:
> создание заказа сохраняет исходный REST-контракт с передачей позиций.

Коротко открыть `proto/shop.proto`, показать сервисы `Catalog` и `Cart`.
Отметить, что Go-код клиентов и серверных интерфейсов сгенерирован из контракта.

## 3. Объяснить данные и транзакции — слайд 3

**Показать:** третий слайд и `migrations/001_init.up.sql`.

**Сказать:**

> Основные таблицы — orders, order_items и order_status_history. Позиции
> и история связаны с заказом внешними ключами. Первичные ключи задают
> уникальность, ограничения проверяют положительные значения и допустимые
> статусы. Для чтения истории есть индекс по заказу и порядку записей.
>
> Создание заказа, его позиций и первой записи истории выполняется одной
> транзакцией. Смена статуса и добавление истории — тоже одна транзакция.
> При ошибке изменения откатываются.
>
> При обновлении строка заказа блокируется FOR UPDATE, затем проверяется
> предыдущий статус. Это защищает от конфликтов даже между несколькими
> экземплярами API. При чтении связанных данных используется единый снимок
> REPEATABLE READ.

Показать в SQL-репозитории `Create`, затем `Update`: `Begin`, `Commit`,
отложенный `Rollback` и `FOR UPDATE`. Перечитывать весь файл не нужно.

## 4. Показать сборку и миграции на чистой БД — слайд 7

**Сказать:**

> Теперь покажу воспроизводимый запуск: сначала сборка, затем чистая база,
> применение и откат миграции, после этого запуск приложения.

Собрать бинарники и контейнерный образ:

```bash
go build ./...
docker compose build
```

Ожидается успешное завершение обеих команд. Затем запустить только PostgreSQL:

```bash
docker compose up -d --wait postgres
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c '\dt'
```

На новом томе пользовательских таблиц ещё нет. Применить миграцию:

```bash
docker compose run --rm --no-deps migrate up
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c '\dt'
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c 'SELECT version FROM schema_migrations;'
```

Ожидается шесть таблиц: пять таблиц данных и `schema_migrations`.
В таблице версий должна находиться версия `1`.

Повторить применение:

```bash
docker compose run --rm --no-deps migrate up
```

Ожидается успех без изменения схемы и повторного добавления товаров.

**Сказать:**

> Миграция версионируется и допускает повторный запуск. Изменение схемы
> и запись версии выполняются атомарно. Теперь покажу обратную миграцию.

```bash
docker compose run --rm --no-deps migrate down
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c '\dt'
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c 'SELECT version FROM schema_migrations;'
```

Ожидается только пустая служебная таблица `schema_migrations`.
Таблицы данных удалены. Снова подготовить схему:

```bash
docker compose run --rm --no-deps migrate up
```

## 5. Запустить весь проект и открыть Swagger

```bash
docker compose up -d --wait
docker compose ps -a
curl -sS -i "$BASE_URL/health"
```

**Ожидается:** PostgreSQL, API, каталог и корзина — `healthy`; мигратор —
`Exited (0)`. `/health` возвращает HTTP 200 и `{"status":"ok"}`.

**Сказать:**

> Compose дожидается готовности PostgreSQL, применяет миграцию и запускает
> gRPC-сервисы, затем API. У долгоживущих процессов есть healthcheck.
> Мигратор — одноразовый процесс, поэтому его успешное состояние — код выхода 0.

Открыть в браузере `http://127.0.0.1:18080/swagger/index.html`
(если выбран другой порт, использовать его). Показать группы маршрутов,
модели запроса и ответа, HTTP-коды и кнопку Authorize.

**Сказать:**

> Swagger описывает обязательные маршруты заказов и добавленные маршруты
> авторизации, каталога и корзины. Дальше вызову API из терминала,
> чтобы были видны точные запросы и HTTP-коды.

## 6. Показать JWT и права — слайд 4

**Сказать:**

> Маршруты API защищены JWT. Учётные данные поступают из окружения.
> Токен подписан HS256 и действует один час. Scope read разрешает чтение,
> scope write — чтение и запись. Подпись, алгоритм, issuer и срок проверяются.

Вызвать защищённый маршрут без токена:

```bash
curl -sS -i "$BASE_URL/api/v1/orders"
```

**Ожидается:** HTTP 401, код `UNAUTHORIZED`.

Получить токены, сохранив ответы в закрытый временный каталог.
Эти команды не выводят пароль и токены на экран:

```bash
python3 -c 'import json,os; print(json.dumps({"username":os.environ["AUTH_USER"],"password":os.environ["AUTH_PASSWORD"],"scope":"write"}))' \
  | curl -fsS "$BASE_URL/auth/token" -H 'Content-Type: application/json' --data-binary @- > "$DEMO_DIR/write-token.json"

python3 -c 'import json,os; print(json.dumps({"username":os.environ["AUTH_USER"],"password":os.environ["AUTH_PASSWORD"],"scope":"read"}))' \
  | curl -fsS "$BASE_URL/auth/token" -H 'Content-Type: application/json' --data-binary @- > "$DEMO_DIR/read-token.json"

WRITE_TOKEN=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["access_token"])' "$DEMO_DIR/write-token.json")
READ_TOKEN=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["access_token"])' "$DEMO_DIR/read-token.json")
```

Показать чтение с `read` и запрет записи с тем же токеном:

```bash
curl -sS -i "$BASE_URL/api/v1/orders" -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i "$BASE_URL/api/v1/orders" \
  -H "Authorization: Bearer $READ_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":1,"price":500000}]}'
```

**Ожидается:** чтение — HTTP 200 и `[]`; создание — HTTP 403, код `FORBIDDEN`.

## 7. Создать заказ и показать расчёт стоимости

**Сказать:**

> Создам заказ из двух клавиатур по 500 000 копеек и одной мыши за 150 000.
> Ожидаемая сумма — 1 150 000 копеек. Стоимость вычисляет сервер.
> Новый заказ должен получить статус new и первую запись истории.

```bash
curl -sS -D "$DEMO_DIR/order.headers" -o "$DEMO_DIR/order.json" \
  "$BASE_URL/api/v1/orders" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":500000},{"name":"Mouse","quantity":1,"price":150000}]}'
cat "$DEMO_DIR/order.headers"
python3 -m json.tool "$DEMO_DIR/order.json"
ORDER_ID=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["id"])' "$DEMO_DIR/order.json")
```

**Ожидается:** HTTP 201; `Location: /api/v1/orders/<id>`;
`total_price: 1150000`, `status: "new"`, позиции и время создания.
Заголовок `X-Request-ID` связывает запрос с логами.
Идентификатор берётся из ответа, а не задаётся вручную.

## 8. Прочитать заказ, список и начальную историю

```bash
curl -sS -i "$BASE_URL/api/v1/orders/$ORDER_ID" \
  -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i "$BASE_URL/api/v1/orders" \
  -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i "$BASE_URL/api/v1/orders/$ORDER_ID/history" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** все ответы HTTP 200; в списке есть созданный заказ,
в истории пока одна запись `new`.

**Сказать:**

> Заказ читается отдельно и присутствует в общем списке. История содержит
> начальный статус со временем создания. Теперь проведу его через обработку
> до завершения.

## 9. Изменить статус и показать историю

```bash
curl -sS -i -X PATCH "$BASE_URL/api/v1/orders/$ORDER_ID/status" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"processing"}'
curl -sS -i -X PATCH "$BASE_URL/api/v1/orders/$ORDER_ID/status" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"completed"}'
curl -sS -i "$BASE_URL/api/v1/orders/$ORDER_ID/history" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** HTTP 200; история из трёх записей в порядке
`new → processing → completed`, у каждой есть `changed_at`.

**Сказать:**

> Каждый разрешённый переход сохраняет новую запись истории. Завершённый
> заказ находится в конечном статусе. Попытка изменить его должна дать конфликт
> и не добавить запись в историю.

## 10. Показать ошибочные сценарии

Запрещённый переход:

```bash
curl -sS -i -X PATCH "$BASE_URL/api/v1/orders/$ORDER_ID/status" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"cancelled"}'
curl -sS -i "$BASE_URL/api/v1/orders/$ORDER_ID/history" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** HTTP 409, `INVALID_STATUS_TRANSITION`; история по-прежнему
содержит три записи.

Пустые позиции и отсутствующий заказ:

```bash
curl -sS -i "$BASE_URL/api/v1/orders" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' -d '{"items":[]}'
curl -sS -i "$BASE_URL/api/v1/orders/9223372036854775807" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** HTTP 400 / `INVALID_ORDER`, затем HTTP 404 / `ORDER_NOT_FOUND`.

**Сказать:**

> Ошибки имеют единый JSON-формат с error и code. Невалидные данные дают 400,
> отсутствие заказа — 404, запрещённый переход — 409. Внутренние ошибки
> и паники обрабатываются безопасным ответом 500; это проверяется тестами.

## 11. Показать каталог и корзину через gRPC-шлюз

**Показать:** `docker compose ps`, при необходимости снова `proto/shop.proto`.

**Сказать:**

> Теперь покажу расширение. HTTP-шлюз обращается к отдельным сервисам через
> gRPC. Каталог предоставляет справочник товаров. Перед добавлением в корзину
> шлюз проверяет существование товара через Catalog. Владелец корзины берётся
> из JWT, пользователь не передаёт чужой идентификатор в запросе.

```bash
curl -sS -i "$BASE_URL/api/v1/catalog" \
  -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i "$BASE_URL/api/v1/cart" \
  -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i -X PUT "$BASE_URL/api/v1/cart/items" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' -d '{"product_id":1,"quantity":2}'
curl -sS -i "$BASE_URL/api/v1/cart" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** HTTP 200; каталог содержит Keyboard и Mouse,
корзина сначала `[]`, после добавления — `[{"product_id":1,"quantity":2}]`.

Изменить количество и очистить корзину:

```bash
curl -sS -i -X PUT "$BASE_URL/api/v1/cart/items" \
  -H "Authorization: Bearer $WRITE_TOKEN" \
  -H 'Content-Type: application/json' -d '{"product_id":1,"quantity":3}'
curl -sS -i "$BASE_URL/api/v1/cart" \
  -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i -X DELETE "$BASE_URL/api/v1/cart" \
  -H "Authorization: Bearer $WRITE_TOKEN"
curl -sS -i "$BASE_URL/api/v1/cart" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** количество заменилось на `3`; очистка вернула `{"status":"ok"}`;
последнее чтение — `[]`. Все ответы HTTP 200.

## 12. Показать фактическое хранение в PostgreSQL

**Сказать:**

> Покажу, что заказ, его позиции и история находятся в PostgreSQL.
> Это тот же заказ, который только что был создан через HTTP API.

```bash
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT id, total_price, status FROM orders WHERE id = $ORDER_ID;"
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT position, name, quantity, price FROM order_items WHERE order_id = $ORDER_ID ORDER BY position;"
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT status, changed_at FROM order_status_history WHERE order_id = $ORDER_ID ORDER BY id;"
```

**Ожидается:** заказ с суммой `1150000` и статусом `completed`, две позиции
и три записи истории. В этих командах используется числовой id из ответа API.

## 13. Показать сохранность после перезапуска

```bash
docker compose restart api
docker compose up -d --wait api
curl -sS -i "$BASE_URL/api/v1/orders/$ORDER_ID" \
  -H "Authorization: Bearer $READ_TOKEN"
curl -sS -i "$BASE_URL/api/v1/orders/$ORDER_ID/history" \
  -H "Authorization: Bearer $READ_TOKEN"
```

**Ожидается:** HTTP 200; тот же id, сумма и статус `completed`, та же история.

**Сказать:**

> После перезапуска API данные сохранились. Процесс приложения не является
> хранилищем: источником данных служит PostgreSQL с постоянным томом.

## 14. Показать тесты — слайд 6

**Сказать:**

> Проверки разделены на модульные, HTTP API и интеграционные. Модульные тесты
> проверяют бизнес-правила и JWT. Быстрые API-тесты проверяют обработчики через
> локальный HTTP-сервер. Интеграционные используют настоящую PostgreSQL.
> Отдельная blackbox-проверка обращается к уже запущенному Compose целиком.

Проверки без отдельной БД:

```bash
make check
go test ./internal/service -cover
```

**Ожидается:** форматирование, `go vet`, тесты с `-race` и сборка проходят;
покрытие операторов сервисного слоя — `100.0%` для текущей версии.

Для интеграционных тестов запустить отдельную БД. Контейнер с именем
`go-x5-defense-test` не должен уже существовать после прошлой репетиции:

```bash
docker run --name go-x5-defense-test -d \
  -e POSTGRES_PASSWORD -e POSTGRES_DB=orders_test \
  -p 127.0.0.1:15432:5432 postgres:17-alpine
docker exec go-x5-defense-test pg_isready -U postgres -d orders_test
```

Дождаться ответа `accepting connections`: если БД ещё запускается,
повторить последнюю команду. Затем:

```bash
TEST_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:15432/orders_test?sslmode=disable" make integration
API_BASE_URL="$BASE_URL" make api-test
```

**Ожидается:** оба набора тестов проходят. Интеграционные тесты пересоздают
только таблицы отдельной `orders_test`. Blackbox-тест создаёт дополнительный
заказ и очищает корзину демонстрационного пользователя; ранее показанный
заказ остаётся доступен.

**Сказать:**

> В интеграционных тестах проверяются миграции, откат создания и изменения
> статуса при ошибке, конкурирующие обновления, отмена и таймаут БД.
> Blackbox проверяет цепочку HTTP, JWT, gRPC и PostgreSQL на работающих сервисах.

На слайде можно указать наличие конфигурации GitHub Actions. Успешный удалённый
CI показывайте только если он действительно запущен и прошёл в сдаваемой ветке.

## 15. Объяснить контекст и продемонстрировать остановку — слайд 5

**Показать:** в `cmd/api/main.go` — `signal.NotifyContext` и `server.Shutdown`;
в SQL-репозитории — `context.WithTimeout` и передачу контекста в pgx;
в `internal/remote/run.go` — `GracefulStop` и ограничение ожидания.

**Сказать:**

> Контекст HTTP-запроса передаётся через сервис до PostgreSQL, а при обращении
> к каталогу и корзине — через gRPC до их SQL-запросов. Дополнительно задан
> таймаут БД три секунды.
>
> При SIGINT или SIGTERM приложение прекращает принимать новые запросы
> и даёт активным до пяти секунд на завершение. Затем освобождает соединения
> и записывает результат остановки в лог. Для gRPC используется GracefulStop
> с принудительной остановкой при превышении лимита.

Остановить процессы приложения, оставив БД:

```bash
docker compose stop api catalog cart
docker compose logs --tail=15 api catalog cart
docker compose ps -a
```

**Ожидается:** в логах API — `HTTP shutdown complete`, у каталога и корзины —
`gRPC shutdown complete`; процессы приложения завершены с кодом `0`.
`docker compose stop` отправляет SIGTERM.

Этот показ подтверждает обычную корректную остановку. Он сам по себе
не демонстрирует ожидание занятого обработчика. Проверка с активной задержанной
записью отдельно выполнена при подготовке и описана в [REPORT.md](REPORT.md).
Во время выступления не нужно добавлять временные триггеры в БД.

## 16. Завершить выступление

**Показать:** слайд 7 со ссылкой на репозиторий.

**Сказать:**

> Я показал сборку и запуск с чистой базой, применение и откат миграции,
> REST-сценарии заказов, историю, обработку ошибок, JWT, отдельные каталог
> и корзину через gRPC. Проверки проходят, данные переживают перезапуск,
> процессы корректно завершаются. Инструкция запуска, исходники,
> спецификация API и тесты находятся в репозитории.

На этом подготовленный сценарий закончен.

## 17. Убрать демонстрационное окружение после защиты

Эти команды выполняются после окончания показа. Они удаляют только специально
созданные для него контейнеры, том и временные ответы с токенами:

```bash
docker rm -f go-x5-defense-test
docker compose -p go-x5-defense down -v
rm -f "$DEMO_DIR/write-token.json" "$DEMO_DIR/read-token.json" "$DEMO_DIR/order.json" "$DEMO_DIR/order.headers"
rmdir "$DEMO_DIR"
unset WRITE_TOKEN READ_TOKEN AUTH_PASSWORD POSTGRES_PASSWORD JWT_SECRET
```

## Карта показа

| Этап | Что должно быть видно |
|---|---|
| Задача и архитектура | Слайды 1–2, дерево проекта, proto |
| Схема и транзакции | Слайд 3, SQL миграции и репозитория |
| Сборка, миграции и запуск | Слайд 7, терминал, пустая БД → up → down → up, healthchecks |
| Контракт и доступ | Слайд 4, Swagger, HTTP 401/403 |
| Заказ | 201, сумма 1150000, чтение/список, new → processing → completed |
| История и ошибки | Три записи истории, 409 без новой записи, 400 и 404 |
| Расширения | Отдельные процессы, каталог, добавление/изменение/очистка корзины |
| Постоянное хранение | SQL-строки и чтение после restart |
| Проверки | Слайд 6, make check, покрытие, integration, blackbox |
| Контекст и остановка | Слайд 5, код, SIGTERM, логи завершения |
| Завершение | Слайд 7, ссылка на репозиторий |

Это полный сценарий, а не установленный преподавателем хронометраж.
Точная длительность защиты в предоставленных материалах не указана.
