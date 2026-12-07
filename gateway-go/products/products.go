/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

// Package products aggregates the product categories behind /products, with the
// same resilience strategies, one per endpoint, as the Java gateway.
package products

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

// Products is the aggregated answer. Products are passed through as the
// category services return them. A category is never null: the UI expects a list.
type Products struct {
	HotDeals []json.RawMessage `json:"hotDeals"`
	Fashion  []json.RawMessage `json:"fashion"`
	Toys     []json.RawMessage `json:"toys"`
}

type category struct {
	name string
	// url is empty when the category's service is not deployed.
	url     string
	breaker *CircuitBreaker
}

type Service struct {
	fashion, toys, hotDeals category

	// noTimeout waits as long as the upstream takes, like the Java gateway's
	// plain RestClient: a slow category makes /products slow.
	noTimeout *http.Client
	// withTimeout gives up after 2s to connect or 2s waiting for the answer, like
	// the Java gateway's separate connect and read timeouts - not after 2s in all.
	withTimeout *http.Client
	// parallel is the reactive WebClient's counterpart.
	parallel *http.Client

	retryAttempts int
	retryWait     time.Duration
}

func NewService(fashionURL, toysURL, hotDealsURL string) *Service {
	return &Service{
		fashion:       category{name: "fashion", url: fashionURL, breaker: NewCircuitBreaker()},
		toys:          category{name: "toys", url: toysURL, breaker: NewCircuitBreaker()},
		hotDeals:      category{name: "hotdeals", url: hotDealsURL, breaker: NewCircuitBreaker()},
		noTimeout:     &http.Client{},
		withTimeout:   timeoutClient(2 * time.Second),
		parallel:      &http.Client{Timeout: 30 * time.Second},
		retryAttempts: 3,
		retryWait:     500 * time.Millisecond,
	}
}

func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /products", s.handle(s.basic))
	mux.HandleFunc("GET /products/exception", s.handle(s.exception))
	mux.HandleFunc("GET /products/timeout", s.handle(s.timeout))
	mux.HandleFunc("GET /products/retry", s.handle(s.retry))
	for _, p := range []string{"/products/circuitbreaker", "/products/cb", "/products/v2"} {
		mux.HandleFunc("GET "+p, s.handle(s.circuitBreaker))
	}
	mux.HandleFunc("GET /products/parallel", s.handle(s.parallelFetch))
}

// BreakerStates reports the state of each category's circuit breaker.
func (s *Service) BreakerStates() map[string]string {
	return map[string]string{
		s.fashion.name:  s.fashion.breaker.State(),
		s.toys.name:     s.toys.breaker.State(),
		s.hotDeals.name: s.hotDeals.breaker.State(),
	}
}

type strategy func(ctx context.Context) (Products, error)

func (s *Service) handle(fetch strategy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		products, err := fetch(r.Context())
		if err != nil {
			log.Error().Err(err).Str("path", r.URL.Path).Msg("Failed to fetch products")
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
				"status":    http.StatusInternalServerError,
				"error":     "Internal Server Error",
				"path":      r.URL.Path,
			})
			return
		}
		writeJSON(w, http.StatusOK, products)
	}
}

// basic: no timeout, no fallback. A failing category fails the whole request.
func (s *Service) basic(ctx context.Context) (Products, error) {
	var p Products
	var err error
	if p.Fashion, err = s.get(ctx, s.noTimeout, s.fashion); err != nil {
		return Products{}, err
	}
	if p.Toys, err = s.get(ctx, s.noTimeout, s.toys); err != nil {
		return Products{}, err
	}
	if p.HotDeals, err = s.get(ctx, s.noTimeout, s.hotDeals); err != nil {
		return Products{}, err
	}
	return p, nil
}

// exception: no timeout, a failing category is left empty.
func (s *Service) exception(ctx context.Context) (Products, error) {
	return Products{
		Fashion:  s.getOrEmpty(ctx, s.noTimeout, s.fashion),
		Toys:     s.getOrEmpty(ctx, s.noTimeout, s.toys),
		HotDeals: s.getOrEmpty(ctx, s.noTimeout, s.hotDeals),
	}, nil
}

