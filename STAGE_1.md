# Этап 1 — Service + HTTP REST API (Gin)

## Порядок реализации

```
1.0  Баги в существующем коде
1.1  domain — новые input-типы
1.2  repository — расширить интерфейс + реализацию
1.3  config
1.4  service (pricelist, rule, evaluation)
1.5  transport/http (middleware, handlers, router)
1.6  cmd/api/main.go
1.7  go get зависимости
```

---

## 1.0 — Баги в существующем коде

### `internal/repository/pricelist.go`

Опечатка в интерфейсе: `etItemBySKU` → `GetItemBySKU`

```go
// было
etItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error)

// стало
GetItemBySKU(ctx context.Context, priceListID uuid.UUID, sku string) (*domain.PriceListItem, error)
```

### `internal/engine/evaluator.go`

Метод `Evaluator` → `Evaluate`

```go
// было
func (e *Evaluator) Evaluator(ctx context.Context, ...) (*domain.EvaluationResult, error) {

// стало
func (e *Evaluator) Evaluate(ctx context.Context, ...) (*domain.EvaluationResult, error) {
```

### `migrations/000001_init.up.sql`

Три SQL-ошибки:

```sql
-- 1. Отсутствует запятая после currency
currency CHAR(3) NOT NULL,   -- добавить запятую

-- 2. Невалидный синтаксис DEFAULT
active BOOLEAN NOT NULL DEFAULT TRUE   -- было: NOT NULL TRUE

-- 3. Отсутствует TABLE
CREATE TABLE price_list_items (   -- было: CREATE price_list_items
```

---

## 1.1 — Domain: новые input-типы

**Файл:** `internal/domain/pricelist.go` — добавить в конец файла:

```go
type CreatePriceListItemInput struct {
	SKU       string           `json:"sku"        validate:"required,min=1,max=100"`
	BasePrice decimal.Decimal  `json:"base_price" validate:"required"`
	MinPrice  *decimal.Decimal `json:"min_price"`
	MaxPrice  *decimal.Decimal `json:"max_price"`
}

type UpdatePriceListInput struct {
	Name      *string    `json:"name"      validate:"omitempty,min=1,max=255"`
	Currency  *string    `json:"currency"  validate:"omitempty,len=3"`
	ValidFrom *time.Time `json:"valid_from"`
	ValidTo   *time.Time `json:"valid_to"`
}
```

---

## 1.2 — Repository: расширить интерфейс и реализацию

### `internal/repository/pricelist.go`

Полный файл:

```go
package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
)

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

### `internal/repository/postgres/pricelist.go`

Добавить 5 новых методов к уже существующим `GetByID`, `GetItemBySKU`, `Create`:

```go
func (r *PriceListRepo) List(ctx context.Context, clientID *uuid.UUID) ([]*domain.PriceList, error) {
	const q = `
		SELECT id, client_id, name, currency, valid_from, valid_to, created_at, updated_at
		FROM price_lists
		WHERE ($1::uuid IS NULL OR client_id = $1)
		ORDER BY created_at DESC`

	rows, err := r.db.Query(ctx, q, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.PriceList
	for rows.Next() {
		pl, err := scanPriceList(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pl)
	}
	return out, rows.Err()
}

func (r *PriceListRepo) Update(ctx context.Context, id uuid.UUID, in domain.UpdatePriceListInput) (*domain.PriceList, error) {
	const q = `
		UPDATE price_lists
		SET
			name      = COALESCE($2, name),
			currency  = COALESCE($3, currency),
			valid_from = COALESCE($4, valid_from),
			valid_to   = COALESCE($5, valid_to),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, client_id, name, currency, valid_from, valid_to, created_at, updated_at`

	row := r.db.QueryRow(ctx, q, id, in.Name, in.Currency, in.ValidFrom, in.ValidTo)
	return scanPriceList(row)
}

func (r *PriceListRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM price_lists WHERE id = $1`, id)
	return err
}

func (r *PriceListRepo) ListItems(ctx context.Context, priceListID uuid.UUID) ([]*domain.PriceListItem, error) {
	const q = `
		SELECT id, price_list_id, sku, base_price, min_price, max_price
		FROM price_list_items
		WHERE price_list_id = $1
		ORDER BY sku`

	rows, err := r.db.Query(ctx, q, priceListID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.PriceListItem
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *PriceListRepo) CreateItem(ctx context.Context, priceListID uuid.UUID, in domain.CreatePriceListItemInput) (*domain.PriceListItem, error) {
	const q = `
		INSERT INTO price_list_items (price_list_id, sku, base_price, min_price, max_price)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, price_list_id, sku, base_price, min_price, max_price`

	row := r.db.QueryRow(ctx, q, priceListID, in.SKU, in.BasePrice, in.MinPrice, in.MaxPrice)
	return scanItem(row)
}

func (r *PriceListRepo) DeleteItem(ctx context.Context, itemID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM price_list_items WHERE id = $1`, itemID)
	return err
}

