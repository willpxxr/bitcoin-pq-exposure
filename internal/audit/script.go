// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
)

const (
	ExposureExposed    = "exposed"
	ExposureHashHidden = "hash-hidden"
	ExposureUnknown    = "unknown"
)

// DetectScriptType identifies standard scripts from either their address or raw
// scriptPubKey. If both are present, it also verifies that they agree.
func DetectScriptType(address, scriptHex string, params *chaincfg.Params) (string, error) {
	var addressScript []byte
	if address != "" {
		addr, err := btcutil.DecodeAddress(address, params)
		if err != nil {
			return "", fmt.Errorf("decode address %q: %w", address, err)
		}
		if !addr.IsForNet(params) {
			return "", fmt.Errorf("address %q is for a different network", address)
		}
		addressScript, err = txscript.PayToAddrScript(addr)
		if err != nil {
			return "", fmt.Errorf("decode script for address %q: %w", address, err)
		}
		if scriptHex == "" {
			return scriptClass(addressScript), nil
		}
	}

	if scriptHex == "" {
		return "unknown", nil
	}
	script, err := hex.DecodeString(strings.TrimSpace(scriptHex))
	if err != nil {
		return "", fmt.Errorf("decode scriptPubKey: %w", err)
	}
	if addressScript != nil && !bytes.Equal(script, addressScript) {
		return "", fmt.Errorf("scriptPubKey does not match address %q", address)
	}
	return scriptClass(script), nil
}

func scriptClass(script []byte) string {
	switch txscript.GetScriptClass(script) {
	case txscript.PubKeyTy:
		return "p2pk"
	case txscript.PubKeyHashTy:
		return "p2pkh"
	case txscript.ScriptHashTy:
		return "p2sh"
	case txscript.MultiSigTy:
		return "p2ms"
	case txscript.WitnessV0PubKeyHashTy:
		return "p2wpkh"
	case txscript.WitnessV0ScriptHashTy:
		return "p2wsh"
	case txscript.WitnessV1TaprootTy:
		return "p2tr"
	default:
		// BIP-360 assigns witness v2 to P2MR. It is still a draft and is not
		// treated as an available migration destination by this tool.
		if len(script) == 34 && script[0] == 0x52 && script[1] == 0x20 {
			return "p2mr-proposed"
		}
		return "unknown"
	}
}

// Assess applies long-exposure rules. nil previousSpend means history was not
// checked; it must never be interpreted as no previous spend.
func Assess(utxo UTXO, scriptType string, previousSpend *bool) Result {
	r := Result{UTXO: utxo, ScriptType: scriptType, PreviouslySpent: previousSpend}
	switch scriptType {
	case "p2pk":
		r.Exposure = ExposureExposed
		r.Reason = "P2PK scriptPubKey contains the public key"
	case "p2ms":
		r.Exposure = ExposureExposed
		r.Reason = "bare multisig scriptPubKey contains public keys"
	case "p2tr":
		r.Exposure = ExposureExposed
		r.Reason = "Taproot witness program is an output public key"
	case "p2pkh", "p2sh", "p2wpkh", "p2wsh", "p2mr-proposed":
		switch {
		case previousSpend == nil:
			r.Exposure = ExposureUnknown
			r.Reason = "key/script may be hash-hidden; previous-spend history was not checked"
		case *previousSpend:
			r.Exposure = ExposureExposed
			r.Reason = "an earlier spend from this address revealed its key or redeem/witness script"
		default:
			r.Exposure = ExposureHashHidden
			r.Reason = "no earlier spend found; key/script remains hash-hidden until a spend"
		}
	default:
		r.Exposure = ExposureUnknown
		r.Reason = "unrecognized script; inspect the redeem/witness script manually"
	}
	return r
}
