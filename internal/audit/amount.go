// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"fmt"
	"strconv"
	"strings"
)

const satoshisPerBitcoin uint64 = 100_000_000

// ParseValueToSatoshis parses imported values without floating-point rounding.
// BTC accepts up to eight decimal places; sats accepts an integer.
func ParseValueToSatoshis(value, unit string) (*uint64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var digits string
	switch unit {
	case "sat", "sats", "satoshi", "satoshis":
		digits = value
	case "btc", "BTC":
		parts := strings.Split(value, ".")
		if len(parts) > 2 || (len(parts) == 2 && len(parts[1]) > 8) {
			return nil, fmt.Errorf("value %q must have at most 8 BTC decimal places", value)
		}
		fraction := ""
		if len(parts) == 2 {
			fraction = parts[1]
		}
		digits = parts[0] + fraction + strings.Repeat("0", 8-len(fraction))
	default:
		return nil, fmt.Errorf("unsupported value unit %q (want btc or sats)", unit)
	}
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return nil, fmt.Errorf("invalid %s value %q", unit, value)
	}
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		zero := uint64(0)
		return &zero, nil
	}
	sats, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parse %s value %q: %w", unit, value, err)
	}
	return &sats, nil
}

// FormatBTC formats satoshis exactly in BTC with trailing fractional zeroes removed.
func FormatBTC(sats uint64) string {
	whole := sats / satoshisPerBitcoin
	fraction := sats % satoshisPerBitcoin
	if fraction == 0 {
		return strconv.FormatUint(whole, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%08d", whole, fraction), "0")
}
