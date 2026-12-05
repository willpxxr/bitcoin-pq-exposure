// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"strings"
	"testing"
)

func TestLoadCSV(t *testing.T) {
	t.Parallel()
	coins, err := LoadUTXOs(strings.NewReader("address,txid,vout,value,scriptPubKey\nbc1qexample,abc,2,1000,\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(coins) != 1 || coins[0].Address != "bc1qexample" || coins[0].Vout == nil || *coins[0].Vout != 2 {
		t.Fatalf("unexpected coins: %#v", coins)
	}
	if coins[0].Value != "1000" {
		t.Fatalf("value = %q, want 1000", coins[0].Value)
	}
}

func TestLoadJSON(t *testing.T) {
	t.Parallel()
	input := `{"utxos":[{"address":"bc1qexample","transaction_id":"abc","outputIndex":3,"amount":0.001}]}`
	coins, err := LoadUTXOs(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(coins) != 1 || coins[0].TxID != "abc" || coins[0].Vout == nil || *coins[0].Vout != 3 {
		t.Fatalf("unexpected coins: %#v", coins)
	}
	if coins[0].Value != "0.001" {
		t.Fatalf("value = %q, want 0.001", coins[0].Value)
	}
}

func TestLoadRequiresAddressOrScript(t *testing.T) {
	t.Parallel()
	_, err := LoadUTXOs(strings.NewReader("txid,vout\nabc,0\n"))
	if err == nil {
		t.Fatal("expected missing address/script error")
	}
}
