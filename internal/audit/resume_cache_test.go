// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestEsploraResumeCacheSkipsCompletedRequests(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cached":true}`))
	}))
	defer server.Close()

	path := filepath.Join(t.TempDir(), "nested", "responses.json")
	first, err := NewEsploraClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.EnableResumeCache(path); err != nil {
		t.Fatal(err)
	}
	var result map[string]bool
	if err := first.getJSON(context.Background(), "/test", &result); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("cache permissions = %o, want 600", info.Mode().Perm())
	}

	second, err := NewEsploraClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.EnableResumeCache(path); err != nil {
		t.Fatal(err)
	}
	result = nil
	if err := second.getJSON(context.Background(), "/test", &result); err != nil {
		t.Fatal(err)
	}
	if !result["cached"] || requests.Load() != 1 {
		t.Fatalf("result = %#v, network requests = %d, want cached result and 1 request", result, requests.Load())
	}
	if err := second.CompleteResumeCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("resume cache still exists after Discard: %v", err)
	}
}

func TestCompleteScanRetainsConfirmedHistory(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "responses.json")
	cache, err := OpenResumeCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Put("https://example/address/a/utxo", []byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	if err := cache.Put("https://example/address/a/txs/chain/abc", []byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	if err := cache.CompleteScan(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Get("https://example/address/a/txs/chain/abc", 0); !ok {
		t.Fatal("confirmed chain history was not retained")
	}
	if _, ok := cache.Get("https://example/address/a/utxo", recentResponseMaxAge); ok {
		t.Fatal("recent UTXO snapshot was not removed")
	}
}

func TestResumeCacheExpires(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "responses.json")
	cache, err := OpenResumeCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Put("key", []byte(`{"value":1}`)); err != nil {
		t.Fatal(err)
	}
	entry := cache.entries["key"]
	entry.FetchedAt = time.Now().Add(-recentResponseMaxAge - time.Minute)
	cache.entries["key"] = entry
	if err := cache.save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenResumeCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.Get("key", recentResponseMaxAge); ok {
		t.Fatal("expired response was returned from resume cache")
	}
	var decoded resumeCacheDocument
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(contents, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Version != 1 {
		t.Fatalf("cache version = %d, want 1", decoded.Version)
	}
}