// scanItem — вынести из GetItemBySKU в отдельную функцию, чтобы переиспользовать в ListItems/CreateItem
func scanItem(row interface{ Scan(...any) error }) (*domain.PriceListItem, error) {
	var item domain.PriceListItem
	var minP, maxP *string

	err := row.Scan(&item.ID, &item.PriceListID, &item.SKU, &item.BasePrice, &minP, &maxP)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if minP != nil {
		d, _ := decimal.NewFromString(*minP)
		item.MinPrice = &d
	}
	if maxP != nil {
		d, _ := decimal.NewFromString(*maxP)
		item.MaxPrice = &d
	}
	return &item, nil
}
```

> Также обновить `GetItemBySKU`, чтобы использовал `scanItem` вместо inline-сканирования.

---

## 1.3 — Config

### `internal/config/config.go`

```go
package config

import (
	"time"

	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	HTTP struct {
		Port            int           `env:"HTTP_PORT"         env-default:"8080"`
		ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" env-default:"10s"`
		WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" env-default:"30s"`
		ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" env-default:"10s"`
	}

	Postgres struct {
		DSN      string `env:"POSTGRES_DSN" env-required:"true"`
		MaxConns int32  `env:"POSTGRES_MAX_CONNS" env-default:"20"`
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

func Load() (*Config, error) {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
```

### `.env.example`

```env
HTTP_PORT=8080
HTTP_READ_TIMEOUT=10s
HTTP_WRITE_TIMEOUT=30s
HTTP_SHUTDOWN_TIMEOUT=10s

POSTGRES_DSN=postgres://user:password@localhost:5432/pricing?sslmode=disable
POSTGRES_MAX_CONNS=20

REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0

JWT_SECRET=change-me-in-production
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=168h

EVAL_CACHE_TTL=5m
```

---

## 1.4 — Service слой

### `internal/service/pricelist.go`

```go
package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type PriceListService struct {
	repo  repository.PriceListRepository
	cache cache.Cache
}

func NewPriceListService(repo repository.PriceListRepository, cache cache.Cache) *PriceListService {
	return &PriceListService{repo: repo, cache: cache}
}

func (s *PriceListService) Create(ctx context.Context, in domain.CreatePriceListInput) (*domain.PriceList, error) {
	return s.repo.Create(ctx, in)
}

func (s *PriceListService) GetByID(ctx context.Context, id uuid.UUID) (*domain.PriceList, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *PriceListService) List(ctx context.Context, clientID *uuid.UUID) ([]*domain.PriceList, error) {
	return s.repo.List(ctx, clientID)
}

func (s *PriceListService) Update(ctx context.Context, id uuid.UUID, in domain.UpdatePriceListInput) (*domain.PriceList, error) {
	pl, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(id))
	return pl, nil
}

func (s *PriceListService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(id))
	return nil
}

func (s *PriceListService) ListItems(ctx context.Context, priceListID uuid.UUID) ([]*domain.PriceListItem, error) {
	return s.repo.ListItems(ctx, priceListID)
}

func (s *PriceListService) CreateItem(ctx context.Context, priceListID uuid.UUID, in domain.CreatePriceListItemInput) (*domain.PriceListItem, error) {
	item, err := s.repo.CreateItem(ctx, priceListID, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.Del(ctx, evalCacheKey(priceListID, item.SKU))
	return item, nil
}

func (s *PriceListService) DeleteItem(ctx context.Context, itemID uuid.UUID) error {
	return s.repo.DeleteItem(ctx, itemID)
}

func evalCachePrefix(priceListID uuid.UUID) string {
	return fmt.Sprintf("eval:%s:", priceListID)
}

func evalCacheKey(priceListID uuid.UUID, sku string) string {
	return fmt.Sprintf("eval:%s:%s", priceListID, sku)
}
```

### `internal/service/rule.go`

```go
package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type RuleService struct {
	repo  repository.RuleRepository
	cache cache.Cache
}

func NewRuleService(repo repository.RuleRepository, cache cache.Cache) *RuleService {
	return &RuleService{repo: repo, cache: cache}
}

func (s *RuleService) Create(ctx context.Context, in domain.CreateRuleInput) (*domain.Rule, error) {
	rule, err := s.repo.Create(ctx, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(in.PriceListID))
	return rule, nil
}

func (s *RuleService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Rule, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *RuleService) List(ctx context.Context, filter domain.RuleFilter) ([]*domain.Rule, error) {
	return s.repo.List(ctx, filter)
}

func (s *RuleService) Update(ctx context.Context, id uuid.UUID, in domain.UpdateRuleInput) (*domain.Rule, error) {
	// audit пишется внутри postgres.RuleRepo.Update (транзакция: snapshot → rules_audit → UPDATE)
	rule, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(rule.PriceListID))
	return rule, nil
}

func (s *RuleService) Delete(ctx context.Context, id uuid.UUID) (*domain.Rule, error) {
	// soft delete: repo ставит active=false через UPDATE
	rule, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return nil, err
	}
	_ = s.cache.DelByPrefix(ctx, evalCachePrefix(rule.PriceListID))
	return rule, nil
}
```

### `internal/service/evaluation.go`

```go
package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/repository"
)

