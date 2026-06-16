# Этап 2 — JWT Auth: детальный план реализации

## Обзор

Добавляем аутентификацию на основе JWT (access + refresh token). Refresh-токены хранятся в Redis с TTL — это позволяет инвалидировать их при logout. Все существующие роуты закрываются middleware, кроме `/api/v1/auth/*`.

**Новые зависимости:**
```
github.com/golang-jwt/jwt/v5
```
`golang.org/x/crypto` уже есть в `go.sum` как indirect (через gin), поэтому bcrypt доступен без `go get`.

---

## Структура новых файлов

```
backend/
├── migrations/
│   ├── 000002_users.up.sql
│   └── 000002_users.down.sql
├── internal/
│   ├── domain/
│   │   └── user.go                          # модель + input-DTO + ошибки
│   ├── auth/
│   │   └── jwt.go                           # TokenManager
│   ├── repository/
│   │   ├── user.go                          # интерфейс UserRepository
│   │   └── postgres/
│   │       └── user.go                      # реализация
│   ├── service/
│   │   └── auth.go                          # AuthService
│   └── transport/http/
│       ├── handler/
│       │   └── auth.go                      # Register / Login / Refresh
│       ├── middleware/
│       │   └── jwt.go                       # JWTAuth middleware
│       └── router.go                        # обновление
└── cmd/api/
    └── main.go                              # обновление
```

---

## 1. Миграция

### `migrations/000002_users.up.sql`

```sql
CREATE TYPE user_role AS ENUM ('admin', 'manager', 'viewer');

CREATE TABLE users (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    role          user_role   NOT NULL DEFAULT 'viewer',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_email ON users(email);
```

### `migrations/000002_users.down.sql`

```sql
DROP TABLE IF EXISTS users;
DROP TYPE  IF EXISTS user_role;
```

---

## 2. Domain — `internal/domain/user.go`

```go
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Role — допустимые роли пользователя.
type Role string

const (
	RoleAdmin   Role = "admin"
	RoleManager Role = "manager"
	RoleViewer  Role = "viewer"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrEmailTaken        = errors.New("email already taken")
var ErrTokenInvalid      = errors.New("token invalid or expired")

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type RegisterInput struct {
	Email    string `json:"email"    validate:"required,email,max=255"`
	Password string `json:"password" validate:"required,min=8,max=72"`
	Role     Role   `json:"role"     validate:"omitempty,oneof=admin manager viewer"`
}

type LoginInput struct {
	Email    string `json:"email"    validate:"required,email"`
	Password string `json:"password" validate:"required"`
}
```

---

## 3. JWT TokenManager — `internal/auth/jwt.go`

Работает с двумя типами токенов: `access` и `refresh`. JTI (JWT ID) — случайный UUID; именно он используется как ключ в Redis для хранения refresh-токена.

```go
package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
)

const (
	tokenTypeAccess  = "access"
	tokenTypeRefresh = "refresh"
)

type Claims struct {
	Role domain.Role `json:"role"`
	Type string      `json:"type"`
	jwt.RegisteredClaims
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type TokenManager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(secret string, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

func (m *TokenManager) NewPair(userID uuid.UUID, role domain.Role) (TokenPair, error) {
	access, err := m.sign(userID, role, tokenTypeAccess, m.accessTTL, uuid.New())
	if err != nil {
		return TokenPair{}, err
	}

	refreshJTI := uuid.New()
	refresh, err := m.sign(userID, role, tokenTypeRefresh, m.refreshTTL, refreshJTI)
	if err != nil {
		return TokenPair{}, err
	}

	return TokenPair{AccessToken: access, RefreshToken: refresh}, nil
}

func (m *TokenManager) sign(userID uuid.UUID, role domain.Role, tokenType string, ttl time.Duration, jti uuid.UUID) (string, error) {
	now := time.Now()
	claims := Claims{
		Role: role,
		Type: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ID:        jti.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(m.secret)
}

// Parse валидирует подпись и срок действия токена.
func (m *TokenManager) Parse(tokenStr string) (*Claims, error) {
	t, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	claims, ok := t.Claims.(*Claims)
	if !ok || !t.Valid {
		return nil, domain.ErrTokenInvalid
	}
	return claims, nil
}

func (m *TokenManager) RefreshTTL() time.Duration { return m.refreshTTL }
```

---

## 4. Репозиторий

### `internal/repository/user.go` — интерфейс

```go
package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
)

type UserRepository interface {
	Create(ctx context.Context, email, passwordHash string, role domain.Role) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
}
```

### `internal/repository/postgres/user.go` — реализация

