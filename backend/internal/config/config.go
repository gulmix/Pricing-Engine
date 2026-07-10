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

	GRPC struct {
		Port int `env:"GRPC_PORT" env-default:"9090"`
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

	ML struct {
		Enabled     bool          `env:"ML_ENABLED"       env-default:"true"`
		BaseURL     string        `env:"ML_BASE_URL"      env-default:"http://localhost:8000"`
		Timeout     time.Duration `env:"ML_TIMEOUT"       env-default:"2s"`
		HorizonDays int           `env:"ML_HORIZON_DAYS"  env-default:"30"`
	}
}

func Load() (*Config, error) {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
