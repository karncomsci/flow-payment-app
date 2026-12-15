package vercelbridge

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/flow-payment-app/backend/internal/app"
	"github.com/flow-payment-app/backend/internal/config"
	"github.com/flow-payment-app/backend/internal/db"
	"github.com/flow-payment-app/backend/internal/repository"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
)

var (
	initMu        sync.Mutex
	cachedHandler http.Handler
)

func getOrInitHandler() (http.Handler, error) {
	initMu.Lock()
	defer initMu.Unlock()

	if cachedHandler != nil {
		return cachedHandler, nil
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.GetOrInitPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	repo := repository.NewPostgresRepository(pool)
	fiberApp, err := app.NewFiberApp(app.Dependencies{
		Config: cfg,
		Repo:   repo,
	})
	if err != nil {
		return nil, err
	}

	cachedHandler = adaptor.FiberApp(fiberApp)
	return cachedHandler, nil
}

// ServeHTTP normalizes r.RequestURI = r.URL.String() before forwarding to cached adaptor.FiberApp(app).
// Exposed outside internal/ so @vercel/go's synthetic handler/api package can import it cleanly.
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, err := getOrInitHandler()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"code":"INIT_ERROR","message":"Service temporarily unavailable."}}`))
		return
	}
	r.RequestURI = r.URL.String()
	h.ServeHTTP(w, r)
}
