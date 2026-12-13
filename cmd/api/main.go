package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"example.com/pz9-auth/internal/http/handlers"
	"example.com/pz9-auth/internal/platform/config"
	"example.com/pz9-auth/internal/repo"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	database, err := repo.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}

	sqlDB, err := database.DB()
	if err != nil {
		return fmt.Errorf("get connection pool: %w", err)
	}
	defer sqlDB.Close()

	log.Println("Connected to PostgreSQL")

	users := repo.NewUserRepo(database)

	migrateCtx, cancelMigrate := context.WithTimeout(ctx, 5*time.Second)
	err = users.AutoMigrate(migrateCtx)
	cancelMigrate()
	if err != nil {
		return fmt.Errorf("migrate users: %w", err)
	}

	log.Println("AutoMigrate completed")

	auth, err := handlers.NewAuthHandler(users, cfg.BcryptCost)
	if err != nil {
		return fmt.Errorf("initialize bcrypt: %w", err)
	}

	log.Printf("Bcrypt cost: %d", cfg.BcryptCost)

	router := chi.NewRouter()
	router.Use(middleware.Recoverer)

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	router.Post("/auth/register", auth.Register)
	router.Post("/auth/login", auth.Login)

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	log.Println("Listening on", cfg.Addr)

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err

	case <-ctx.Done():
		log.Println("Stopping HTTP server")

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}

		return nil
	}
}
