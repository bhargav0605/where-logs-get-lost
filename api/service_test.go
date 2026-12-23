package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func startService(t *testing.T, logs io.Writer, cfg config) *httptest.Server {
	t.Helper()
	cfg.Path = routes[cfg.Role]
	if cfg.NextTimeout == 0 {
		cfg.NextTimeout = 2 * time.Second
	}
	srv := httptest.NewServer(newService(cfg, newLogger(logs, cfg)).routes())
	t.Cleanup(srv.Close)
	return srv
}

func post(t *testing.T, url, body string) int {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var line map[string]any
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("not JSON: %q", raw)
		}
		lines = append(lines, line)
	}
	return lines
}

const validOrder = `{"order_id":"a1","item":"laptop","quantity":1}`

func TestOneRequestSharesOneTrace(t *testing.T) {
	cleanup, err := setupTelemetry(context.Background(), config{Role: "order"}, newLogger(io.Discard, config{}))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup(context.Background())

	var orderLogs, paymentLogs, inventoryLogs bytes.Buffer
	inventory := startService(t, &inventoryLogs, config{Role: "inventory"})
	payment := startService(t, &paymentLogs, config{Role: "payment", NextURL: inventory.URL + "/reserve"})
	order := startService(t, &orderLogs, config{Role: "order", NextURL: payment.URL + "/pay"})

	if got := post(t, order.URL+"/order", validOrder); got != http.StatusOK {
		t.Fatalf("status = %d, want 200", got)
	}

	want := logLines(t, &orderLogs)[0]["trace_id"]
	if want == nil {
		t.Fatal("trace_id is missing")
	}
	for name, buf := range map[string]*bytes.Buffer{"payment": &paymentLogs, "inventory": &inventoryLogs} {
		if got := logLines(t, buf)[0]["trace_id"]; got != want {
			t.Errorf("%s trace_id = %v, want %v", name, got, want)
		}
	}
}

func TestFailures(t *testing.T) {
	failing := startService(t, io.Discard, config{Role: "inventory", ErrorRate: 1})
	slow := startService(t, io.Discard, config{Role: "inventory", SlowRate: 1})

	tests := []struct {
		name string
		cfg  config
		body string
		want int
	}{
		{"own failure", config{Role: "order", ErrorRate: 1}, validOrder, http.StatusInternalServerError},
		{"next service fails", config{Role: "order", NextURL: failing.URL + "/reserve"}, validOrder, http.StatusBadGateway},
		{"next service is slow", config{Role: "order", NextURL: slow.URL + "/reserve", NextTimeout: 50 * time.Millisecond}, validOrder, http.StatusGatewayTimeout},
		{"next service is down", config{Role: "order", NextURL: "http://127.0.0.1:1/reserve"}, validOrder, http.StatusBadGateway},
		{"broken JSON", config{Role: "order"}, `{`, http.StatusBadRequest},
		{"no item", config{Role: "order"}, `{"quantity":1}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := startService(t, io.Discard, tt.cfg)
			if got := post(t, srv.URL+"/order", tt.body); got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLogSequenceHasNoGaps(t *testing.T) {
	const n = 500
	var buf bytes.Buffer
	log := newLogger(&buf, config{Role: "order"})

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() { log.With("k", "v").Info("line") })
	}
	wg.Wait()

	seen := map[float64]bool{}
	for _, line := range logLines(t, &buf) {
		seen[line["seq"].(float64)] = true
	}
	for i := 1; i <= n; i++ {
		if !seen[float64(i)] {
			t.Fatalf("seq %d is missing", i)
		}
	}
}

func TestLoadConfigRejectsBadValues(t *testing.T) {
	for key, value := range map[string]string{
		"ROLE": "shipping", "NEXT_URL": "payment:8080", "NEXT_TIMEOUT": "0s",
		"ERROR_RATE": "2", "SLOW_RATE": "NaN", "TRAFFIC_RPS": "-1", "LOG_LEVEL": "loud",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if _, err := loadConfig(); err == nil {
				t.Errorf("%s=%s was accepted", key, value)
			}
		})
	}
}