type EvaluationService struct {
	priceLists repository.PriceListRepository
	evaluator  *engine.Evaluator
	cache      cache.Cache
	cacheTTL   time.Duration
}

func NewEvaluationService(
	priceLists repository.PriceListRepository,
	evaluator *engine.Evaluator,
	cache cache.Cache,
	cacheTTL time.Duration,
) *EvaluationService {
	return &EvaluationService{
		priceLists: priceLists,
		evaluator:  evaluator,
		cache:      cache,
		cacheTTL:   cacheTTL,
	}
}

func (s *EvaluationService) Evaluate(ctx context.Context, evalCtx domain.EvaluationContext) (*domain.EvaluationResult, error) {
	key := s.cacheKey(evalCtx)

	raw, err := s.cache.Get(ctx, key)
	if err == nil {
		var result domain.EvaluationResult
		if jsonErr := json.Unmarshal(raw, &result); jsonErr == nil {
			result.CacheHit = true
			return &result, nil
		}
	}

	item, err := s.priceLists.GetItemBySKU(ctx, evalCtx.PriceListID, evalCtx.SKU)
	if err != nil {
		return nil, err
	}

	result, err := s.evaluator.Evaluate(ctx, item, &evalCtx)
	if err != nil {
		return nil, err
	}

	if data, jsonErr := json.Marshal(result); jsonErr == nil {
		_ = s.cache.Set(ctx, key, data, s.cacheTTL)
	}

	return result, nil
}

func (s *EvaluationService) cacheKey(evalCtx domain.EvaluationContext) string {
	attrs, _ := json.Marshal(struct {
		Client domain.ClientAttrs `json:"c"`
		Order  domain.OrderAttrs  `json:"o"`
	}{evalCtx.Client, evalCtx.Order})

	h := sha256.Sum256(attrs)
	return fmt.Sprintf("eval:%s:%s:%x", evalCtx.PriceListID, evalCtx.SKU, h[:4])
}
```

---

## 1.5 — HTTP слой (Gin)

### `internal/transport/http/middleware/logger.go`

```go
package middleware

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func Logger(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("ip", c.ClientIP()),
		)
	}
}
```

### `internal/transport/http/middleware/recovery.go`

```go
package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func Recovery(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				log.Error("panic recovered", zap.Any("error", err))
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			}
		}()
		c.Next()
	}
}
```

### `internal/transport/http/middleware/cors.go`

```go
package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
```

### `internal/transport/http/handler/respond.go`

Общие хелперы для всех handlers:

```go
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gulmix/pricing-engine/internal/domain"
)

func respond(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"data": data})
}

func respondErr(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

func handleErr(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		respondErr(c, http.StatusNotFound, "not found")
		return
	}
	respondErr(c, http.StatusInternalServerError, "internal server error")
}
```

### `internal/transport/http/handler/pricelist.go`

```go
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type PriceListHandler struct {
	svc      *service.PriceListService
	validate *validator.Validate
}

func NewPriceListHandler(svc *service.PriceListService, v *validator.Validate) *PriceListHandler {
	return &PriceListHandler{svc: svc, validate: v}
}

