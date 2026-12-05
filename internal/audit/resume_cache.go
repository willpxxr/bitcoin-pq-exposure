// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const recentResponseMaxAge = 15 * time.Minute

type resumeCacheEntry struct {
	Response  json.RawMessage `json:"response"`
	FetchedAt time.Time       `json:"fetched_at"`
}

type resumeCacheDocument struct {
	Version int                         `json:"version"`
	Entries map[string]resumeCacheEntry `json:"entries"`
}

// ResumeCache stores successful Esplora responses locally for resumption after
// a failed scan and long-lived confirmed-chain history. Complete successful
// scans with CompleteScan.
type ResumeCache struct {
	path    string
	entries map[string]resumeCacheEntry
}

func OpenResumeCache(path string) (*ResumeCache, error) {
	cache := &ResumeCache{path: path, entries: make(map[string]resumeCacheEntry)}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cache, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read resume cache: %w", err)
	}
	var document resumeCacheDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("decode resume cache %q: %w", path, err)
	}
	if document.Version != 1 {
		return nil, fmt.Errorf("unsupported resume cache version %d", document.Version)
	}
	for key, entry := range document.Entries {
		if json.Valid(entry.Response) {
			cache.entries[key] = entry
		}
	}
	return cache, nil
}

// Get returns a cached response within maxAge. A zero maxAge keeps the response
// indefinitely, which is appropriate for confirmed transaction-chain pages.
func (c *ResumeCache) Get(key string, maxAge time.Duration) ([]byte, bool) {
	entry, ok := c.entries[key]
	if !ok || (maxAge > 0 && time.Since(entry.FetchedAt) > maxAge) {
		return nil, false
	}
	return append([]byte(nil), entry.Response...), true
}

func (c *ResumeCache) Put(key string, response []byte) error {
	c.entries[key] = resumeCacheEntry{
		Response:  append(json.RawMessage(nil), response...),
		FetchedAt: time.Now().UTC(),
	}
	return c.save()
}

func (c *ResumeCache) save() error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return fmt.Errorf("create resume cache directory: %w", err)
	}
	contents, err := json.Marshal(resumeCacheDocument{Version: 1, Entries: c.entries})
	if err != nil {
		return fmt.Errorf("encode resume cache: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(c.path), ".resume-cache-*")
	if err != nil {
		return fmt.Errorf("create temporary resume cache: %w", err)
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return fmt.Errorf("restrict resume cache permissions: %w", err)
	}
	if _, err := temporary.Write(contents); err != nil {
		temporary.Close()
		return fmt.Errorf("write resume cache: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close resume cache: %w", err)
	}
	if err := os.Rename(name, c.path); err != nil {
		return fmt.Errorf("replace resume cache: %w", err)
	}
	return nil
}

// CompleteScan discards recent dynamic snapshots while retaining confirmed
// transaction-chain history for future scans.
func (c *ResumeCache) CompleteScan() error {
	for key := range c.entries {
		if responseMaxAge(key) > 0 {
			delete(c.entries, key)
		}
	}
	if len(c.entries) == 0 {
		return c.Discard()
	}
	return c.save()
}

func (c *ResumeCache) Discard() error {
	if err := os.Remove(c.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove resume cache: %w", err)
	}
	return nil
}
