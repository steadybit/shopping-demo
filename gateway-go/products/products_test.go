/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

package products

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func upstream(t *testing.T, body string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func failing(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(s.Close)
	return s
}

func get(t *testing.T, s *Service, path string) (int, map[string]json.RawMessage) {
	t.Helper()
	mux := http.NewServeMux()
	s.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]json.RawMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

const toysJSON = `[{"id":"1","name":"Steadybit Stickers","category":"TOYS","imageId":"sticker","price":0.99,"availability":"AVAILABLE"}]`

func TestDisabledCategoriesAreEmptyListsOnEveryEndpoint(t *testing.T) {
	toys := upstream(t, toysJSON)
	s := NewService("", toys.URL, "")
	for _, path := range []string{"/products", "/products/exception", "/products/timeout", "/products/retry",
		"/products/circuitbreaker", "/products/cb", "/products/v2", "/products/parallel"} {
		code, body := get(t, s, path)
		if code != http.StatusOK {
			t.Fatalf("%s: status %d", path, code)
		}
		if string(body["fashion"]) != "[]" || string(body["hotDeals"]) != "[]" {
			t.Errorf("%s: disabled categories must be [], got fashion=%s hotDeals=%s", path, body["fashion"], body["hotDeals"])
		}
		var products []map[string]any
		if err := json.Unmarshal(body["toys"], &products); err != nil || len(products) != 1 || products[0]["name"] != "Steadybit Stickers" {
			t.Errorf("%s: toys not passed through: %s", path, body["toys"])
		}
	}
}

func TestBasicFailsWhenACategoryFails(t *testing.T) {
	var calls atomic.Int32
	s := NewService(failing(t, &calls).URL, upstream(t, toysJSON).URL, "")
	if code, _ := get(t, s, "/products"); code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", code)
	}
	if code, _ := get(t, s, "/products/parallel"); code != http.StatusInternalServerError {
		t.Fatalf("parallel: expected 500, got %d", code)
	}
}

func TestFallbacksLeaveTheFailingCategoryEmpty(t *testing.T) {
	var calls atomic.Int32
	s := NewService(failing(t, &calls).URL, upstream(t, toysJSON).URL, "")
	s.retryWait = time.Millisecond
	for _, path := range []string{"/products/exception", "/products/timeout", "/products/retry", "/products/circuitbreaker"} {
		code, body := get(t, s, path)
		if code != http.StatusOK || string(body["fashion"]) != "[]" {
			t.Errorf("%s: expected 200 with empty fashion, got %d %s", path, code, body["fashion"])
		}
	}
}

func TestRetryTriesThreeTimes(t *testing.T) {
	var calls atomic.Int32
	s := NewService(failing(t, &calls).URL, "", "")
	s.retryWait = time.Millisecond
	get(t, s, "/products/retry")
	if got := calls.Load(); got != 3 {
		t.Fatalf("expected 3 attempts, got %d", got)
	}
}

func TestTimeoutGivesUpAfterTwoSeconds(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	s := NewService(slow.URL, "", "")
	start := time.Now()
	code, body := get(t, s, "/products/timeout")
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("took %s", elapsed)
	}
	if code != http.StatusOK || string(body["fashion"]) != "[]" {
		t.Fatalf("expected 200 with empty fashion, got %d %s", code, body["fashion"])
	}
}

func TestCircuitBreakerMakesASingleAttempt(t *testing.T) {
	var calls atomic.Int32
	s := NewService(failing(t, &calls).URL, "", "")
	get(t, s, "/products/circuitbreaker")
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 attempt, like the Java gateway, got %d", got)
	}
}

func TestTimeoutIsPerStepNotForTheWholeCall(t *testing.T) {
	// Headers after 1.5s, body 1s later: under 2s for each step, 2.5s in all.
	slowBody := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(1500 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(time.Second)
		_, _ = w.Write([]byte(toysJSON))
	}))
	defer slowBody.Close()
	s := NewService("", slowBody.URL, "")
	_, body := get(t, s, "/products/timeout")
	if string(body["toys"]) == "[]" {
		t.Fatalf("a call within the connect and read timeouts must not be cut off")
	}
}

func TestCircuitBreakerStopsCallingAFailingCategory(t *testing.T) {
	var calls atomic.Int32
	s := NewService(failing(t, &calls).URL, "", "")
	for i := 0; i < 9; i++ {
		get(t, s, "/products/circuitbreaker")
	}
	if s.fashion.breaker.State() != "CLOSED" {
		t.Fatalf("9 failed requests must not open the breaker yet")
	}
	get(t, s, "/products/circuitbreaker")
	if s.fashion.breaker.State() != "OPEN" {
		t.Fatalf("breaker should be open, is %s", s.fashion.breaker.State())
	}
	before := calls.Load()
	get(t, s, "/products/circuitbreaker")
	if calls.Load() != before {
		t.Fatalf("an open breaker must not call the service")
	}
}
