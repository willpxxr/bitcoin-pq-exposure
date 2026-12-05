// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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
	if !slices.Equal(retryAttempts, []int{2, 3}) {
		t.Fatalf("retry attempts = %v, want [2 3]", retryAttempts)
	}
}

func TestEsploraPoolFailsOverOnTransportError(t *testing.T) {
	t.Parallel()
	var requestedHosts []string
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestedHosts = append(requestedHosts, request.URL.Host)
		if request.URL.Host == "primary.test" {
			return nil, errors.New("dial failed")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		}, nil
	})
	client, err := NewEsploraPool([]string{
		"http://primary.test/api/",
		"http://secondary.test/api",
		"http://primary.test/api",
	}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(client.baseURLs) != 2 {
		t.Fatalf("pool has %d endpoints, want 2 after deduplication", len(client.baseURLs))
	}
	client.http.Transport = transport
	client.maxAttempts = 2
	client.sleep = func(context.Context, time.Duration) error { return nil }
	var failovers []string
	client.OnFailover(func(from, to string) {
		failovers = append(failovers, from+" -> "+to)
	})

	var target map[string]bool
	if err := client.getJSON(context.Background(), "/test", &target); err != nil {
		t.Fatal(err)
	}
	if !target["ok"] {
		t.Fatalf("unsuccessful fallback response: %#v", target)
	}
	// A successful fallback remains active for subsequent logical requests.
	if err := client.getJSON(context.Background(), "/again", &target); err != nil {
		t.Fatal(err)
	}
	wantHosts := []string{"primary.test", "secondary.test", "secondary.test"}
	if !slices.Equal(requestedHosts, wantHosts) {
		t.Fatalf("requested hosts = %v, want %v", requestedHosts, wantHosts)
	}
	if !slices.Equal(failovers, []string{"primary.test -> secondary.test"}) {
		t.Fatalf("failovers = %v", failovers)
	}
}

func TestEsploraPoolSharesRetryBudget(t *testing.T) {
	t.Parallel()
	var requestedHosts []string
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestedHosts = append(requestedHosts, request.URL.Host)
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Status:     "503 Service Unavailable",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("unavailable")),
		}, nil
	})
	client, err := NewEsploraPool([]string{"http://primary.test", "http://secondary.test"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = transport
	client.maxAttempts = 4
	client.sleep = func(context.Context, time.Duration) error { return nil }

	var target map[string]bool
	err = client.getJSON(context.Background(), "/test", &target)
	if err == nil || !strings.Contains(err.Error(), "after 4 attempts") {
		t.Fatalf("error = %v, want shared four-attempt failure", err)
	}
	wantHosts := []string{"primary.test", "secondary.test", "primary.test", "secondary.test"}
	if !slices.Equal(requestedHosts, wantHosts) {
		t.Fatalf("requested hosts = %v, want %v", requestedHosts, wantHosts)
	}
}

func TestEsploraPoolCacheIsIsolatedByProvider(t *testing.T) {
	t.Parallel()
	cache, err := OpenResumeCache(filepath.Join(t.TempDir(), "responses.json"))
	if err != nil {
		t.Fatal(err)
	}
	primary := "http://primary.test/api"
	secondary := "http://secondary.test/api"
	if err := cache.Put(primary+"/test", []byte(`{"source":"primary"}`)); err != nil {
		t.Fatal(err)
	}
	if err := cache.Put(secondary+"/test", []byte(`{"source":"secondary"}`)); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name     string
		urls     []string
		expected string
	}{
		{name: "primary", urls: []string{primary, secondary}, expected: "primary"},
		{name: "secondary", urls: []string{secondary, primary}, expected: "secondary"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, err := NewEsploraPool(test.urls, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			client.resume = cache
			var target map[string]string
			if err := client.getJSON(context.Background(), "/test", &target); err != nil {
				t.Fatal(err)
			}
			if target["source"] != test.expected {
				t.Fatalf("cached source = %q, want %q", target["source"], test.expected)
			}
		})
	}
}

func TestEsploraPoolUsesFallbackCache(t *testing.T) {
	t.Parallel()
	var primaryRequests atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		primaryRequests.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer primary.Close()

	cache, err := OpenResumeCache(filepath.Join(t.TempDir(), "responses.json"))
	if err != nil {
		t.Fatal(err)
	}
	secondary := "http://secondary.test/api"
	if err := cache.Put(secondary+"/test", []byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	client, err := NewEsploraPool([]string{primary.URL, secondary}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.resume = cache
	client.maxAttempts = 2
	client.sleep = func(context.Context, time.Duration) error { return nil }
	var target map[string]bool
	if err := client.getJSON(context.Background(), "/test", &target); err != nil {
		t.Fatal(err)
	}
	if !target["ok"] || primaryRequests.Load() != 1 {
		t.Fatalf("target = %#v, primary requests = %d", target, primaryRequests.Load())
	}
	if _, ok := cache.Get(primary.URL+"/test", recentResponseMaxAge); ok {
		t.Fatal("fallback response was cached under the failed provider")
	}
}
