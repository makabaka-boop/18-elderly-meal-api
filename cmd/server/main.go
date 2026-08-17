package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"elderly-meal-api/internal/config"
	"elderly-meal-api/internal/handler"
	"elderly-meal-api/internal/migrate"
	"elderly-meal-api/internal/router"
	"elderly-meal-api/internal/service"
	"elderly-meal-api/internal/store"
)

func main() {
	cfg := config.Load()

	db, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		log.Fatalf("failed to open db: %v", err)
	}
	db.SetMaxOpenConns(50)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("failed to ping db: %v", err)
	}
	if err := migrate.Run(ctx, db); err != nil {
		log.Fatalf("migration failed: %v", err)
	}
	log.Printf("database connected and migrated: %s:%d/%s", cfg.DBHost, cfg.DBPort, cfg.DBName)

	svc := service.New(store.New(db))
	h := handler.New(svc)
	srv := &http.Server{
		Addr:              ":8123",
		Handler:           router.New(h),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("elderly meal API listening on :%d", 8123)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("shutting down...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("forced shutdown: %v", err)
	}
	_ = db.Close()
	log.Println("server stopped")
}
