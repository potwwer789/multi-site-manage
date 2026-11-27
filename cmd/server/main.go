package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"multi-site-manager/internal/api"
	"multi-site-manager/internal/config"
	"multi-site-manager/internal/realtime"
	"multi-site-manager/internal/store"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	var (
		st  store.SiteStore
		err error
	)
	switch cfg.StorageDriver {
	case "firestore":
		st, err = store.NewFirestoreStore(ctx, cfg.GCPProjectID, cfg.FirestoreDatabaseID, cfg.GoogleCredentialsFile)
		if err != nil {
			log.Fatalf("init firestore store: %v", err)
		}
		log.Printf("storage: Cloud Firestore (project=%s)", cfg.GCPProjectID)
	case "memory":
		st = store.NewMemoryStore()
		log.Println("storage: in-memory (local dev mode; set STORAGE_DRIVER=firestore for Cloud Firestore)")
	default:
		log.Fatalf("unsupported STORAGE_DRIVER=%q (expected 'firestore' or 'memory')", cfg.StorageDriver)
	}
	defer st.Close()

	broker, err := realtime.NewAblyBroker(cfg.AblyAPIKey)
	if err != nil {
		log.Fatalf("init ably broker: %v", err)
	}
	if broker.Enabled() {
		log.Println("realtime: Ably REST & Token Auth enabled")
	} else {
		log.Println("realtime: Ably disabled (set ABLY_API_KEY to enable live pub/sub)")
	}

	srv := api.NewServer(cfg, st, broker)
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on http://localhost:%s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
