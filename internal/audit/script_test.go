// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
)

func TestAddressExposure(t *testing.T) {
	t.Parallel()
	previous := true
	notPrevious := false
	tests := []struct {
		name     string
		address  string
		previous *bool
		wantType string
		want     string
	}{
		{name: "taproot output key", address: "bc1p5cyxnuxmeuwuvkwfem96lqzszd02n6xdcjrs20cac6yqjjwudpxqkedrcr", wantType: "p2tr", want: ExposureExposed},
		{name: "legacy unknown history", address: "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa", wantType: "p2pkh", want: ExposureUnknown},
		{name: "legacy unused", address: "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa", previous: &notPrevious, wantType: "p2pkh", want: ExposureHashHidden},
		{name: "legacy reused", address: "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa", previous: &previous, wantType: "p2pkh", want: ExposureExposed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			scriptType, err := DetectScriptType(test.address, "", &chaincfg.MainNetParams)
			if err != nil {
				t.Fatal(err)
			}
			if scriptType != test.wantType {
				t.Fatalf("script type = %q, want %q", scriptType, test.wantType)
			}
			result := Assess(UTXO{Address: test.address}, scriptType, test.previous)
			if result.Exposure != test.want {
				t.Fatalf("exposure = %q, want %q", result.Exposure, test.want)
			}
		})
	}
}

func TestP2PKScriptIsExposed(t *testing.T) {
	t.Parallel()
	scriptHex := "210279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798ac"
	scriptType, err := DetectScriptType("", scriptHex, &chaincfg.MainNetParams)
	if err != nil {
		t.Fatal(err)
	}
	if scriptType != "p2pk" {
		t.Fatalf("script type = %q, want p2pk", scriptType)
	}
	result := Assess(UTXO{ScriptHex: scriptHex}, scriptType, nil)
	if result.Exposure != ExposureExposed {
		t.Fatalf("exposure = %q, want exposed", result.Exposure)
	}
}

func TestMismatchedAddressAndScript(t *testing.T) {
	t.Parallel()
	_, err := DetectScriptType(
		"1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
		"210279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798ac",
		&chaincfg.MainNetParams,
	)
	if err == nil {
		t.Fatal("expected a mismatch error")
	}
}
