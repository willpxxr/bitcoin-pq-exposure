// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestAddressHistoryFindsSpendOnLaterPage(t *testing.T) {
	t.Parallel()
	const address = "bc1qexample"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/address/" + address + "/txs":
			fmt.Fprint(w, `[{"txid":"recent","vin":[],"status":{"confirmed":true}}]`)
		case "/address/" + address + "/txs/chain/recent":
			fmt.Fprintf(w, `[{"txid":"spend","vin":[{"prevout":{"scriptpubkey_address":%q}}],"status":{"confirmed":true}}]`, address)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewEsploraClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	history, err := client.AddressHistory(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	if !history.Used || !history.PreviouslySpent {
		t.Fatalf("unexpected history: %#v", history)
	}
	if _, err := client.AddressHistory(context.Background(), address); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2 (cached second lookup)", requests.Load())
	}
}

func TestUTXOsUsesSatoshiValues(t *testing.T) {
	t.Parallel()
	const address = "bc1qexample"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"txid":"abc","vout":1,"value":123456789}]`)
	}))
	defer server.Close()
	client, err := NewEsploraClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	coins, err := client.UTXOs(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	if len(coins) != 1 || coins[0].Value != "123456789" || coins[0].Vout == nil || *coins[0].Vout != 1 {
		t.Fatalf("unexpected UTXOs: %#v", coins)
	}
}
