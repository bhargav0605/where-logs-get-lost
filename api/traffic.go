package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

var items = []string{"keyboard", "monitor", "headphones", "laptop", "cable"}

// generateTraffic sends orders to this service until ctx is cancelled.
func generateTraffic(ctx context.Context, cfg config, log *slog.Logger) {
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: otelhttp.NewTransport(http.DefaultTransport),
	}
	url := "http://localhost:" + cfg.Port + cfg.Path

	ticker := time.NewTicker(time.Duration(float64(time.Second) / cfg.TrafficRPS))
	defer ticker.Stop()

	var inFlight sync.WaitGroup
	defer inFlight.Wait()

	log.Info("traffic started", "rps", cfg.TrafficRPS)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			inFlight.Add(1)
			go func() {
				defer inFlight.Done()
				o := order{Item: items[rand.IntN(len(items))], Quantity: 1 + rand.IntN(5)}
				resp, err := postJSON(context.WithoutCancel(ctx), client, url, o)
				if err != nil {
					log.Warn("traffic request failed", "error", err)
					return
				}
				drain(resp.Body)
			}()
		}
	}
}
