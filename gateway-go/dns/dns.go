/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

// Package dns serves /api/dns/resolve/{hostname}: a lookup that bypasses every
// cache, so a DNS attack shows on each call.
package dns

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"
)

type Result struct {
	Hostname  string   `json:"hostname"`
	Addresses []string `json:"addresses"`
	Error     *string  `json:"error"`
}

type Handler struct {
	resolver *net.Resolver
	limiter  *limiter
}

func New() *Handler {
	// The pure Go resolver asks the name servers of /etc/resolv.conf on every
	// lookup; it keeps no cache.
	return &Handler{
		resolver: &net.Resolver{PreferGo: true},
		limiter:  &limiter{limit: 5, period: time.Second},
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/dns/resolve/{hostname}", h.resolve)
}

func (h *Handler) resolve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !h.limiter.allow(time.Now()) {
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": http.StatusTooManyRequests, "error": "Too Many Requests"})
		return
	}
	hostname := r.PathValue("hostname")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	result := Result{Hostname: hostname, Addresses: []string{}}
	ips, err := h.resolver.LookupIPAddr(ctx, hostname)
	if err != nil {
		msg := err.Error()
		result.Error = &msg
	} else {
		// IPv4 first, like the Java gateway's resolver.
		for _, ip := range ips {
			if ip.IP.To4() != nil {
				result.Addresses = append(result.Addresses, ip.IP.String())
			}
		}
		for _, ip := range ips {
			if ip.IP.To4() == nil {
				result.Addresses = append(result.Addresses, ip.IP.String())
			}
		}
	}
	_ = json.NewEncoder(w).Encode(result)
}

// limiter lets limit calls through per fixed period, and turns away the rest at once.
type limiter struct {
	mu          sync.Mutex
	limit       int
	period      time.Duration
	windowStart time.Time
	used        int
}

func (l *limiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.windowStart) >= l.period {
		l.windowStart = now
		l.used = 0
	}
	if l.used >= l.limit {
		return false
	}
	l.used++
	return true
}
