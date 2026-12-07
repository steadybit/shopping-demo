/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

// The gateway in Go: the same endpoints as the Java gateway, for small clusters
// where a JVM takes too long to start or too much memory.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog/log"
	"github.com/steadybit/extension-kit/extlogging"
	"github.com/steadybit/shopping-demo/gateway-go/config"
	"github.com/steadybit/shopping-demo/gateway-go/dns"
	"github.com/steadybit/shopping-demo/gateway-go/health"
	"github.com/steadybit/shopping-demo/gateway-go/products"
	"github.com/steadybit/shopping-demo/gateway-go/proxy"
)

func main() {
	extlogging.InitZeroLog()
	cfg := config.Load()
	log.Info().
		Str("fashion", cfg.Fashion).
		Str("toys", cfg.Toys).
		Str("hotDeals", cfg.HotDeals).
		Str("checkout", cfg.Checkout).
		Str("inventory", cfg.Inventory).
		Msg("Starting gateway")

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           newMux(cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("Gateway stopped")
		}
	}()
	log.Info().Str("port", cfg.Port).Msg("Gateway running")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}

func newMux(cfg config.Config) *http.ServeMux {
	mux := http.NewServeMux()

	productService := products.NewService(cfg.Fashion, cfg.Toys, cfg.HotDeals)
	productService.Register(mux)
	proxy.New("/checkout", cfg.Checkout).Register(mux)
	proxy.New("/inventory", cfg.Inventory).Register(mux)
	health.New(cfg).Register(mux)
	dns.New().Register(mux)

	// The probe and metrics paths of the Java gateway, so the chart's probes fit either.
	up := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"UP"}`))
	}
	mux.HandleFunc("GET /actuator/health/liveness", up)
	mux.HandleFunc("GET /actuator/health/readiness", up)
	mux.HandleFunc("GET /actuator/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":     "UP",
			"components": map[string]any{"circuitBreakers": productService.BreakerStates()},
		})
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.Handle("GET /actuator/prometheus", promhttp.Handler())

	// The shopping UI. The file server answers / with index.html itself, and
	// redirects /index.html to /, so / must not redirect to /index.html.
	mux.Handle("/", http.FileServer(http.Dir(cfg.StaticDir)))
	return mux
}