// timeout: a category that fails or takes longer than 2s is left empty.
func (s *Service) timeout(ctx context.Context) (Products, error) {
	return Products{
		Fashion:  s.getOrEmpty(ctx, s.withTimeout, s.fashion),
		Toys:     s.getOrEmpty(ctx, s.withTimeout, s.toys),
		HotDeals: s.getOrEmpty(ctx, s.withTimeout, s.hotDeals),
	}, nil
}

// retry: like timeout, with up to 3 attempts 500ms apart.
func (s *Service) retry(ctx context.Context) (Products, error) {
	return Products{
		Fashion:  s.withRetry(ctx, s.fashion),
		Toys:     s.withRetry(ctx, s.toys),
		HotDeals: s.withRetry(ctx, s.hotDeals),
	}, nil
}

// circuitBreaker: one attempt with a 2s timeout, through the category's circuit
// breaker; a failure or an open breaker answers empty. No retries: in the Java
// gateway @Retry wraps @CircuitBreaker, whose fallback turns every failure into
// an empty list, so the retry never sees one.
func (s *Service) circuitBreaker(ctx context.Context) (Products, error) {
	return Products{
		Fashion:  s.withBreaker(ctx, s.fashion),
		Toys:     s.withBreaker(ctx, s.toys),
		HotDeals: s.withBreaker(ctx, s.hotDeals),
	}, nil
}

// parallelFetch: all categories at once, no fallback.
func (s *Service) parallelFetch(ctx context.Context) (Products, error) {
	var wg sync.WaitGroup
	var p Products
	errs := make([]error, 3)
	targets := []struct {
		c   category
		dst *[]json.RawMessage
	}{{s.hotDeals, &p.HotDeals}, {s.fashion, &p.Fashion}, {s.toys, &p.Toys}}
	for i, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			*t.dst, errs[i] = s.get(ctx, s.parallel, t.c)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return Products{}, err
		}
	}
	return p, nil
}

func (s *Service) withBreaker(ctx context.Context, c category) []json.RawMessage {
	if c.url == "" {
		return empty()
	}
	permit, ok := c.breaker.Allow()
	if !ok {
		log.Info().Str("category", c.name).Msg("Circuit breaker open, falling back to no products")
		return empty()
	}
	products, err := s.get(ctx, s.withTimeout, c)
	if err != nil && errors.Is(err, context.Canceled) {
		// The client gave up, which says nothing about the service.
		c.breaker.Release(permit)
		return empty()
	}
	c.breaker.Record(permit, err != nil)
	if err != nil {
		log.Info().Str("category", c.name).Err(err).Msg("Circuit breaker fallback, no products")
		return empty()
	}
	return products
}

func (s *Service) withRetry(ctx context.Context, c category) []json.RawMessage {
	if c.url == "" {
		return empty()
	}
	var lastErr error
	for attempt := 1; attempt <= s.retryAttempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return empty()
			case <-time.After(s.retryWait):
			}
		}
		products, err := s.get(ctx, s.withTimeout, c)
		if err == nil {
			return products
		}
		lastErr = err
	}
	log.Info().Str("category", c.name).Err(lastErr).Msg("Retries exhausted, falling back to no products")
	return empty()
}

func (s *Service) getOrEmpty(ctx context.Context, client *http.Client, c category) []json.RawMessage {
	products, err := s.get(ctx, client, c)
	if err != nil {
		log.Error().Err(err).Str("category", c.name).Msg("Failed to fetch products")
		return empty()
	}
	return products
}

func (s *Service) get(ctx context.Context, client *http.Client, c category) ([]json.RawMessage, error) {
	if c.url == "" {
		return empty(), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("%s: %s answered %d", c.name, c.url, resp.StatusCode)
	}
	var products []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&products); err != nil {
		return nil, fmt.Errorf("%s: decoding the answer of %s: %w", c.name, c.url, err)
	}
	if products == nil {
		return empty(), nil
	}
	return products, nil
}

func timeoutClient(d time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: d, KeepAlive: 30 * time.Second}).DialContext
	transport.ResponseHeaderTimeout = d
	return &http.Client{Transport: transport}
}

func empty() []json.RawMessage {
	return []json.RawMessage{}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Warn().Err(err).Msg("Failed to write response")
	}
}