```go
package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct{ pool *pgxpool.Pool }

func NewUserRepo(pool *pgxpool.Pool) *UserRepo { return &UserRepo{pool: pool} }

func (r *UserRepo) Create(ctx context.Context, email, passwordHash string, role domain.Role) (*domain.User, error) {
	const q = `
		INSERT INTO users (email, password_hash, role)
		VALUES ($1, $2, $3)
		RETURNING id, email, password_hash, role, created_at, updated_at`

	u := &domain.User{}
	err := r.pool.QueryRow(ctx, q, email, passwordHash, role).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		// pgx: unique violation code = 23505
		if isUniqueViolation(err) {
			return nil, domain.ErrEmailTaken
		}
		return nil, err
	}
	return u, nil
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	const q = `SELECT id, email, password_hash, role, created_at, updated_at FROM users WHERE email = $1`
	u := &domain.User{}
	err := r.pool.QueryRow(ctx, q, email).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return u, err
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	const q = `SELECT id, email, password_hash, role, created_at, updated_at FROM users WHERE id = $1`
	u := &domain.User{}
	err := r.pool.QueryRow(ctx, q, id).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return u, err
}

// isUniqueViolation проверяет SQLSTATE 23505.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return err.Error()[:5] == "23505" // pgx форматирует как "ERROR: ... (SQLSTATE 23505)"
}
```

> **Примечание:** для надёжной проверки можно использовать `github.com/jackc/pgx/v5/pgconn` и привести ошибку к `*pgconn.PgError`:
> ```go
> var pgErr *pgconn.PgError
> if errors.As(err, &pgErr) && pgErr.Code == "23505" { ... }
> ```

---

## 5. Сервис — `internal/service/auth.go`

Сервис отвечает за бизнес-логику: хеширование пароля, выдачу токенов, хранение refresh-токена в Redis.

**Схема ключа в Redis:** `refresh:<jti>` → `<userID>` (TTL = RefreshTTL)

```go
package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/gulmix/pricing-engine/internal/auth"
	"github.com/gulmix/pricing-engine/internal/cache"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

const refreshKeyPrefix = "refresh:"

type AuthService struct {
	users   repository.UserRepository
	tokens  *auth.TokenManager
	cache   cache.Cache
}

func NewAuthService(users repository.UserRepository, tokens *auth.TokenManager, cache cache.Cache) *AuthService {
	return &AuthService{users: users, tokens: tokens, cache: cache}
}

func (s *AuthService) Register(ctx context.Context, in domain.RegisterInput) (*domain.User, auth.TokenPair, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, auth.TokenPair{}, fmt.Errorf("hash password: %w", err)
	}

	role := in.Role
	if role == "" {
		role = domain.RoleViewer
	}

	user, err := s.users.Create(ctx, in.Email, string(hash), role)
	if err != nil {
		return nil, auth.TokenPair{}, err
	}

	pair, err := s.issueTokens(ctx, user.ID, user.Role)
	if err != nil {
		return nil, auth.TokenPair{}, err
	}

	return user, pair, nil
}

func (s *AuthService) Login(ctx context.Context, in domain.LoginInput) (*domain.User, auth.TokenPair, error) {
	user, err := s.users.GetByEmail(ctx, in.Email)
	if err != nil {
		return nil, auth.TokenPair{}, domain.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		return nil, auth.TokenPair{}, domain.ErrInvalidCredentials
	}

	pair, err := s.issueTokens(ctx, user.ID, user.Role)
	if err != nil {
		return nil, auth.TokenPair{}, err
	}

	return user, pair, nil
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (auth.TokenPair, error) {
	claims, err := s.tokens.Parse(refreshToken)
	if err != nil {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}
	if claims.Type != "refresh" {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}

	key := refreshKeyPrefix + claims.ID
	storedUserID, err := s.cache.Get(ctx, key)
	if err != nil || storedUserID != claims.Subject {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}

	// инвалидируем старый refresh-токен
	_ = s.cache.Del(ctx, key)

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return auth.TokenPair{}, domain.ErrTokenInvalid
	}

	return s.issueTokens(ctx, userID, claims.Role)
}

func (s *AuthService) issueTokens(ctx context.Context, userID uuid.UUID, role domain.Role) (auth.TokenPair, error) {
	pair, err := s.tokens.NewPair(userID, role)
	if err != nil {
		return auth.TokenPair{}, fmt.Errorf("generate tokens: %w", err)
	}

	// парсим JTI refresh-токена, чтобы сохранить его в Redis
	claims, err := s.tokens.Parse(pair.RefreshToken)
	if err != nil {
		return auth.TokenPair{}, err
	}

	key := refreshKeyPrefix + claims.ID
	if err := s.cache.Set(ctx, key, userID.String(), s.tokens.RefreshTTL()); err != nil {
		return auth.TokenPair{}, fmt.Errorf("store refresh token: %w", err)
	}

	return pair, nil
}
```

