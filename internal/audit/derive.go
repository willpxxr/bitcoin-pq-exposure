// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"fmt"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
)

// Deriver derives receive and change addresses below an account-level xpub.
type Deriver struct {
	branches    [2]*hdkeychain.ExtendedKey
	addressType string
	params      *chaincfg.Params
}

func NewDeriver(extendedPub, addressType string, params *chaincfg.Params) (*Deriver, error) {
	key, err := hdkeychain.NewKeyFromString(extendedPub)
	if err != nil {
		return nil, fmt.Errorf("decode extended public key: %w", err)
	}
	if key.IsPrivate() {
		return nil, fmt.Errorf("extended private keys are not accepted; supply only an xpub/tpub")
	}
	if !key.IsForNet(params) {
		return nil, fmt.Errorf("extended public key is for a different network")
	}
	switch addressType {
	case "p2pkh", "p2sh-p2wpkh", "p2wpkh", "p2tr":
	default:
		return nil, fmt.Errorf("unsupported address type %q (want p2pkh, p2sh-p2wpkh, p2wpkh, or p2tr)", addressType)
	}

	d := &Deriver{addressType: addressType, params: params}
	for branch := uint32(0); branch <= 1; branch++ {
		d.branches[branch], err = key.Derive(branch)
		if err != nil {
			return nil, fmt.Errorf("derive branch %d: %w", branch, err)
		}
	}
	return d, nil
}

func (d *Deriver) Address(branch, index uint32) (string, error) {
	if branch > 1 {
		return "", fmt.Errorf("invalid derivation branch %d", branch)
	}
	key, err := d.branches[branch].Derive(index)
	if err != nil {
		return "", fmt.Errorf("derive /%d/%d: %w", branch, index, err)
	}
	pub, err := key.ECPubKey()
	if err != nil {
		return "", fmt.Errorf("derive public key /%d/%d: %w", branch, index, err)
	}

	var address btcutil.Address
	switch d.addressType {
	case "p2pkh":
		address, err = btcutil.NewAddressPubKeyHash(btcutil.Hash160(pub.SerializeCompressed()), d.params)
	case "p2sh-p2wpkh":
		redeem := append([]byte{0x00, 0x14}, btcutil.Hash160(pub.SerializeCompressed())...)
		address, err = btcutil.NewAddressScriptHash(redeem, d.params)
	case "p2wpkh":
		address, err = btcutil.NewAddressWitnessPubKeyHash(btcutil.Hash160(pub.SerializeCompressed()), d.params)
	case "p2tr":
		outputKey := txscript.ComputeTaprootKeyNoScript(pub)
		address, err = btcutil.NewAddressTaproot(outputKey.SerializeCompressed()[1:], d.params)
	}
	if err != nil {
		return "", fmt.Errorf("encode address /%d/%d: %w", branch, index, err)
	}
	return address.EncodeAddress(), nil
}
