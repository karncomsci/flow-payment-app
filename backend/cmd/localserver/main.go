package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/flow-payment-app/backend/internal/app"
	"github.com/flow-payment-app/backend/internal/config"
	"github.com/flow-payment-app/backend/internal/db"
	"github.com/flow-payment-app/backend/internal/repository"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	pool, err := db.GetOrInitPool(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatalf("init db pool: %v", err)
	}
	defer db.CloseSharedPool()

	repo := repository.NewPostgresRepository(pool)
	fiberApp, err := app.NewFiberApp(app.Dependencies{
		Config: cfg,
		Repo:   repo,
	})
	if err != nil {
		log.Fatalf("init fiber app: %v", err)
	}

	addr := ":" + cfg.Port
	go func() {
		log.Printf("flow-payment backend listening on %s (env=%s gateway=%s)", addr, cfg.AppEnv, cfg.PaymentGatewayMode)
		if err := fiberApp.Listen(addr); err != nil {
			log.Fatalf("fiber listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("shutting down backend gracefully...")
	if err := fiberApp.ShutdownWithTimeout(10 * time.Second); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