---

## 6. HTTP Handler — `internal/transport/http/handler/auth.go`

```go
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/domain"
	"github.com/gulmix/pricing-engine/internal/service"
)

type AuthHandler struct {
	svc *service.AuthService
	v   *validator.Validate
}

func NewAuthHandler(svc *service.AuthService, v *validator.Validate) *AuthHandler {
	return &AuthHandler{svc: svc, v: v}
}

// Register godoc
// POST /api/v1/auth/register
func (h *AuthHandler) Register(c *gin.Context) {
	var in domain.RegisterInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.v.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	user, pair, err := h.svc.Register(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, domain.ErrEmailTaken) {
			respondErr(c, http.StatusConflict, "email already taken")
			return
		}
		respondErr(c, http.StatusInternalServerError, "internal server error")
		return
	}

	respond(c, http.StatusCreated, gin.H{"user": user, "tokens": pair})
}

// Login godoc
// POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var in domain.LoginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.v.Struct(in); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	user, pair, err := h.svc.Login(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			respondErr(c, http.StatusUnauthorized, "invalid credentials")
			return
		}
		respondErr(c, http.StatusInternalServerError, "internal server error")
		return
	}

	respond(c, http.StatusOK, gin.H{"user": user, "tokens": pair})
}

// Refresh godoc
// POST /api/v1/auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token" validate:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		respondErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.v.Struct(body); err != nil {
		respondErr(c, http.StatusUnprocessableEntity, err.Error())
		return
	}

	pair, err := h.svc.Refresh(c.Request.Context(), body.RefreshToken)
	if err != nil {
		respondErr(c, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}

	respond(c, http.StatusOK, gin.H{"tokens": pair})
}
```

---

## 7. JWT Middleware — `internal/transport/http/middleware/jwt.go`

Middleware кладёт `userID` и `role` в контекст Gin — handler'ы могут читать их через `c.MustGet("userID")`.

```go
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gulmix/pricing-engine/internal/auth"
)

// UserIDKey / RoleKey — ключи для gin.Context.
const (
	UserIDKey = "userID"
	RoleKey   = "role"
)

// JWTAuth проверяет Bearer-токен в заголовке Authorization.
func JWTAuth(tm *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims, err := tm.Parse(tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		if claims.Type != "access" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "wrong token type"})
			return
		}

		c.Set(UserIDKey, claims.Subject)
		c.Set(RoleKey, string(claims.Role))
		c.Next()
	}
}
```

---

## 8. Обновление роутера — `internal/transport/http/router.go`

```go
package http

import (
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/gulmix/pricing-engine/internal/auth"
	"github.com/gulmix/pricing-engine/internal/service"
	"github.com/gulmix/pricing-engine/internal/transport/http/handler"
	"github.com/gulmix/pricing-engine/internal/transport/http/middleware"
	"go.uber.org/zap"
)

func NewRouter(
	log *zap.Logger,
	tokenManager *auth.TokenManager,
	authSvc *service.AuthService,
	plSvc *service.PriceListService,
	ruleSvc *service.RuleService,
	evalSvc *service.EvaluationService,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(middleware.Logger(log), middleware.Recovery(log), middleware.CORS())

	v := validator.New()

	v1 := r.Group("/api/v1")
	{
		// --- публичные роуты ---
		authH := handler.NewAuthHandler(authSvc, v)
		authGroup := v1.Group("/auth")
		{
			authGroup.POST("/register", authH.Register)
			authGroup.POST("/login", authH.Login)
			authGroup.POST("/refresh", authH.Refresh)
		}

		// --- защищённые роуты ---
		secured := v1.Group("")
		secured.Use(middleware.JWTAuth(tokenManager))
		{
			evalH := handler.NewEvaluateHandler(evalSvc, v)
			secured.POST("/evaluate", evalH.Handle)

			plH := handler.NewPriceListHandler(plSvc, v)
			ruleH := handler.NewRuleHandler(ruleSvc, v)

			pl := secured.Group("/price-lists")
			{
				pl.GET("", plH.List)
				pl.POST("", plH.Create)
				pl.GET("/:id", plH.GetByID)
				pl.PUT("/:id", plH.Update)
				pl.DELETE("/:id", plH.Delete)

				pl.GET("/:id/items", plH.ListItems)
				pl.POST("/:id/items", plH.CreateItem)

				pl.GET("/:id/rules", ruleH.List)
				pl.POST("/:id/rules", ruleH.Create)
				pl.GET("/:id/rules/:ruleId", ruleH.GetByID)
				pl.PUT("/:id/rules/:ruleId", ruleH.Update)
				pl.DELETE("/:id/rules/:ruleId", ruleH.Delete)
			}
		}
	}

	return r
}
```

