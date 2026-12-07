/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

// Package health serves /api/health/dependencies, the health of every deployed
// component, which the UI's architecture overview draws.
package health

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/steadybit/shopping-demo/gateway-go/config"
)

type DependencyStatus struct {
	Status string  `json:"status"`
	URL    string  `json:"url"`
	Error  *string `json:"error"`
}

type check struct {
	name string
	run  func() DependencyStatus
}

type Handler struct {
	checks []check
}

const checkTimeout = 500 * time.Millisecond

// order is the order of the answer's keys, the same as the Java gateway's.
var order = []string{"gateway", "fashion-bestseller", "toys-bestseller", "hot-deals",
	"checkout", "inventory", "orders", "notification", "activemq", "redis", "kafka", "rabbitmq"}

func New(c config.Config) *Handler {
	client := &http.Client{Timeout: checkTimeout}
	h := &Handler{}
	// A service without endpoint is not deployed and is left out of the answer.
	for _, d := range []struct{ name, url string }{
		{"fashion-bestseller", c.Fashion},
		{"toys-bestseller", c.Toys},
		{"hot-deals", c.HotDeals},
		{"checkout", c.Checkout},
		{"inventory", c.Inventory},
	} {
		if d.url == "" {
			continue
		}
		url := d.url
		h.checks = append(h.checks, check{d.name, func() DependencyStatus { return checkHTTP(client, url) }})
	}
	for _, d := range c.Health {
		address := net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
		h.checks = append(h.checks, check{d.Name, func() DependencyStatus { return checkTCP(address) }})
	}
	return h
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health/dependencies", h.dependencies)
}

func (h *Handler) dependencies(w http.ResponseWriter, _ *http.Request) {
	results := map[string]DependencyStatus{"gateway": {Status: "UP", URL: "self"}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range h.checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := c.run()
			mu.Lock()
			results[c.name] = s
			mu.Unlock()
		}()
	}
	wg.Wait()

	// encoding/json sorts map keys; write them in the fixed order instead.
	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	for _, name := range order {
		s, ok := results[name]
		if !ok {
			continue
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		key, _ := json.Marshal(name)
		value, _ := json.Marshal(s)
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(buf.Bytes())
}

// checkHTTP counts any HTTP answer as UP, an error status included: the service
// is there. Only no answer at all is DOWN.
func checkHTTP(client *http.Client, url string) DependencyStatus {
	resp, err := client.Get(url)
	if err != nil {
		return down(url, err)
	}
	_ = resp.Body.Close()
	return DependencyStatus{Status: "UP", URL: url}
}

func checkTCP(address string) DependencyStatus {
	conn, err := net.DialTimeout("tcp", address, checkTimeout)
	if err != nil {
		return down(address, err)
	}
	_ = conn.Close()
	return DependencyStatus{Status: "UP", URL: address}
}

func down(url string, err error) DependencyStatus {
	msg := fmt.Sprint(err)
	return DependencyStatus{Status: "DOWN", URL: url, Error: &msg}
}