func (h *PriceListHandler) List(c *gin.Context) {
	var clientID *uuid.UUID
	if raw := c.Query("client_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			respondErr(c, http.StatusBadRequest, "invalid client_id")
			return
		}
		clientID = &id
	}

	pls, err := h.svc.List(c.Request.Context(), clientID)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, pls)
}

func (h *PriceListHandler) Create(c *gin.Context) {
	var in domain.CreatePriceListInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	pl, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusCreated, pl)
}

func (h *PriceListHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	pl, err := h.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, pl)
}

func (h *PriceListHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	var in domain.UpdatePriceListInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	pl, err := h.svc.Update(c.Request.Context(), id, in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, pl)
}

func (h *PriceListHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *PriceListHandler) ListItems(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	items, err := h.svc.ListItems(c.Request.Context(), id)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, items)
}

func (h *PriceListHandler) CreateItem(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid id")
		return
	}

	var in domain.CreatePriceListItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	item, err := h.svc.CreateItem(c.Request.Context(), id, in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusCreated, item)
}
```

### `internal/transport/http/handler/rule.go`

```go
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type RuleHandler struct {
	svc      *service.RuleService
	validate *validator.Validate
}

func NewRuleHandler(svc *service.RuleService, v *validator.Validate) *RuleHandler {
	return &RuleHandler{svc: svc, validate: v}
}

func (h *RuleHandler) List(c *gin.Context) {
	priceListID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid price_list_id")
		return
	}

	rules, err := h.svc.List(c.Request.Context(), domain.RuleFilter{PriceListID: &priceListID})
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, rules)
}

func (h *RuleHandler) Create(c *gin.Context) {
	priceListID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid price_list_id")
		return
	}

	var in domain.CreateRuleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	in.PriceListID = priceListID

	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	rule, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusCreated, rule)
}

func (h *RuleHandler) GetByID(c *gin.Context) {
	ruleID, err := uuid.Parse(c.Param("ruleId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid rule id")
		return
	}

	rule, err := h.svc.GetByID(c.Request.Context(), ruleID)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, rule)
}

func (h *RuleHandler) Update(c *gin.Context) {
	ruleID, err := uuid.Parse(c.Param("ruleId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid rule id")
		return
	}

	var in domain.UpdateRuleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}

	rule, err := h.svc.Update(c.Request.Context(), ruleID, in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, rule)
}

