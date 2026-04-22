package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"zhst_self/music_local/internal/api"
	"zhst_self/music_local/internal/config"
	"zhst_self/music_local/internal/db"
	"zhst_self/music_local/internal/scanner"
	"zhst_self/music_local/internal/tags"
)

func main() {
	cfg := config.Load()
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	for _, name := range tags.DataFolders {
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, name), 0o755); err != nil {
			log.Fatalf("data subdir %s: %v", name, err)
		}
	}
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer store.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	t0 := time.Now()
	n, err := scanner.Scan(ctx, cfg.DataDir, store)
	if err != nil {
		log.Fatalf("scan: %v", err)
	}
	scanner.LogScan(cfg.DataDir, n, time.Since(t0))

	h := api.New(cfg, store)
	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      h,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 0,
	}

	go func() {
		log.Printf("music_local listening on %s (data=%s db=%s web=%s)", cfg.Addr, cfg.DataDir, cfg.DBPath, cfg.WebDist)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	shutdownCtx, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	_ = srv.Shutdown(shutdownCtx)
}
