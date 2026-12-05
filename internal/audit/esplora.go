// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// History is the confirmed and currently visible mempool history for an address.
type History struct {
	Used            bool
	PreviouslySpent bool
}

type EsploraClient struct {
	baseURL        string
	baseURLs       []string
	endpointIndex  int
	http           *http.Client
	history        map[string]History
	maxAttempts    int
	retryBaseDelay time.Duration
	sleep          func(context.Context, time.Duration) error
	onRetry        func(time.Duration, int)
	onFailover     func(string, string)
	resume         *ResumeCache
}

func NewEsploraClient(rawURL string, timeout time.Duration) (*EsploraClient, error) {
	return NewEsploraPool([]string{rawURL}, timeout)
}

// NewEsploraPool constructs an ordered failover pool. Each logical request has
// one shared attempt budget across all endpoints rather than per-host retries.
func NewEsploraPool(rawURLs []string, timeout time.Duration) (*EsploraClient, error) {
	seen := make(map[string]bool)
	pool := make([]string, 0, len(rawURLs))
	for _, rawURL := range rawURLs {
		baseURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
		parsed, err := url.Parse(baseURL)
		if err != nil {
			return nil, fmt.Errorf("parse Esplora URL: %w", err)
		}
		if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, fmt.Errorf("Esplora URL must be an absolute http(s) URL")
		}
		if !seen[baseURL] {
			pool = append(pool, baseURL)
			seen[baseURL] = true
		}
	}
	if len(pool) == 0 {
		return nil, fmt.Errorf("at least one Esplora URL is required")
	}
	return &EsploraClient{
		baseURL:        pool[0],
		baseURLs:       pool,
		http:           &http.Client{Timeout: timeout},
		history:        make(map[string]History),
		maxAttempts:    7,
		retryBaseDelay: time.Second,
		sleep:          sleepWithContext,
	}, nil
}

// OnRetry registers a callback before each retry wait. The next attempt number
// and delay are supplied for progress reporting.
func (c *EsploraClient) OnRetry(callback func(time.Duration, int)) {
	c.onRetry = callback
}

// OnFailover registers a callback receiving the previous and next hosts when
// the active endpoint changes. It never includes wallet addresses or URL query parameters.
func (c *EsploraClient) OnFailover(callback func(from, to string)) {
	c.onFailover = callback
}

