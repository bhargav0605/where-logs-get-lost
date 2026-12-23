package main

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"time"
)

// Each role serves one route.
var routes = map[string]string{
	"order":     "/order",
	"payment":   "/pay",
	"inventory": "/reserve",
}

type config struct {
	Role        string
	Path        string
	Port        string
	NextURL     string
	NextTimeout time.Duration
	ErrorRate   float64
	SlowRate    float64
	TrafficRPS  float64
	LogLevel    slog.Level
	Pod         string
	Zone        string
}

func loadConfig() (config, error) {
	cfg := config{
		Role:    env("ROLE", "order"),
		Port:    env("PORT", "8080"),
		NextURL: os.Getenv("NEXT_URL"),
		Pod:     env("POD_NAME", "local"),
		Zone:    env("ZONE", "local"),
	}

	path, ok := routes[cfg.Role]
	if !ok {
		return cfg, fmt.Errorf("ROLE %q must be order, payment or inventory", cfg.Role)
	}
	cfg.Path = path

	if cfg.NextURL != "" {
		u, err := url.Parse(cfg.NextURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return cfg, fmt.Errorf("NEXT_URL %q is not a valid URL", cfg.NextURL)
		}
	}

	var err error
	if cfg.NextTimeout, err = time.ParseDuration(env("NEXT_TIMEOUT", "2s")); err != nil || cfg.NextTimeout <= 0 {
		return cfg, fmt.Errorf("NEXT_TIMEOUT must be a positive duration")
	}
	if cfg.ErrorRate, err = envFloat("ERROR_RATE", 0.05, 1); err != nil {
		return cfg, err
	}
	if cfg.SlowRate, err = envFloat("SLOW_RATE", 0.10, 1); err != nil {
		return cfg, err
	}
	if cfg.TrafficRPS, err = envFloat("TRAFFIC_RPS", 0, 100); err != nil {
		return cfg, err
	}
	if err = cfg.LogLevel.UnmarshalText([]byte(env("LOG_LEVEL", "info"))); err != nil {
		return cfg, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envFloat(key string, fallback, max float64) (float64, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || !(v >= 0 && v <= max) {
		return 0, fmt.Errorf("%s must be a number from 0 to %g", key, max)
	}
	return v, nil
}
