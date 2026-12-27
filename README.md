# FX Quote Service
Test Assignment

## Запуск

```bash
docker compose up --build
```

## Примеры запросов

```bash
# Запросить обновление котировки (в ответе update_id)
curl -X POST localhost:8080/quotes/updates \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: req-1' \
  -d '{"pair":"EUR/MXN"}'
 
# Получить котировку по идентификатору
curl localhost:8080/quotes/updates/<update_id>
 
# Получить последнюю котировку
curl 'localhost:8080/quotes/latest?pair=EUR/MXN'
```

## Тесты
# Все запускаются и проходят через github actions, в том числе и скрипт test_api.shп
```bash
go test ./...


# или ручное тестирование через баш скрипт, в нем я подробно все описал по ожидаемому и фактическому.
bash test_api.shп
```

## Возможности

- Обновление выполняется фоновым воркером, HTTP-обработчик не обращается к внешнему API.
- Поддерживаемые валюты: `USD`, `EUR`, `MXN`, `CNY`, `BYN`. Список задаётся переменной `SUPPORTED_CURRENCIES`.
- Идемпотентность по необязательному заголовку `Idempotency-Key`: повтор возвращает тот же `update_id`, тот же ключ с другой парой вернет 422.
- Неудачные запросы курсов повторяются (по умолчанию всего 3 попытки, с возрастающим интервалом), после чего обновление получает статус `failed`.
- Зависшие задачи возвращаются в работу.
- Логи пишутся в stdout в формате JSON.

## API

| Метод | Путь | Назначение | Успешный код |
|---|---|---|---|
| `POST` | `/quotes/updates` | Запросить обновление | 202 |
| `GET` | `/quotes/updates/{id}` | Котировка по идентификатору | 200 |
| `GET` | `/quotes/latest?pair=EUR/MXN` | Последняя котировка | 200 |
| `GET` | `/healthz` | Сервис запущен | 200 |
| `GET` | `/readyz` | Доступна база данных | 200 |

Статусы обновления: `pending`, `processing`, `done`, `failed`. Цена передаётся строкой и показывает, сколько единиц второй валюты стоит одна единица первой.

## Архитектура

```mermaid
flowchart LR
    User([User]) -->|HTTP| API
    subgraph Service[FX Quote Service]
        API[HTTP API]
        Worker[Background Worker]
    end
    API <-->|SQL| DB[(PostgreSQL)]
    Worker <-->|SQL| DB
    Worker -->|HTTP| Rates[Exchange Rate API]
```

1. API создаёт запись со статусом `pending`, будит воркер и возвращает `update_id`.
2. Воркер берёт задачи пачкой, получает курсы и сохраняет результат.
3. Клиент читает котировку по `update_id` или по валютной паре.
