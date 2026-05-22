# Pricing Engine — план реализации

## Стек

| Слой | Технология |
|---|---|
| Backend | Go, Gin |
| DB | PostgreSQL + pgx/v5 |
| Cache | Redis |
| Auth | JWT (самописный) |
| Internal API | gRPC |
| ML сервис | Python, FastAPI |
| Frontend | Next.js + TypeScript + Tailwind + shadcn/ui |
| Инфра | Docker Compose |

---

## Уже готово

- **Domain layer** — `Rule`, `PriceList`, `PriceListItem`, `EvaluationContext`, `EvaluationResult`
- **Repository layer** — Postgres (rules, price lists)
- **Cache layer** — Redis
- **Engine** — condition tree eval, actions (discount_percent/abs, fixed_price, multiplier), stackable rules, price clamp
- **DB миграции** — таблицы `price_lists`, `price_list_items`, `rules`, `rules_audit`

---

## Этап 1 — Service + HTTP REST API (Gin)

**Цель:** рабочий API поверх уже готового engine и repository.

---

### Шаг 1.0 — Исправить баги в существующем коде

Прежде чем добавлять новое — починить то, что сломано:

| Файл | Проблема | Исправление |
|---|---|---|
| `repository/pricelist.go:12` | Опечатка `etItemBySKU` | → `GetItemBySKU` |
| `engine/evaluator.go:20` | Метод называется `Evaluator` (не `Evaluate`) | → `Evaluate` |
| `migrations/000001_init.up.sql:8` | Отсутствует запятая после `currency CHAR(3) NOT NULL` | Добавить `,` |
| `migrations/000001_init.up.sql:23` | `active BOOLEAN NOT NULL TRUE` — невалидный SQL | → `active BOOLEAN NOT NULL DEFAULT TRUE` |
| `migrations/000001_init.up.sql:44` | `CREATE price_list_items` — нет `TABLE` | → `CREATE TABLE price_list_items` |

---

### Шаг 1.1 — Расширить domain

**Файл:** `internal/domain/pricelist.go`

Добавить отсутствующие input-типы:

```go
type CreatePriceListItemInput struct {
    SKU       string           `json:"sku"        validate:"required"`
    BasePrice decimal.Decimal  `json:"base_price" validate:"required"`
    MinPrice  *decimal.Decimal `json:"min_price"`
    MaxPrice  *decimal.Decimal `json:"max_price"`
}

type UpdatePriceListInput struct {
    Name      *string    `json:"name"`
    Currency  *string    `json:"currency" validate:"omitempty,len=3"`
    ValidFrom *time.Time `json:"valid_from"`
    ValidTo   *time.Time `json:"valid_to"`
}
```

---

### Шаг 1.2 — Расширить интерфейсы репозитория

**Файл:** `internal/repository/pricelist.go`

```go
type PriceListRepository interface {
    GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error)
    List(ctx context.Context, clientID *uuid.UUID) ([]*domain.PriceList, error)
    Create(ctx context.Context, in domain.CreatePriceListInput) (*domain.PriceList, error)
    Update(ctx context.Context, id uuid.UUID, in domain.UpdatePriceListInput) (*domain.PriceList, error)
    Delete(ctx context.Context, id uuid.UUID) error

    GetItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error)
    ListItems(ctx context.Context, priceListID uuid.UUID) ([]*domain.PriceListItem, error)
    CreateItem(ctx context.Context, priceListID uuid.UUID, in domain.CreatePriceListItemInput) (*domain.PriceListItem, error)
    DeleteItem(ctx context.Context, itemID uuid.UUID) error
}
```

**Файл:** `internal/repository/postgres/pricelist.go` — реализовать 5 новых методов:
- `List` — `SELECT ... WHERE ($1::uuid IS NULL OR client_id = $1)`
- `Update` — `UPDATE price_lists SET ... RETURNING ...`
- `Delete` — `DELETE FROM price_lists WHERE id = $1`
- `ListItems` — `SELECT ... FROM price_list_items WHERE price_list_id = $1`
- `CreateItem` — `INSERT INTO price_list_items ... RETURNING ...`
- `DeleteItem` — `DELETE FROM price_list_items WHERE id = $1`

