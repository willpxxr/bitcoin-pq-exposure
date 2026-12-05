// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"fmt"

	"github.com/btcsuite/btcd/chaincfg"
)

// UTXO is an addressable unspent output. Value is preserved exactly as exported;
// values discovered through Esplora are satoshis.
type UTXO struct {
	Address    string  `json:"address,omitempty"`
	TxID       string  `json:"txid,omitempty"`
	Vout       *uint32 `json:"vout,omitempty"`
	Value      string  `json:"value,omitempty"`
	Satoshis   *uint64 `json:"-"`
	ScriptHex  string  `json:"scriptPubKey,omitempty"`
	Wallet     int     `json:"wallet,omitempty"`
	Derivation string  `json:"derivation,omitempty"`
}

// Result describes long-exposure public-key risk for one UTXO.
type Result struct {
	UTXO
	ScriptType      string `json:"script_type"`
	Exposure        string `json:"exposure"`
	PreviouslySpent *bool  `json:"previously_spent,omitempty"`
	Reason          string `json:"reason"`
}

// Outpoint returns the transaction outpoint when one was supplied.
func (u UTXO) Outpoint() string {
	if u.TxID == "" || u.Vout == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d", u.TxID, *u.Vout)
}

// NetworkParams validates and resolves a user-facing network name.
func NetworkParams(name string) (*chaincfg.Params, error) {
	switch name {
	case "mainnet", "main", "bitcoin":
		return &chaincfg.MainNetParams, nil
	case "testnet", "testnet3":
		return &chaincfg.TestNet3Params, nil
	case "signet":
		return &chaincfg.SigNetParams, nil
	case "regtest":
		return &chaincfg.RegressionNetParams, nil
	default:
		return nil, fmt.Errorf("unsupported network %q (want mainnet, testnet, signet, or regtest)", name)
	}
}
