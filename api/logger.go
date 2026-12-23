package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"sync/atomic"

	"go.opentelemetry.io/otel/trace"
)

// logHandler adds a sequence number and trace IDs to every line.
type logHandler struct {
	slog.Handler
	seq *atomic.Uint64
}

func newLogger(w io.Writer, cfg config) *slog.Logger {
	h := logHandler{
		Handler: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: cfg.LogLevel}),
		seq:     new(atomic.Uint64),
	}
	return slog.New(h).With(
		"service", cfg.Role,
		"zone", cfg.Zone,
		"pod", cfg.Pod,
		"run_id", newID(), // seq restarts from 1 with each run
	)
}

func (h logHandler) Handle(ctx context.Context, r slog.Record) error {
	r = r.Clone()
	r.AddAttrs(slog.Uint64("seq", h.seq.Add(1)))
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, r)
}

func (h logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logHandler{Handler: h.Handler.WithAttrs(attrs), seq: h.seq}
}

func (h logHandler) WithGroup(name string) slog.Handler {
	return logHandler{Handler: h.Handler.WithGroup(name), seq: h.seq}
}

func newID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}
