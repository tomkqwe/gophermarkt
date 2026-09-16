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

	"github.com/tomkqwe/gophermarkt/internal/accrual"
	"github.com/tomkqwe/gophermarkt/internal/config"
	"github.com/tomkqwe/gophermarkt/internal/handler"
	"github.com/tomkqwe/gophermarkt/internal/repository"
	"github.com/tomkqwe/gophermarkt/internal/service"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.DatabaseURI == "" {
		log.Fatal("DATABASE_URI or -d is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := repository.New(ctx, cfg.DatabaseURI)
	if err != nil {
		log.Fatalf("init repository: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close repository: %v", err)
		}
	}()

	tokens := service.NewTokenManager(cfg.TokenSecret, 24*time.Hour)
	authService := service.NewAuthService(store, tokens)
	orderService := service.NewOrderService(store)
	walletService := service.NewWalletService(store)

	if cfg.AccrualSystemAddress != "" {
		accrualClient := accrual.NewClient(cfg.AccrualSystemAddress, nil)
		accrualWorker := accrual.NewWorker(store, accrualClient, 2*time.Second, 10)
		go accrualWorker.Run(ctx)
	}

	server := &http.Server{
		Addr:              cfg.RunAddress,
		Handler:           handler.NewRouter(authService, orderService, walletService, tokens),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("gophermart listening on %s", cfg.RunAddress)
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown server: %v", err)
	}
}
