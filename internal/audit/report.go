// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"text/tabwriter"
)

// WalletTotal is the total value of all known inputs for one xpub.
type WalletTotal struct {
	Wallet   int     `json:"wallet"`
	TotalBTC *string `json:"total_btc"`
}

// Summary counts exposure classifications and aggregates exact BTC values.
type Summary struct {
	Total        int           `json:"total"`
	Exposed      int           `json:"exposed"`
	HashHidden   int           `json:"hash_hidden"`
	Unknown      int           `json:"unknown"`
	TotalBTC     *string       `json:"total_btc"`
	WalletTotals []WalletTotal `json:"wallet_totals,omitempty"`
}

type report struct {
	Summary Summary  `json:"summary"`
	UTXOs   []Result `json:"utxos"`
}

func totalBTC(results []Result) *string {
	var sats uint64
	for _, result := range results {
		if result.Satoshis == nil {
			return nil
		}
		if *result.Satoshis > ^uint64(0)-sats {
			return nil
		}
		sats += *result.Satoshis
	}
	formatted := FormatBTC(sats)
	return &formatted
}

func Summarize(results []Result) Summary {
	summary := Summary{Total: len(results), TotalBTC: totalBTC(results)}
	byWallet := make(map[int][]Result)
	for _, result := range results {
		switch result.Exposure {
		case ExposureExposed:
			summary.Exposed++
		case ExposureHashHidden:
			summary.HashHidden++
		default:
			summary.Unknown++
		}
		if result.Wallet > 0 {
			byWallet[result.Wallet] = append(byWallet[result.Wallet], result)
		}
	}
	wallets := make([]int, 0, len(byWallet))
	for wallet := range byWallet {
		wallets = append(wallets, wallet)
	}
	sort.Ints(wallets)
	for _, wallet := range wallets {
		summary.WalletTotals = append(summary.WalletTotals, WalletTotal{
			Wallet:   wallet,
			TotalBTC: totalBTC(byWallet[wallet]),
		})
	}
	return summary
}

func WriteReport(w io.Writer, format string, results []Result) error {
	summary := Summarize(results)
	switch format {
	case "json":
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report{Summary: summary, UTXOs: results})
	case "table":
		return writeTable(w, summary, results)
	default:
		return fmt.Errorf("unsupported output format %q (want table or json)", format)
	}
}

func writeTable(w io.Writer, summary Summary, results []Result) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "EXPOSURE\tTYPE\tWALLET\tDERIVATION\tADDRESS\tOUTPOINT\tVALUE\tREASON"); err != nil {
		return err
	}
	for _, result := range results {
		wallet := ""
		if result.Wallet > 0 {
			wallet = strconv.Itoa(result.Wallet)
		}
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			result.Exposure, result.ScriptType, wallet, result.Derivation, result.Address, result.Outpoint(), result.Value, result.Reason); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(tw, "\nTotal: %d  Exposed: %d  Hash-hidden: %d  Unknown: %d  BTC total: %s\n",
		summary.Total, summary.Exposed, summary.HashHidden, summary.Unknown, btcForTable(summary.TotalBTC)); err != nil {
		return err
	}
	if len(summary.WalletTotals) > 0 {
		if _, err := fmt.Fprint(tw, "Wallet BTC totals:"); err != nil {
			return err
		}
		for _, total := range summary.WalletTotals {
			if _, err := fmt.Fprintf(tw, "  %d=%s", total.Wallet, btcForTable(total.TotalBTC)); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(tw); err != nil {
			return err
		}
	}
	return tw.Flush()
}

func btcForTable(total *string) string {
	if total == nil {
		return "unknown"
	}
	return *total + " BTC"
}
