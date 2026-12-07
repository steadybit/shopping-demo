/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

// Package proxy forwards /checkout/** and /inventory/** to their services.
package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/rs/zerolog/log"
)

// hopByHop headers belong to one connection and are not forwarded.
var hopByHop = map[string]bool{
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
	"Content-Length":      true,
	"Host":                true,
}

// Handler forwards a request below prefix to baseURL, with the prefix stripped:
// /checkout/direct goes to <checkout endpoint>/direct.
type Handler struct {
	prefix  string
	baseURL string
	client  *http.Client
}

func New(prefix, baseURL string) *Handler {
	return &Handler{prefix: prefix, baseURL: baseURL, client: &http.Client{}}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle(h.prefix, h)
	mux.Handle(h.prefix+"/", h)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.baseURL == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": http.StatusServiceUnavailable,
			"error":  strings.TrimPrefix(h.prefix, "/") + " is not deployed",
			"path":   r.URL.Path,
		})
		return
	}

	path := strings.TrimPrefix(r.URL.Path, h.prefix)
	if strings.HasPrefix(path, "/") && strings.HasSuffix(h.baseURL, "/") {
		path = path[1:]
	}
	target := h.baseURL + path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	req.ContentLength = r.ContentLength
	copyHeaders(req.Header, r.Header)

	resp, err := h.client.Do(req)
	if err != nil {
		log.Error().Err(err).Str("target", target).Msg("Proxy request failed")
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		log.Warn().Err(err).Str("target", target).Msg("Failed to copy proxied response")
	}
}

func copyHeaders(dst, src http.Header) {
	for k, values := range src {
		if hopByHop[http.CanonicalHeaderKey(k)] {
			continue
		}
		for _, v := range values {
			dst.Add(k, v)
		}
	}
}
