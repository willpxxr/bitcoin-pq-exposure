// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
)

func TestBIP86DerivationVectors(t *testing.T) {
	t.Parallel()
	const xpub = "xpub6BgBgsespWvERF3LHQu6CnqdvfEvtMcQjYrcRzx53QJjSxarj2afYWcLteoGVky7D3UKDP9QyrLprQ3VCECoY49yfdDEHGCtMMj92pReUsQ"
	deriver, err := NewDeriver(xpub, "p2tr", &chaincfg.MainNetParams)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		branch uint32
		index  uint32
		want   string
	}{
		{0, 0, "bc1p5cyxnuxmeuwuvkwfem96lqzszd02n6xdcjrs20cac6yqjjwudpxqkedrcr"},
		{0, 1, "bc1p4qhjn9zdvkux4e44uhx8tc55attvtyu358kutcqkudyccelu0was9fqzwh"},
		{1, 0, "bc1p3qkhfews2uk44qtvauqyr2ttdsw7svhkl9nkm9s9c3x4ax5h60wqwruhk7"},
	}
	for _, test := range tests {
		got, err := deriver.Address(test.branch, test.index)
		if err != nil {
			t.Fatalf("/%d/%d: %v", test.branch, test.index, err)
		}
		if got != test.want {
			t.Errorf("/%d/%d = %q, want %q", test.branch, test.index, got, test.want)
		}
	}
}

func TestDeriverRejectsMissingAddressType(t *testing.T) {
	t.Parallel()
	const xpub = "xpub6BgBgsespWvERF3LHQu6CnqdvfEvtMcQjYrcRzx53QJjSxarj2afYWcLteoGVky7D3UKDP9QyrLprQ3VCECoY49yfdDEHGCtMMj92pReUsQ"
	if _, err := NewDeriver(xpub, "", &chaincfg.MainNetParams); err == nil {
		t.Fatal("expected an address-type error")
	}
}
