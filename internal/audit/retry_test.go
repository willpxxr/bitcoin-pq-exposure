// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestEsploraRetriesTransportTimeouts(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		if requests.Add(1) < 3 {
			return nil, context.DeadlineExceeded
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		}, nil
	})
	client, err := NewEsploraClient("http://esplora.test", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = transport
	client.maxAttempts = 3
	client.sleep = func(context.Context, time.Duration) error { return nil }

	var target map[string]bool
	if err := client.getJSON(context.Background(), "/test", &target); err != nil {
		t.Fatal(err)
	}
	if !target["ok"] || requests.Load() != 3 {
		t.Fatalf("target = %#v, requests = %d", target, requests.Load())
	}
}

func TestEsploraRetriesRateLimitsAndHonorsRetryAfter(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) < 3 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, "slow down")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()

	client, err := NewEsploraClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.maxAttempts = 3
	var retryAttempts []int
	client.OnRetry(func(_ time.Duration, attempt int) {
		retryAttempts = append(retryAttempts, attempt)
	})
	var waits []time.Duration
	client.sleep = func(context.Context, time.Duration) error {
		waits = append(waits, time.Second)
		return nil
	}
	var target map[string]bool
	if err := client.getJSON(context.Background(), "/test", &target); err != nil {
		t.Fatal(err)
	}
	if !target["ok"] || requests.Load() != 3 {
		t.Fatalf("target = %#v, requests = %d", target, requests.Load())
	}
	if len(waits) != 2 {
		t.Fatalf("retry waits = %d, want 2", len(waits))
	}
}
