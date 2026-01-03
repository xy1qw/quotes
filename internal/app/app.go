package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	server "github.com/xy1qw/quotes/internal/api/http"
	"github.com/xy1qw/quotes/internal/config"
	"github.com/xy1qw/quotes/internal/domain"
	"github.com/xy1qw/quotes/internal/exchange"
	"github.com/xy1qw/quotes/internal/postgres"
	"github.com/xy1qw/quotes/internal/worker"
)

type App struct {
	cfg config.Config

	db   *pgxpool.Pool
	repo *postgres.Repository

	loop   *worker.Loop
	server *http.Server
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	slog.Debug("initializing app")

	db, err := pgxpool.New(ctx, cfg.Postgres.DSN())
	if err != nil {
		return nil, err
	}

	if err := postgres.RunMigrations(db); err != nil {
		return nil, err
	}

	repo := postgres.NewRepository(db)

	exchangeClient, err := exchange.New(cfg.Exchange.BaseURL, cfg.Exchange.Timeout)
	if err != nil {
		return nil, err
	}

	proc := domain.NewProcessor(repo, exchangeClient, cfg.Worker.BatchSize, cfg.Worker.MaxRetries)

	loop, err := worker.NewLoop(cfg.Worker.Count, cfg.Worker.Interval, proc)
	if err != nil {
		return nil, err
	}

	svc := domain.NewQuotesService(repo, loop)

	handler := server.NewQuotesHandler(svc)

	router, err := server.NewRouter(handler)
	if err != nil {
		return nil, err
	}

	srv := &http.Server{
		Addr:              cfg.HTTP.Addr(),
		Handler:           router,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
	}

	return &App{
		cfg:    cfg,
		db:     db,
		repo:   repo,
		loop:   loop,
		server: srv,
	}, nil
}

func (a *App) Start(ctx context.Context) {
	a.loop.Init(ctx)

	go func() {
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server error", "error", err)
		}
	}()
}

func (a *App) Stop(ctx context.Context) {
	if err := a.server.Shutdown(ctx); err != nil {
		slog.Error("HTTP server shutdown error", "error", err)
	}
	a.loop.Close()
	a.db.Close()
}
