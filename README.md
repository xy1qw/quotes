# Currency Quote Service

Асинхронный сервис для получения курсов валют.

## Возможности

- Асинхронное обновление курсов валют (POST → poll GET)
- Получение последнего курса по валютной паре
- Retry механизм для неудачных запросов
- OpenAPI спецификация и Swagger UI

## Быстрый старт

```bash
# Установка зависимостей
make prepare

# Запуск (Docker Compose)
make run
```

Сервис доступен на http://localhost:8080

- Swagger UI: http://localhost:8080/docs/
- OpenAPI spec: [api/currency_quote.yaml](api/currency_quote.yaml)

## API

### Создать запрос на обновление курса

```bash
curl -X POST http://localhost:8080/api/quote-updates \
  -H "Content-Type: application/json" \
  -d '{"base": "EUR", "quote": "USD"}'
```

### Получить статус обновления

```bash
curl http://localhost:8080/api/quote-updates/{updateId}
```

### Получить последний курс

```bash
curl http://localhost:8080/api/quotes/EUR/USD
```

## Конфигурация

| Переменная | По умолчанию | Описание |
|------------|--------------|----------|
| `HTTP_PORT` | `8080` | Порт HTTP сервера |
| `POSTGRES_HOST` | — | Хост PostgreSQL (обязательно) |
| `POSTGRES_PORT` | — | Порт PostgreSQL (обязательно) |
| `POSTGRES_DB` | — | Имя базы данных (обязательно) |
| `POSTGRES_USER` | — | Пользователь (обязательно) |
| `POSTGRES_PASSWORD` | — | Пароль (обязательно) |
| `EXCHANGE_BASE_URL` | — | URL внешнего API (обязательно) |
| `EXCHANGE_TIMEOUT` | `10s` | Таймаут запросов к API |
| `WORKER_COUNT` | `5` | Количество воркеров |
| `WORKER_INTERVAL` | `5s` | Интервал опроса очереди |
| `WORKER_BATCH_SIZE` | `100` | Размер батча |
| `WORKER_MAX_RETRIES` | `3` | Макс. количество ретраев |
| `LOG_FORMAT` | `text` | Формат логов (`text`/`json`) |
| `LOG_LEVEL` | `info` | Уровень логов |

## Makefile

```bash
make prepare   # Установка зависимостей
make run       # Запуск через Docker Compose
make gen       # Генерация кода (OpenAPI, SQLC)
make test      # Запуск тестов
make lint      # Линтер
make migrate name=my_migration  # Создать новый файл миграции
```

## Как это работает

1. Клиент отправляет `POST /api/quote-updates` с валютной парой (EUR/USD)
2. Сервис создаёт задачу в БД со статусом `pending`, будит воркеры и возвращает `update_id`
3. Воркер забирает задачи батчами, меняют статус на `in_progress`
4. Воркер запрашивает курс у внешнего API и сохраняет результат
5. При успехе — статус `done`, при ошибке — retry (до `$(WORKER_MAX_RETRIES)` раз), затем `failed`
6. Клиент опрашивает `GET /api/quote-updates/{id}` пока статус не станет `done`/`failed`

Воркеры просыпаются сразу при создании задачи (wake) и дополнительно опрашивают очередь по таймеру `$(WORKER_INTERVAL)`.
