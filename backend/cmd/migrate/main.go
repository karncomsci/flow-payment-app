package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/flow-payment-app/backend/internal/config"
	"github.com/jackc/pgx/v5"
)

func main() {
	direction := flag.String("direction", "up", "migration direction: up or down")
	migrationsDir := flag.String("dir", "migrations", "path to SQL migrations directory")
	flag.Parse()

	if *direction != "up" && *direction != "down" {
		log.Fatalf("invalid direction %q: must be up or down", *direction)
	}

	config.LoadDotEnvLocal()
	directURL := strings.TrimSpace(os.Getenv("DIRECT_DATABASE_URL"))
	if directURL == "" {
		log.Fatal("DIRECT_DATABASE_URL is required for backend/cmd/migrate")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	connCfg, err := pgx.ParseConfig(directURL)
	if err != nil {
		log.Fatalf("parse DIRECT_DATABASE_URL: %v", err)
	}
	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		log.Fatalf("connect direct postgres: %v", err)
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		log.Fatalf("ensure schema_migrations table: %v", err)
	}

	suffix := "." + *direction + ".sql"
	entries, err := os.ReadDir(*migrationsDir)
	if err != nil {
		log.Fatalf("read migrations dir %q: %v", *migrationsDir, err)
	}

	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), suffix) {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)
	if *direction == "down" {
		for i, j := 0, len(files)-1; i < j; i, j = i+1, j-1 {
			files[i], files[j] = files[j], files[i]
		}
	}

	for _, name := range files {
		version := strings.TrimSuffix(name, suffix)
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&exists); err != nil {
			log.Fatalf("check migration %s: %v", version, err)
		}

		if *direction == "up" && exists {
			log.Printf("skip %s (already applied)", version)
			continue
		}
		if *direction == "down" && !exists {
			log.Printf("skip %s (not applied)", version)
			continue
		}

		sqlBytes, err := os.ReadFile(filepath.Join(*migrationsDir, name))
		if err != nil {
			log.Fatalf("read migration %s: %v", name, err)
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			log.Fatalf("begin tx for %s: %v", name, err)
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			log.Fatalf("exec migration %s: %v", name, err)
		}
		if *direction == "up" {
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
				_ = tx.Rollback(ctx)
				log.Fatalf("record migration %s: %v", version, err)
			}
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, version); err != nil {
				_ = tx.Rollback(ctx)
				log.Fatalf("remove migration record %s: %v", version, err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			log.Fatalf("commit migration %s: %v", name, err)
		}
		log.Printf("applied %s (%s)", version, *direction)
	}

	fmt.Println("migrations complete")
}
