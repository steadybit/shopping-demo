/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steadybit/shopping-demo/gateway-go/config"
)

func TestProxyStripsThePrefixAndForwardsMethodBodyAndQuery(t *testing.T) {
	var gotMethod, gotPath, gotQuery, gotBody, gotHeader string
	checkout := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotHeader = r.Header.Get("X-Test")
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer checkout.Close()

	mux := newMux(config.Config{Checkout: checkout.URL + "/checkout", StaticDir: t.TempDir()})
	req := httptest.NewRequest(http.MethodPost, "/checkout/direct?x=1", strings.NewReader(`{"id":"c"}`))
	req.Header.Set("X-Test", "forwarded")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted || rec.Body.String() != `{"ok":true}` || rec.Header().Get("X-Upstream") != "yes" {
		t.Fatalf("unexpected answer %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	if gotMethod != http.MethodPost || gotPath != "/checkout/direct" || gotQuery != "x=1" || gotBody != `{"id":"c"}` || gotHeader != "forwarded" {
		t.Fatalf("unexpected forwarded request %s %s ?%s %q %q", gotMethod, gotPath, gotQuery, gotBody, gotHeader)
	}
}

func TestProxyToAServiceThatIsNotDeployed(t *testing.T) {
	mux := newMux(config.Config{StaticDir: t.TempDir()})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/checkout/direct", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}

func TestHealthLeavesOutWhatIsNotDeployed(t *testing.T) {
	toys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError) // an error answer still means the service is up
	}))
	defer toys.Close()
	mux := newMux(config.Config{
		Toys:      toys.URL,
		Inventory: "http://127.0.0.1:1/inventory",
		Health:    []config.TCPDependency{{Name: "orders", Host: "127.0.0.1", Port: 1}},
		StaticDir: t.TempDir(),
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health/dependencies", nil))

	var got map[string]struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"gateway": "UP", "toys-bestseller": "UP", "inventory": "DOWN", "orders": "DOWN"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %s", want, rec.Body.String())
	}
	for k, v := range want {
		if got[k].Status != v {
			t.Errorf("%s: expected %s, got %s", k, v, got[k].Status)
		}
	}
	if !strings.HasPrefix(rec.Body.String(), `{"gateway":`) || strings.Index(rec.Body.String(), "toys") > strings.Index(rec.Body.String(), "orders") {
		t.Errorf("keys out of order: %s", rec.Body.String())
	}
}

func TestServesTheUIAtTheRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>shop</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := newMux(config.Config{StaticDir: dir})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "shop") {
		t.Fatalf("expected the UI, got %d %q", rec.Code, rec.Body.String())
	}
}

func TestProbes(t *testing.T) {
	mux := newMux(config.Config{StaticDir: t.TempDir()})
	for _, p := range []string{"/actuator/health/liveness", "/actuator/health/readiness", "/actuator/health", "/metrics"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestEmptyEndpointDisablesACategory(t *testing.T) {
	t.Setenv("rest.endpoint.fashion", "")
	t.Setenv("REST_ENDPOINT_TOYS", "http://toys:8081/products")
	t.Setenv("HEALTH_ORDERS_HOST", "")
	t.Setenv("HEALTH_ACTIVEMQ_HOST", "activemq")
	c := config.Load()
	if c.Fashion != "" {
		t.Errorf("an empty endpoint must disable fashion, got %q", c.Fashion)
	}
	if c.Toys != "http://toys:8081/products" {
		t.Errorf("toys: %q", c.Toys)
	}
	if c.HotDeals != "http://localhost:8083/products" {
		t.Errorf("an unset endpoint falls back to its default, got %q", c.HotDeals)
	}
	if len(c.Health) != 1 || c.Health[0].Name != "activemq" || c.Health[0].Port != 61613 {
		t.Errorf("health dependencies: %+v", c.Health)
	}
}
