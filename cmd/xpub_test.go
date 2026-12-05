// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testFirstXPub  = "xpub6BgBgsespWvERF3LHQu6CnqdvfEvtMcQjYrcRzx53QJjSxarj2afYWcLteoGVky7D3UKDP9QyrLprQ3VCECoY49yfdDEHGCtMMj92pReUsQ"
	testSecondXPub = "xpub6H3W6JmYJXN49h5TfcVjLC3onS6uPeUTTJoVvRC8oG9vsTn2J8LwigLzq5tHbrwAzH9DGo6ThGUdWsqce8dGfwHVBxSbixjDADGGdzF7t2B"
)

func TestXPubCommandAcceptsMultipleKeys(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/txs"):
			position := (call - 1) % 6
			if position == 2 || position == 5 {
				// The second address on each branch is unused, reaching the gap limit.
				fmt.Fprint(w, `[]`)
				break
			}
			// Unconfirmed history avoids a separate confirmed-pagination call.
			fmt.Fprint(w, `[{"txid":"mempool","vin":[],"status":{"confirmed":false}}]`)
		case strings.HasSuffix(r.URL.Path, "/utxo"):
			fmt.Fprint(w, `[{"txid":"abc","vout":0,"value":42}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	root := NewRootCommand("test", "test", "test")
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(io.Discard)
	root.SetArgs([]string{
		"xpub", testFirstXPub, testSecondXPub,
		"--address-type", "p2tr",
		"--esplora-url", server.URL,
		"--gap-limit", "1",
		"--max-index", "2",
		"--output", "json",
	})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var result struct {
		Summary struct {
			Total int    `json:"total"`
			BTC   string `json:"total_btc"`
		} `json:"summary"`
		UTXOs []struct {
			Wallet int `json:"wallet"`
		} `json:"utxos"`
	}
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, output.String())
	}
	if result.Summary.Total != 4 || len(result.UTXOs) != 4 {
		t.Fatalf("got %d UTXOs, want 4 (two per wallet)", len(result.UTXOs))
	}
	if result.Summary.BTC != "0.00000168" {
		t.Fatalf("BTC total = %q, want 0.00000168", result.Summary.BTC)
	}
	wallets := map[int]int{}
	for _, coin := range result.UTXOs {
		wallets[coin.Wallet]++
	}
	if wallets[1] != 2 || wallets[2] != 2 {
		t.Fatalf("wallet distribution = %#v, want two UTXOs each", wallets)
	}
	if bytes.Contains(output.Bytes(), []byte(testFirstXPub)) || bytes.Contains(output.Bytes(), []byte(testSecondXPub)) {
		t.Fatal("output leaked an extended public key")
	}
	if requests.Load() != 12 { // 8 history + 4 UTXO lookups
		t.Fatalf("Esplora requests = %d, want 12", requests.Load())
	}
}
