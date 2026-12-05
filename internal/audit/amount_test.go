// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import "testing"

func TestParseValueToSatoshis(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value string
		unit  string
		want  uint64
	}{
		{"1.23456789", "btc", 123456789},
		{"0.00000001", "btc", 1},
		{"0.1", "btc", 10000000},
		{"42", "sats", 42},
	}
	for _, test := range tests {
		got, err := ParseValueToSatoshis(test.value, test.unit)
		if err != nil {
			t.Errorf("%s %s: %v", test.value, test.unit, err)
			continue
		}
		if got == nil || *got != test.want {
			t.Errorf("%s %s = %v, want %d", test.value, test.unit, got, test.want)
		}
	}
	if _, err := ParseValueToSatoshis("1.000000000", "btc"); err == nil {
		t.Fatal("expected an excessive-precision error")
	}
}

func TestBTCTotals(t *testing.T) {
	t.Parallel()
	fortyTwo := uint64(42)
	fiftyEight := uint64(58)
	results := []Result{
		{UTXO: UTXO{Wallet: 1, Satoshis: &fortyTwo}},
		{UTXO: UTXO{Wallet: 1, Satoshis: &fortyTwo}},
		{UTXO: UTXO{Wallet: 2, Satoshis: &fiftyEight}},
	}
	summary := Summarize(results)
	if summary.TotalBTC == nil || *summary.TotalBTC != "0.00000142" {
		t.Fatalf("BTC total = %v, want 0.00000142", summary.TotalBTC)
	}
	if len(summary.WalletTotals) != 2 || *summary.WalletTotals[0].TotalBTC != "0.00000084" || *summary.WalletTotals[1].TotalBTC != "0.00000058" {
		t.Fatalf("wallet totals = %#v", summary.WalletTotals)
	}
	if FormatBTC(100000000) != "1" || FormatBTC(168) != "0.00000168" {
		t.Fatal("unexpected BTC formatting")
	}
}
