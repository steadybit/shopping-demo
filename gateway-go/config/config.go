/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

// Package config reads the gateway's settings from the environment, under the
// same names the Java gateway reads them, so the Helm chart sets either one alike.
package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port string
	// StaticDir holds the shopping UI, served for every path no handler claims.
	StaticDir string

	// An empty endpoint means the service is not deployed: the gateway leaves
	// its category empty and leaves it out of the health overview.
	Fashion   string
	Toys      string
	HotDeals  string
	Checkout  string
	Inventory string

	Health []TCPDependency
}

// TCPDependency is a dependency the health overview checks by opening a TCP connection.
type TCPDependency struct {
	Name string
	Host string
	Port int
}

func Load() Config {
	c := Config{
		Port:      lookup("8080", "SERVER_PORT", "server.port"),
		StaticDir: lookup("/app/static", "STATIC_DIR"),
		Fashion:   endpoint("fashion", "http://localhost:8082/products"),
		Toys:      endpoint("toys", "http://localhost:8081/products"),
		HotDeals:  endpoint("hotdeals", "http://localhost:8083/products"),
		Checkout:  endpoint("checkout", "http://localhost:8085/checkout"),
		Inventory: endpoint("inventory", "http://localhost:8084/inventory"),
	}
	// Orders is checked unless switched off with an empty host, like in the Java
	// gateway; the others only once a host is set.
	for _, d := range []struct {
		name, defaultHost string
		defaultPort       int
	}{
		{"orders", "orders", 8086},
		{"notification", "", 8087},
		{"activemq", "", 61613},
		{"redis", "", 6379},
		{"kafka", "", 9092},
		{"rabbitmq", "", 5672},
	} {
		key := strings.ToUpper(d.name)
		host := lookup(d.defaultHost, "HEALTH_"+key+"_HOST", "health."+d.name+".host")
		if host == "" {
			continue
		}
		port, err := strconv.Atoi(lookup(strconv.Itoa(d.defaultPort), "HEALTH_"+key+"_PORT", "health."+d.name+".port"))
		if err != nil {
			port = d.defaultPort
		}
		c.Health = append(c.Health, TCPDependency{Name: d.name, Host: host, Port: port})
	}
	return c
}

// endpoint reads rest.endpoint.<name>, which the chart sets with dots in the
// name, or its upper-case form. A variable that is set but empty disables the
// endpoint; only an unset one falls back to the default.
func endpoint(name, def string) string {
	return strings.TrimSpace(lookup(def, "REST_ENDPOINT_"+strings.ToUpper(name), "rest.endpoint."+name))
}

func lookup(def string, keys ...string) string {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			return v
		}
	}
	return def
}