---

### Шаг 1.3 — Config

**Файл:** `internal/config/config.go`

```go
type Config struct {
    HTTP struct {
        Port    int           `env:"HTTP_PORT"    env-default:"8080"`
        Timeout time.Duration `env:"HTTP_TIMEOUT" env-default:"30s"`
    }
    Postgres struct {
        DSN             string        `env:"POSTGRES_DSN"              env-required:"true"`
        MaxConns        int32         `env:"POSTGRES_MAX_CONNS"        env-default:"20"`
        ConnectTimeout  time.Duration `env:"POSTGRES_CONNECT_TIMEOUT"  env-default:"5s"`
    }
    Redis struct {
        Addr     string `env:"REDIS_ADDR"     env-default:"localhost:6379"`
        Password string `env:"REDIS_PASSWORD"`
        DB       int    `env:"REDIS_DB"       env-default:"0"`
    }
    JWT struct {
        Secret     string        `env:"JWT_SECRET"      env-required:"true"`
        AccessTTL  time.Duration `env:"JWT_ACCESS_TTL"  env-default:"15m"`
        RefreshTTL time.Duration `env:"JWT_REFRESH_TTL" env-default:"168h"`
    }
    Evaluation struct {
        CacheTTL time.Duration `env:"EVAL_CACHE_TTL" env-default:"5m"`
    }
}
```

Загрузка через `github.com/ilyakaznacheev/cleanenv`.

---

### Шаг 1.4 — Service слой

#### `internal/service/pricelist.go`

```go
type PriceListService struct {
    repo  repository.PriceListRepository
    cache cache.Cache
}
```

Методы:
- `Create(ctx, CreatePriceListInput) (*PriceList, error)`
- `GetByID(ctx, id) (*PriceList, error)` — без кеша (редкий вызов)
- `List(ctx, clientID *uuid.UUID) ([]*PriceList, error)`
- `Update(ctx, id, UpdatePriceListInput) (*PriceList, error)` — инвалидирует кеш `eval:priceListID:*`
- `Delete(ctx, id) error` — инвалидирует кеш
- `ListItems(ctx, priceListID) ([]*PriceListItem, error)`
- `CreateItem(ctx, priceListID, CreatePriceListItemInput) (*PriceListItem, error)` — инвалидирует кеш по SKU
- `DeleteItem(ctx, itemID) error` — инвалидирует кеш

#### `internal/service/rule.go`

```go
type RuleService struct {
    repo  repository.RuleRepository
    cache cache.Cache
}
```

Методы:
- `Create(ctx, CreateRuleInput) (*Rule, error)` — инвалидирует кеш прайс-листа
- `GetByID(ctx, id) (*Rule, error)`
- `List(ctx, RuleFilter) ([]*Rule, error)`
- `Update(ctx, id, UpdateRuleInput) (*Rule, error)` — audit пишет уже `postgres.RuleRepo.Update`; инвалидирует кеш
- `Delete(ctx, id) error` — soft delete (repo ставит `active=false`); инвалидирует кеш

#### `internal/service/evaluation.go`

```go
type EvaluationService struct {
    priceLists repository.PriceListRepository
    evaluator  *engine.Evaluator
    cache      cache.Cache
    cacheTTL   time.Duration
}
```

Логика `Evaluate(ctx, EvaluationContext) (*EvaluationResult, error)`:
1. Построить ключ: `eval:{priceListID}:{SKU}:{sha256(client+order attrs)[:8]}`
2. `cache.Get(key)` → если hit, десериализовать, вернуть с `CacheHit: true`
3. `priceLists.GetItemBySKU(priceListID, sku)` → если `ErrNotFound`, вернуть 404
4. `evaluator.Evaluate(ctx, item, &evalCtx)` → получить `EvaluationResult`
5. Сериализовать и `cache.Set(key, val, cacheTTL)`
6. Вернуть результат с `CacheHit: false`

