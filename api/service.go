package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
)

const maxBodyBytes = 1 << 16

var (
	errInternal = errors.New("simulated failure")
	errNext     = errors.New("next service failed")
)

type order struct {
	ID       string `json:"order_id"`
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
}

type service struct {
	cfg    config
	log    *slog.Logger
	client *http.Client
}

func newService(cfg config, log *slog.Logger) *service {
	return &service{
		cfg: cfg,
		log: log,
		client: &http.Client{
			Timeout:   cfg.NextTimeout,
			Transport: otelhttp.NewTransport(http.DefaultTransport),
		},
	}
}

func (s *service) routes() http.Handler {
	mux := http.NewServeMux()
	pattern := "POST " + s.cfg.Path
	mux.Handle(pattern, otelhttp.NewHandler(http.HandlerFunc(s.handle), pattern))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func (s *service) handle(w http.ResponseWriter, r *http.Request) {
	ctx, start := r.Context(), time.Now()

	var o order
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&o); err != nil {
		s.log.WarnContext(ctx, "invalid request body", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if o.Item == "" || o.Quantity < 1 {
		s.log.WarnContext(ctx, "invalid order", "order_id", o.ID, "item", o.Item, "quantity", o.Quantity)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "item and a quantity of at least 1 are required"})
		return
	}
	if o.ID == "" {
		o.ID = newID()
	}

	log := s.log.With("order_id", o.ID)
	log.DebugContext(ctx, "request received", "item", o.Item, "quantity", o.Quantity)

	err := s.work(ctx, log)
	if err == nil && s.cfg.NextURL != "" {
		err = s.callNext(ctx, log, o)
	}
	elapsed := time.Since(start).Milliseconds()

	if err != nil {
		status := statusFor(err)
		trace.SpanFromContext(ctx).RecordError(err)
		log.ErrorContext(ctx, "request failed", "status", status, "duration_ms", elapsed, "error", err)
		writeJSON(w, status, map[string]string{"order_id": o.ID, "error": http.StatusText(status)})
		return
	}

	log.InfoContext(ctx, "request completed", "status", http.StatusOK, "duration_ms", elapsed)
	writeJSON(w, http.StatusOK, map[string]string{"order_id": o.ID, "status": "ok"})
}

// work simulates normal, slow and failing requests.
func (s *service) work(ctx context.Context, log *slog.Logger) error {
	delay := 10*time.Millisecond + rand.N(40*time.Millisecond)
	if rand.Float64() < s.cfg.SlowRate {
		delay = 500*time.Millisecond + rand.N(time.Second)
		log.WarnContext(ctx, "request is slow", "delay_ms", delay.Milliseconds())
	}

	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return ctx.Err()
	}

	if rand.Float64() < s.cfg.ErrorRate {
		return errInternal
	}
	return nil
}

func (s *service) callNext(ctx context.Context, log *slog.Logger, o order) error {
	log.DebugContext(ctx, "calling next service", "url", s.cfg.NextURL)

	resp, err := postJSON(ctx, s.client, s.cfg.NextURL, o)
	if err != nil {
		return fmt.Errorf("%w: %w", errNext, err)
	}
	defer drain(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s returned %d", errNext, s.cfg.NextURL, resp.StatusCode)
	}
	return nil
}

func statusFor(err error) int {
	var timeout interface{ Timeout() bool }
	switch {
	case errors.As(err, &timeout) && timeout.Timeout():
		return http.StatusGatewayTimeout
	case errors.Is(err, errNext):
		return http.StatusBadGateway
	case errors.Is(err, context.Canceled):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func postJSON(ctx context.Context, client *http.Client, url string, body any) (*http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return client.Do(req)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

// drain lets the connection be reused.
func drain(body io.ReadCloser) {
	io.Copy(io.Discard, io.LimitReader(body, maxBodyBytes))
	body.Close()
}
