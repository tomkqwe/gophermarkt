# Gophermart

Накопительная система лояльности «Гофермарт» для выпускного проекта курса Go-разработчик.

## Возможности

- регистрация и аутентификация пользователей;
- загрузка номеров заказов с проверкой по алгоритму Луна;
- хранение заказов пользователя и статусов обработки;
- фоновый опрос внешней системы начислений;
- учет баланса, списаний и истории списаний;
- PostgreSQL-хранилище;
- gzip-сжатие HTTP-запросов и ответов.

## Конфигурация

Сервис читает настройки из флагов и переменных окружения. Переменные окружения имеют приоритет над флагами.

| Назначение | Флаг | Переменная окружения |
| --- | --- | --- |
| Адрес запуска HTTP-сервера | `-a` | `RUN_ADDRESS` |
| PostgreSQL DSN | `-d` | `DATABASE_URI` |
| Адрес accrual-сервиса | `-r` | `ACCRUAL_SYSTEM_ADDRESS` |

`DATABASE_URI` обязателен. Если `ACCRUAL_SYSTEM_ADDRESS` пустой, сервис запускается без фонового опроса начислений.

## Запуск

```bash
go run ./cmd/gophermart \
  -a localhost:8080 \
  -d postgres://user:password@localhost:5432/gophermart?sslmode=disable \
  -r http://localhost:8081
```

Схема базы применяется автоматически при старте приложения.

## API

Сервис предоставляет ручки:

- `POST /api/user/register`
- `POST /api/user/login`
- `POST /api/user/orders`
- `GET /api/user/orders`
- `GET /api/user/balance`
- `POST /api/user/balance/withdraw`
- `GET /api/user/withdrawals`

Подробная спецификация находится в [SPECIFICATION.md](SPECIFICATION.md).

## Проверки

```bash
go test ./...
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
golangci-lint run
```

Интеграционные тесты запускаются только при явно заданной тестовой PostgreSQL DSN:

```bash
GOPHERMART_INTEGRATION_DATABASE_URI=postgres://user:password@localhost:5432/gophermart_test?sslmode=disable \
  go test ./internal/integration
```

Тесты создают временную схему в указанной базе и удаляют ее после выполнения.