---

### Шаг 1.5 — HTTP слой (Gin)

#### Структура файлов

```
internal/transport/http/
├── router.go          — Gin engine, группировка роутов, подключение middleware
├── middleware/
│   ├── logger.go      — zap structured logging (метод, путь, статус, latency)
│   ├── recovery.go    — panic → 500 + лог
│   └── cors.go        — CORS headers
└── handler/
    ├── pricelist.go   — handlers для /price-lists
    ├── rule.go        — handlers для /price-lists/:id/rules
    └── evaluate.go    — handler для /evaluate
```

#### `router.go`

```go
func New(
    plSvc *service.PriceListService,
    ruleSvc *service.RuleService,
    evalSvc *service.EvaluationService,
) *gin.Engine {
    r := gin.New()
    r.Use(middleware.Logger(), middleware.Recovery(), middleware.CORS())

    v1 := r.Group("/api/v1")
    {
        v1.POST("/evaluate", handler.NewEvaluateHandler(evalSvc).Handle)

        pl := v1.Group("/price-lists")
        {
            h := handler.NewPriceListHandler(plSvc)
            pl.GET("",        h.List)
            pl.POST("",       h.Create)
            pl.GET("/:id",    h.GetByID)
            pl.PUT("/:id",    h.Update)
            pl.DELETE("/:id", h.Delete)

            pl.GET("/:id/items",  h.ListItems)
            pl.POST("/:id/items", h.CreateItem)

            rh := handler.NewRuleHandler(ruleSvc)
            pl.GET("/:id/rules",             rh.List)
            pl.POST("/:id/rules",            rh.Create)
            pl.GET("/:id/rules/:ruleId",     rh.GetByID)
            pl.PUT("/:id/rules/:ruleId",     rh.Update)
            pl.DELETE("/:id/rules/:ruleId",  rh.Delete)
        }
    }
    return r
}
```

#### Паттерн handler

Каждый handler — структура с сервисом. Общий хелпер для ответов:

```go
func respond(c *gin.Context, status int, data any) {
    c.JSON(status, gin.H{"data": data})
}

func respondErr(c *gin.Context, status int, err error) {
    c.AbortWithStatusJSON(status, gin.H{"error": err.Error()})
}
```

Маппинг ошибок в статусы: `domain.ErrNotFound` → 404, ошибки валидации → 422, остальное → 500.

#### Валидация

`github.com/go-playground/validator/v10` — один инстанс на приложение, переиспользуется во всех handlers.

---

### Шаг 1.6 — Entrypoint

**Файл:** `cmd/api/main.go`

```
main()
  ├── config.Load()                        — cleanenv из env-переменных
  ├── pgxpool.New(cfg.Postgres.DSN)        — пул коннектов к Postgres
  ├── redis.New(addr, password, db)        — Redis клиент
  │
  ├── postgres.NewPriceListRepo(pool)
  ├── postgres.NewRuleRepo(pool)
  ├── engine.NewEvaluator(ruleRepo)
  │
  ├── service.NewPriceListService(plRepo, cache)
  ├── service.NewRuleService(ruleRepo, cache)
  ├── service.NewEvaluationService(plRepo, evaluator, cache, cfg.Evaluation.CacheTTL)
  │
  ├── router.New(plSvc, ruleSvc, evalSvc)
  └── http.Server{Addr, Handler, Timeouts}.ListenAndServe()
```

Graceful shutdown: `signal.NotifyContext(SIGTERM, SIGINT)` → `server.Shutdown(ctx)` с таймаутом 10s.

---

### Шаг 1.7 — Зависимости (go get)

```bash
go get github.com/gin-gonic/gin
go get github.com/ilyakaznacheev/cleanenv
go get github.com/go-playground/validator/v10
go get go.uber.org/zap
```

---

### Итоговая структура после Этапа 1