func endpointHost(baseURL string) string {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func (c *EsploraClient) failover() {
	from := c.baseURL
	c.endpointIndex = (c.endpointIndex + 1) % len(c.baseURLs)
	c.baseURL = c.baseURLs[c.endpointIndex]
	if c.onFailover != nil {
		c.onFailover(endpointHost(from), endpointHost(c.baseURL))
	}
}

type esploraTransaction struct {
	TxID string `json:"txid"`
	Vin  []struct {
		PrevOut *struct {
			Address string `json:"scriptpubkey_address"`
		} `json:"prevout"`
	} `json:"vin"`
	Status struct {
		Confirmed bool `json:"confirmed"`
	} `json:"status"`
}

func transactionSpentAddress(tx esploraTransaction, address string) bool {
	for _, input := range tx.Vin {
		if input.PrevOut != nil && strings.EqualFold(input.PrevOut.Address, address) {
			return true
		}
	}
	return false
}

func (c *EsploraClient) AddressHistory(ctx context.Context, address string) (History, error) {
	if cached, ok := c.history[address]; ok {
		return cached, nil
	}

	var result History
	var page []esploraTransaction
	if err := c.getJSON(ctx, "/address/"+url.PathEscape(address)+"/txs", &page); err != nil {
		return result, err
	}
	result.Used = len(page) > 0
	lastConfirmed := ""
	for _, tx := range page {
		if transactionSpentAddress(tx, address) {
			result.PreviouslySpent = true
		}
		if tx.Status.Confirmed {
			lastConfirmed = tx.TxID
		}
	}

	// /txs includes mempool transactions and a bounded confirmed page. Walk
	// confirmed pages until empty, so reuse in old history is not missed.
	for !result.PreviouslySpent && lastConfirmed != "" {
		page = nil
		path := "/address/" + url.PathEscape(address) + "/txs/chain/" + url.PathEscape(lastConfirmed)
		if err := c.getJSON(ctx, path, &page); err != nil {
			return result, err
		}
		if len(page) == 0 {
			break
		}
		next := page[len(page)-1].TxID
		for _, tx := range page {
			result.Used = true
			if transactionSpentAddress(tx, address) {
				result.PreviouslySpent = true
				break
			}
		}
		if next == lastConfirmed {
			return result, fmt.Errorf("Esplora transaction pagination did not advance for an address")
		}
		lastConfirmed = next
	}
	c.history[address] = result
	return result, nil
}

func (c *EsploraClient) UTXOs(ctx context.Context, address string) ([]UTXO, error) {
	var response []struct {
		TxID  string `json:"txid"`
		Vout  uint32 `json:"vout"`
		Value uint64 `json:"value"`
	}
	if err := c.getJSON(ctx, "/address/"+url.PathEscape(address)+"/utxo", &response); err != nil {
		return nil, err
	}
	result := make([]UTXO, 0, len(response))
	for _, coin := range response {
		vout := coin.Vout
		result = append(result, UTXO{
			Address:  address,
			TxID:     coin.TxID,
			Vout:     &vout,
			Value:    strconv.FormatUint(coin.Value, 10),
			Satoshis: newUint64(coin.Value),
		})
	}
	return result, nil
}

// EnableResumeCache enables short-lived, on-disk response reuse for this client.
func (c *EsploraClient) EnableResumeCache(path string) error {
	cache, err := OpenResumeCache(path)
	if err != nil {
		return err
	}
	c.resume = cache
	return nil
}

// CompleteResumeCache removes recent snapshots after a successful scan while
// retaining immutable confirmed-chain history for later scans.
func (c *EsploraClient) CompleteResumeCache() error {
	if c.resume == nil {
		return nil
	}
	return c.resume.CompleteScan()
}

func (c *EsploraClient) getJSON(ctx context.Context, path string, target any) error {
	for attempt := 0; attempt < c.maxAttempts; attempt++ {
		if c.resume != nil {
			if response, ok := c.resume.Get(c.baseURL+path, responseMaxAge(path)); ok {
				if err := json.Unmarshal(response, target); err != nil {
					return fmt.Errorf("decode cached Esplora response for %s: %w", path, err)
				}
				return nil
			}
		}
		wait, retryable, err := c.getJSONOnce(ctx, path, target)
		if err == nil {
			return nil
		}
		if !retryable || attempt+1 == c.maxAttempts {
			if attempt > 0 {
				return fmt.Errorf("%w (after %d attempts)", err, attempt+1)
			}
			return err
		}
		if wait <= 0 {
			wait = c.retryBaseDelay << attempt
			if wait > 30*time.Second {
				wait = 30 * time.Second
			}
		}
		if len(c.baseURLs) > 1 {
			c.failover()
		}
		if c.onRetry != nil {
			c.onRetry(wait, attempt+2)
		}
		if err := c.sleep(ctx, wait); err != nil {
			return fmt.Errorf("wait to retry Esplora: %w", err)
		}
	}
	panic("unreachable")
}

func (c *EsploraClient) getJSONOnce(ctx context.Context, path string, target any) (time.Duration, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return 0, false, fmt.Errorf("create Esplora request: %w", err)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return 0, ctx.Err() == nil, fmt.Errorf("query Esplora: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		err := fmt.Errorf("Esplora returned %s for %s: %s", response.Status, path, strings.TrimSpace(string(body)))
		retryable := response.StatusCode == http.StatusTooManyRequests ||
			response.StatusCode == http.StatusInternalServerError ||
			response.StatusCode == http.StatusBadGateway ||
			response.StatusCode == http.StatusServiceUnavailable ||
			response.StatusCode == http.StatusGatewayTimeout
		return retryAfter(response), retryable, err
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, false, fmt.Errorf("read Esplora response for %s: %w", path, err)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return 0, false, fmt.Errorf("decode Esplora response for %s: %w", path, err)
	}
	if c.resume != nil {
		if err := c.resume.Put(c.baseURL+path, body); err != nil {
			return 0, false, err
		}
	}
	return 0, false, nil
}

func newUint64(value uint64) *uint64 {
	return &value
}

func responseMaxAge(path string) time.Duration {
	if strings.Contains(path, "/txs/chain/") {
		return 0
	}
	return recentResponseMaxAge
}

func retryAfter(response *http.Response) time.Duration {
	value := strings.TrimSpace(response.Header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil {
		if delay := time.Until(date); delay > 0 {
			return delay
		}
	}
	return 0
}

func sleepWithContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
