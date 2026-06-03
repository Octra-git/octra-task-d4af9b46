// Package config loads the proxy configuration from the environment.
//
// Every value has a sane default so the proxy runs out of the box with no
// setup, while still being configurable for production deployments.
package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds the runtime configuration for the proxy server.
type Config struct {
	// Addr is the address the proxy listens on, e.g. ":8080".
	Addr string
	// ReadHeaderTimeout bounds how long the server waits for request headers.
	// It guards against slow-client (Slowloris) attacks. Full request/response
	// read+write timeouts are intentionally left unset so long-lived CONNECT
	// tunnels and streamed responses are not cut off mid-flight.
	ReadHeaderTimeout time.Duration
	// IdleTimeout is the maximum time to wait for the next request on a
	// keep-alive connection.
	IdleTimeout time.Duration
	// DialTimeout bounds how long the proxy waits when connecting upstream.
	DialTimeout time.Duration
	// ShutdownTimeout bounds graceful shutdown.
	ShutdownTimeout time.Duration
}

// Load builds a Config from environment variables, falling back to defaults.
func Load() *Config {
	return &Config{
		Addr:              getEnv("PROXY_ADDR", ":8080"),
		ReadHeaderTimeout: getDuration("PROXY_READ_HEADER_TIMEOUT", 10*time.Second),
		IdleTimeout:       getDuration("PROXY_IDLE_TIMEOUT", 90*time.Second),
		DialTimeout:       getDuration("PROXY_DIAL_TIMEOUT", 10*time.Second),
		ShutdownTimeout:   getDuration("PROXY_SHUTDOWN_TIMEOUT", 10*time.Second),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	// Accept either a Go duration string ("30s") or a bare number of seconds.
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(secs) * time.Second
	}
	return fallback
}