func (h *RuleHandler) Delete(c *gin.Context) {
	ruleID, err := uuid.Parse(c.Param("ruleId"))
	if err != nil {
		respondErr(c, http.StatusBadRequest, "invalid rule id")
		return
	}

	if _, err := h.svc.Delete(c.Request.Context(), ruleID); err != nil {
		handleErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
```

### `internal/transport/http/handler/evaluate.go`

```go
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type EvaluateHandler struct {
	svc      *service.EvaluationService
	validate *validator.Validate
}

func NewEvaluateHandler(svc *service.EvaluationService, v *validator.Validate) *EvaluateHandler {
	return &EvaluateHandler{svc: svc, validate: v}
}

func (h *EvaluateHandler) Handle(c *gin.Context) {
	var in domain.EvaluationContext
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.validate.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	result, err := h.svc.Evaluate(c.Request.Context(), in)
	if err != nil {
		handleErr(c, err)
		return
	}
	respond(c, http.StatusOK, result)
}
```

### `internal/transport/http/router.go`

```go
package http

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/service"
	"github.com/gulmix/pricing-engine/internal/transport/http/handler"
	"github.com/gulmix/pricing-engine/internal/transport/http/middleware"
	"go.uber.org/zap"
)

func NewRouter(
	log *zap.Logger,
	plSvc *service.PriceListService,
	ruleSvc *service.RuleService,
	evalSvc *service.EvaluationService,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(
		middleware.Logger(log),
		middleware.Recovery(log),
		middleware.CORS(),
	)

	v := validator.New()

	v1 := r.Group("/api/v1")
	{
		evalH := handler.NewEvaluateHandler(evalSvc, v)
		v1.POST("/evaluate", evalH.Handle)

		plH := handler.NewPriceListHandler(plSvc, v)
		ruleH := handler.NewRuleHandler(ruleSvc, v)

		pl := v1.Group("/price-lists")
		{
			pl.GET("",        plH.List)
			pl.POST("",       plH.Create)
			pl.GET("/:id",    plH.GetByID)
			pl.PUT("/:id",    plH.Update)
			pl.DELETE("/:id", plH.Delete)

			pl.GET("/:id/items",  plH.ListItems)
			pl.POST("/:id/items", plH.CreateItem)

			pl.GET("/:id/rules",            ruleH.List)
			pl.POST("/:id/rules",           ruleH.Create)
			pl.GET("/:id/rules/:ruleId",    ruleH.GetByID)
			pl.PUT("/:id/rules/:ruleId",    ruleH.Update)
			pl.DELETE("/:id/rules/:ruleId", ruleH.Delete)
		}
	}

	return r
}
```

---

## 1.6 — Entrypoint

### `cmd/api/main.go`

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/gulmix/pricing-engine/internal/cache/redis"
	"github.com/gulmix/pricing-engine/internal/config"
	"github.com/gulmix/pricing-engine/internal/engine"
	"github.com/gulmix/pricing-engine/internal/repository/postgres"
	"github.com/gulmix/pricing-engine/internal/service"
	transport "github.com/gulmix/pricing-engine/internal/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	log, err := zap.NewProduction()
	if err != nil {
		log.Fatal("logger init failed", zap.Error(err))
	}
	defer log.Sync()

	// Postgres
	poolCfg, err := pgxpool.ParseConfig(cfg.Postgres.DSN)
	if err != nil {
		log.Fatal("postgres config", zap.Error(err))
	}
	poolCfg.MaxConns = cfg.Postgres.MaxConns

	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		log.Fatal("postgres connect", zap.Error(err))
	}
	defer pool.Close()

	// Redis
	redisClient := redis.New(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)

	// Repositories
	plRepo := postgres.NewPriceListRepo(pool)
	ruleRepo := postgres.NewRuleRepo(pool)

	// Engine
	evaluator := engine.NewEvaluator(ruleRepo)

	// Services
	plSvc := service.NewPriceListService(plRepo, redisClient)
	ruleSvc := service.NewRuleService(ruleRepo, redisClient)
	evalSvc := service.NewEvaluationService(plRepo, evaluator, redisClient, cfg.Evaluation.CacheTTL)

	// Router
	router := transport.NewRouter(log, plSvc, ruleSvc, evalSvc)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
	}

	// Graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	go func() {
		log.Info("server started", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("server error", zap.Error(err))
		}
	}()

	<-ctx.Done()
	log.Info("shutting down...")

	shutCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("shutdown error", zap.Error(err))
	}
}
```

---

## 1.7 — Зависимости

```bash
go get github.com/gin-gonic/gin
go get github.com/ilyakaznacheev/cleanenv
go get github.com/go-playground/validator/v10
go get go.uber.org/zap
```

---

## Итоговая структура файлов

```
backend/
├── cmd/
│   └── api/
│       └── main.go                              ← новый
├── internal/
│   ├── config/
│   │   └── config.go                            ← новый
│   ├── domain/
│   │   ├── rule.go
│   │   ├── evaluate.go
│   │   └── pricelist.go                         ← +CreatePriceListItemInput, UpdatePriceListInput
│   ├── repository/
│   │   ├── rule.go
│   │   └── pricelist.go                         ← расширен интерфейс
│   │       └── postgres/
│   │           ├── rule.go
│   │           └── pricelist.go                 ← +List, Update, Delete, ListItems, CreateItem, DeleteItem, scanItem
│   ├── cache/
│   │   ├── cache.go
│   │   ├── errors.go
│   │   └── redis/
│   │       └── redis.go
│   ├── engine/
│   │   ├── evaluator.go                         ← метод переименован в Evaluate
│   │   ├── condition.go
│   │   └── action.go
│   ├── service/
│   │   ├── pricelist.go                         ← новый
│   │   ├── rule.go                              ← новый
│   │   └── evaluation.go                        ← новый
│   └── transport/
│       └── http/
│           ├── router.go                        ← новый
│           ├── middleware/
│           │   ├── logger.go                    ← новый
│           │   ├── recovery.go                  ← новый
│           │   └── cors.go                      ← новый
│           └── handler/
│               ├── respond.go                   ← новый
│               ├── pricelist.go                 ← новый
│               ├── rule.go                      ← новый
│               └── evaluate.go                  ← новый
└── migrations/
    └── 000001_init.up.sql                       ← исправлены 3 SQL-ошибки
```