---

## 9. Обновление `cmd/api/main.go`

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/gulmix/pricing-engine/internal/auth"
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

	redisClient := redis.New(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)

	// --- repositories ---
	plRepo   := postgres.NewPriceListRepo(pool)
	ruleRepo := postgres.NewRuleRepo(pool)
	userRepo := postgres.NewUserRepo(pool)

	// --- engine & token manager ---
	evaluator    := engine.NewEvaluator(ruleRepo)
	tokenManager := auth.NewTokenManager(cfg.JWT.Secret, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	// --- services ---
	plSvc   := service.NewPriceListService(plRepo, redisClient)
	ruleSvc := service.NewRuleService(ruleRepo, redisClient)
	evalSvc := service.NewEvaluationService(plRepo, evaluator, redisClient, cfg.Evaluation.CacheTTL)
	authSvc := service.NewAuthService(userRepo, tokenManager, redisClient)

	router := transport.NewRouter(log, tokenManager, authSvc, plSvc, ruleSvc, evalSvc)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
	}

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

## 10. Обновление `.env.example`

Добавить в существующий файл:

```env
# JWT
JWT_SECRET=your-super-secret-key-change-in-production
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=168h
```

---

## 11. Установка зависимости

```bash
cd backend
go get github.com/golang-jwt/jwt/v5
go mod tidy
```

---

## 12. Применение миграции

```bash
# через migrate CLI (если используется golang-migrate)
migrate -path ./migrations -database "$POSTGRES_DSN" up

# или через Makefile (если настроен)
make migrate-up
```

---

## 13. Порядок реализации (чек-лист)

- [ ] `go get github.com/golang-jwt/jwt/v5` + `go mod tidy`
- [ ] Создать `migrations/000002_users.up.sql` и `000002_users.down.sql`
- [ ] Применить миграцию
- [ ] `internal/domain/user.go` — модель, роли, ошибки
- [ ] `internal/auth/jwt.go` — TokenManager
- [ ] `internal/repository/user.go` — интерфейс
- [ ] `internal/repository/postgres/user.go` — реализация
- [ ] `internal/service/auth.go` — AuthService
- [ ] `internal/transport/http/handler/auth.go` — handlers
- [ ] `internal/transport/http/middleware/jwt.go` — middleware
- [ ] Обновить `router.go`
- [ ] Обновить `main.go`
- [ ] Обновить `.env.example`

---

## 14. Контракт API (примеры запросов)

### POST /api/v1/auth/register
```json
// Request
{
  "email": "admin@example.com",
  "password": "strongpassword",
  "role": "admin"
}

// Response 201
{
  "data": {
    "user": { "id": "...", "email": "admin@example.com", "role": "admin", "created_at": "..." },
    "tokens": {
      "access_token": "<jwt>",
      "refresh_token": "<jwt>"
    }
  }
}
```

### POST /api/v1/auth/login
```json
// Request
{
  "email": "admin@example.com",
  "password": "strongpassword"
}

// Response 200 — аналогично register
// Response 401 — { "error": "invalid credentials" }
```

### POST /api/v1/auth/refresh
```json
// Request
{
  "refresh_token": "<refresh_jwt>"
}

// Response 200
{
  "data": {
    "tokens": {
      "access_token": "<new_jwt>",
      "refresh_token": "<new_jwt>"
    }
  }
}
```

### Защищённые роуты
```
Authorization: Bearer <access_token>
```

---

## 15. Ключевые решения и их обоснование

| Решение | Причина |
|---|---|
| Refresh-токен хранится в Redis | Позволяет инвалидировать при logout; без хранилища отзыв невозможен до истечения TTL |
| Refresh при ротации инвалидирует старый токен | Защита от повторного использования (refresh token rotation) |
| bcrypt cost = DefaultCost (10) | Баланс между безопасностью и задержкой (~100ms на современном CPU) |
| access token — только JWT, без проверки в Redis | Короткий TTL (15m) делает проверку в хранилище избыточной; уменьшает нагрузку на Redis |
| Роль хранится в JWT claims | Позволяет делать авторизацию без обращения к БД на каждый запрос |
| `type` claim в токене | Предотвращает использование refresh-токена как access и наоборот |
