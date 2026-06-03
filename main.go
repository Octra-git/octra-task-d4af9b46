// Command miniproxy is a small HTTP/HTTPS forward proxy.
//
// Run it and point your client (browser, curl, ...) at it:
//
//	go run .
//	curl -x http://localhost:8080 http://example.com
//	curl -x http://localhost:8080 https://example.com
//
// Configuration is read from the environment; see package config for the
// available variables. The server shuts down gracefully on SIGINT/SIGTERM.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"miniproxy/config"
	"miniproxy/middleware"
	"miniproxy/proxy"
)

func main() {
	cfg := config.Load()
	logger := log.New(os.Stdout, "[miniproxy] ", log.LstdFlags)

	p := proxy.New(
		proxy.WithLogger(logger),
		proxy.WithDialTimeout(cfg.DialTimeout),
	)

	handler := middleware.Chain(p,
		middleware.Recover(logger),
		middleware.Logging(logger),
	)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	go func() {
		logger.Printf("forward proxy listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Fatalf("forced shutdown: %v", err)
	}
	logger.Println("stopped")
}
