// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/willpxxr/bitcoin-pq-exposure/internal/audit"
)

func newUTXOsCommand(v *viper.Viper) *cobra.Command {
	command := &cobra.Command{
		Use:   "utxos FILE",
		Short: "Classify UTXOs from a CSV or JSON export",
		Long: `Classify UTXOs from CSV or JSON. Use "-" to read standard input.

Without an Esplora URL, P2PK, bare multisig, and Taproot are still identified,
but hashed script types are unknown because previous spends cannot be checked.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateOutput(v.GetString("output")); err != nil {
				return err
			}
			params, err := audit.NetworkParams(v.GetString("network"))
			if err != nil {
				return err
			}

			input := cmd.InOrStdin()
			if args[0] != "-" {
				file, err := os.Open(args[0])
				if err != nil {
					return fmt.Errorf("open UTXO export: %w", err)
				}
				defer file.Close()
				input = file
			}
			coins, err := audit.LoadUTXOs(input)
			if err != nil {
				return err
			}

			var client *audit.EsploraClient
			if rawURLs := configuredEsploraURLs(v); len(rawURLs) > 0 {
				client, err = audit.NewEsploraPool(rawURLs, v.GetDuration("timeout"))
				if err != nil {
					return err
				}
			}

			results := make([]audit.Result, 0, len(coins))
			for i, coin := range coins {
				satoshis, err := audit.ParseValueToSatoshis(coin.Value, v.GetString("value-unit"))
				if err != nil {
					return fmt.Errorf("UTXO record %d: %w", i+1, err)
				}
				coin.Satoshis = satoshis
				scriptType, err := audit.DetectScriptType(coin.Address, coin.ScriptHex, params)
				if err != nil {
					return err
				}
				var previous *bool
				if client != nil && coin.Address != "" {
					history, err := client.AddressHistory(cmd.Context(), coin.Address)
					if err != nil {
						return fmt.Errorf("check address history: %w", err)
					}
					previous = new(bool)
					*previous = history.PreviouslySpent
				} else if client != nil {
					return fmt.Errorf("checking history for %s requires an address", scriptType)
				}
				results = append(results, audit.Assess(coin, scriptType, previous))
			}
			return audit.WriteReport(cmd.OutOrStdout(), v.GetString("output"), results)
		},
	}
	command.Flags().String("value-unit", "btc", "Unit for imported values: btc or sats")
	bindFlags(v, command.Flags(), "value-unit")
	return command
}

func validateOutput(format string) error {
	if format != "table" && format != "json" {
		return fmt.Errorf("unsupported output format %q (want table or json)", format)
	}
	return nil
}
