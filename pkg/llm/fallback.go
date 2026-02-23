package llm

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
)

// FallbackClient wraps two LLM clients: a primary and a secondary (fallback).
// If the primary client fails (e.g., due to 503 errors, rate limits, or timeouts),
// it automatically attempts the request using the secondary client.
type FallbackClient struct {
	primary   Client
	secondary Client

	// metric counters for observability
	primaryFails   int64
	secondaryFails int64
}

// NewFallbackClient creates a new FallbackClient.
func NewFallbackClient(primary, secondary Client) Client {
	if primary == nil {
		return secondary
	}
	if secondary == nil {
		return primary
	}
	return &FallbackClient{
		primary:   primary,
		secondary: secondary,
	}
}

// Generate implements the Client interface by trying primary, then secondary.
func (f *FallbackClient) Generate(ctx context.Context, req *Request) (*Response, error) {
	resp, err := f.primary.Generate(ctx, req)
	if err == nil {
		return resp, nil
	}

	atomic.AddInt64(&f.primaryFails, 1)
	slog.Warn("Primary LLM Generate failed, switching to fallback",
		"primary_provider", f.primary.Provider(),
		"fallback_provider", f.secondary.Provider(),
		"error", err,
	)

	resp, fallbackErr := f.secondary.Generate(ctx, req)
	if fallbackErr != nil {
		atomic.AddInt64(&f.secondaryFails, 1)
		slog.Error("Fallback LLM Generate also failed",
			"primary_err", err,
			"fallback_err", fallbackErr,
		)
		// Return the original primary error to maintain deterministic upper layer handling when completely out of alternatives
		return nil, fmt.Errorf("primary error: %v, fallback error: %v", err, fallbackErr)
	}

	return resp, nil
}

// GenerateJSON implements the Client interface for structured JSON output.
func (f *FallbackClient) GenerateJSON(ctx context.Context, req *Request, out any) error {
	err := f.primary.GenerateJSON(ctx, req, out)
	if err == nil {
		return nil
	}

	atomic.AddInt64(&f.primaryFails, 1)
	slog.Warn("Primary LLM GenerateJSON failed, switching to fallback",
		"primary_provider", f.primary.Provider(),
		"fallback_provider", f.secondary.Provider(),
		"error", err,
	)

	fallbackErr := f.secondary.GenerateJSON(ctx, req, out)
	if fallbackErr != nil {
		atomic.AddInt64(&f.secondaryFails, 1)
		slog.Error("Fallback LLM GenerateJSON also failed",
			"primary_err", err,
			"fallback_err", fallbackErr,
		)
		return fmt.Errorf("primary error: %v, fallback error: %v", err, fallbackErr)
	}

	return nil
}

// Provider reports "fallback_proxy" alongside underlying active states.
func (f *FallbackClient) Provider() Provider {
	return Provider(fmt.Sprintf("%s(primary)+%s(fallback)", f.primary.Provider(), f.secondary.Provider()))
}

// Close releases resources for both sub-clients.
func (f *FallbackClient) Close() error {
	pErr := f.primary.Close()
	sErr := f.secondary.Close()
	if pErr != nil || sErr != nil {
		return fmt.Errorf("close errors - primary: %v, secondary: %v", pErr, sErr)
	}
	return nil
}
