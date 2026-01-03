package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	HTTP     HTTP
	Postgres Postgres
	Worker   Worker
	Exchange Exchange
	Log      Log
}

type HTTP struct {
	Port              int           `env:"HTTP_PORT" envDefault:"8080"`
	ReadHeaderTimeout time.Duration `env:"HTTP_READ_HEADER_TIMEOUT" envDefault:"5s"`
	ShutdownTimeout   time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

func (c HTTP) Addr() string {
	return fmt.Sprintf(":%d", c.Port)
}

type Postgres struct {
	Host     string `env:"POSTGRES_HOST,required"`
	Port     int    `env:"POSTGRES_PORT,required"`
	Database string `env:"POSTGRES_DB,required"`
	User     string `env:"POSTGRES_USER,required"`
	Password string `env:"POSTGRES_PASSWORD,required"`
	SSLMode  string `env:"POSTGRES_SSLMODE" envDefault:"disable"`
}

func (c Postgres) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, c.Database, c.SSLMode,
	)
}

type Worker struct {
	Count      int           `env:"WORKER_COUNT" envDefault:"5"`
	Interval   time.Duration `env:"WORKER_INTERVAL" envDefault:"5s"`
	BatchSize  int32         `env:"WORKER_BATCH_SIZE" envDefault:"100"`
	MaxRetries int16         `env:"WORKER_MAX_RETRIES" envDefault:"3"`
}

type Exchange struct {
	BaseURL string        `env:"EXCHANGE_BASE_URL,required"`
	Timeout time.Duration `env:"EXCHANGE_TIMEOUT" envDefault:"10s"`
}

type Log struct {
	Format string `env:"LOG_FORMAT" envDefault:"text"`
	Level  string `env:"LOG_LEVEL" envDefault:"info"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}
