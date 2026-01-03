package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	nethttpmw "github.com/oapi-codegen/nethttp-middleware"

	v5emb "github.com/swaggest/swgui/v5emb"
)

func NewRouter(h StrictServerInterface) (http.Handler, error) {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger)
	r.Use(middleware.Recoverer)

	swagger, err := GetSwagger()
	if err != nil {
		return nil, err
	}

	swagger.Servers = nil

	r.Get("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(swagger)
	})

	r.Mount("/docs/", v5emb.New(
		"Currency Quote Service",
		"/openapi.json",
		"/docs/",
	))

	apiRouter := chi.NewRouter()
	apiRouter.Use(nethttpmw.OapiRequestValidator(swagger))

	strict := NewStrictHandler(h, nil)

	HandlerFromMux(strict, apiRouter)

	r.Mount("/", apiRouter)

	return r, nil
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		defer func() {
			duration := time.Since(start)
			status := ww.Status()

			attrs := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration", duration.Round(time.Microsecond).String(),
				"ip", r.RemoteAddr,
			}

			if reqID := middleware.GetReqID(r.Context()); reqID != "" {
				attrs = append(attrs, "request_id", reqID)
			}

			if status >= 500 {
				slog.Error("http request", attrs...)
			} else if status >= 400 {
				slog.Warn("http request", attrs...)
			} else {
				slog.Info("http request", attrs...)
			}
		}()

		next.ServeHTTP(ww, r)
	})
}