```
backend/
├── cmd/api/main.go
├── internal/
│   ├── config/config.go
│   ├── domain/          (+ новые input-типы)
│   ├── repository/      (+ расширенные интерфейсы)
│   │   └── postgres/    (+ новые методы)
│   ├── cache/
│   │   └── redis/
│   ├── engine/          (метод переименован в Evaluate)
│   ├── service/
│   │   ├── pricelist.go
│   │   ├── rule.go
│   │   └── evaluation.go
│   └── transport/http/
│       ├── router.go
│       ├── middleware/
│       └── handler/
└── migrations/          (SQL баги исправлены)
```

---

## Этап 2 — JWT Auth

- `User` модель: `id`, `email`, `password_hash`, `role`
- Миграция: таблица `users`
- Endpoints:
  ```
  POST /api/v1/auth/register
  POST /api/v1/auth/login
  POST /api/v1/auth/refresh
  ```
- JWT middleware применяется ко всем роутам кроме `/auth/*`

---

## Этап 3 — gRPC (internal)

**Цель:** другие Go-сервисы обращаются к engine напрямую без HTTP overhead.

- `api/proto/pricing.proto` — определение сервиса
  ```protobuf
  service PricingService {
    rpc EvaluatePrice(EvalRequest) returns (EvalResponse);
  }
  ```
- gRPC сервер запускается параллельно с Gin (отдельный порт)
- Переиспользует тот же `EvaluationService`

---

## Этап 4 — ML микросервис (Python)

**Цель:** demand forecasting — предсказание спроса на SKU, используется при ценообразовании.

### Технологии

- FastAPI, scikit-learn / statsforecast (Prophet / ARIMA)
- Хранение моделей: локально или S3

### Endpoints

```
POST /forecast   — вход: SKU + client attrs + горизонт (days)
                   выход: predicted_demand (float), confidence_interval
POST /train      — переобучение модели на новых данных
GET  /health
```

### Интеграция с Go

- `EvaluationService` вызывает ML сервис (HTTP) при `/evaluate`
- Результат `DemandForecast` добавляется в `EvaluationResult`
- Если ML недоступен — graceful degradation (оценка без forecast)

### Features модели

- SKU, client.segment, client.tenure_months, client.annual_volume
- Сезонность (день недели, месяц)
- История продаж (передаётся в запросе или тянется из БД)

---

## Этап 5 — Frontend (Next.js)

**Стек:** Next.js 14 App Router, TypeScript, Tailwind CSS, shadcn/ui, React Query

### Страницы

| Путь | Описание |
|---|---|
| `/login` | Форма входа, JWT в httpOnly cookie |
| `/dashboard` | Обзор: кол-во price lists, последние evaluations |
| `/price-lists` | Таблица price lists, создание/удаление |
| `/price-lists/[id]` | Детали: items + rules |
| `/price-lists/[id]/rules/builder` | Визуальный builder condition tree |
| `/playground` | Ввод SKU + client/order attrs → результат evaluation + applied rules |
| `/analytics/[sku]` | График demand forecast по SKU |

### Ключевые компоненты

- **ConditionTreeBuilder** — drag-and-drop редактор условий (AND/OR/NOT + листы)
- **EvaluationResult** — breakdown: base price → applied rules → final price
- **DemandChart** — recharts/chart.js график прогноза спроса

---

## Этап 6 — Инфраструктура

```yaml
# docker-compose.yml сервисы:
# - postgres
# - redis
# - backend (Go, Gin)
# - ml-service (Python, FastAPI)
# - frontend (Next.js)
```

- `.env.example` — все переменные окружения с описанием
- `Makefile`:
  ```
  make dev        — поднять всё через docker-compose
  make migrate    — применить миграции
  make test       — запустить тесты backend
  make proto      — сгенерировать gRPC код из .proto
  make seed       — залить тестовые данные
  ```

---

## Порядок реализации

```
[1] Service + Gin REST API
        ↓
[2] JWT Auth
        ↓
[3] gRPC         [4] ML сервис
        ↓               ↓
           [5] Frontend
                ↓
           [6] Инфра
```

Этапы 3 и 4 можно делать параллельно после завершения этапа 2.
