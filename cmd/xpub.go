// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/willpxxr/bitcoin-pq-exposure/internal/audit"
)

type xpubWallet struct {
	XPub        string `mapstructure:"xpub"`
	AddressType string `mapstructure:"address-type"`
}

func configuredXPubs(v *viper.Viper, args []string) ([]xpubWallet, error) {
	var wallets []xpubWallet
	if len(args) > 0 {
		addressType := v.GetString("address-type")
		for _, extendedPub := range args {
			wallets = append(wallets, xpubWallet{XPub: extendedPub, AddressType: addressType})
		}
	} else if err := v.UnmarshalKey("xpubs", &wallets); err != nil {
		return nil, fmt.Errorf("decode xpubs config: %w", err)
	}
	if len(wallets) == 0 {
		return nil, fmt.Errorf("supply at least one xpub argument or an xpubs config list")
	}
	for i := range wallets {
		wallets[i].XPub = strings.TrimSpace(wallets[i].XPub)
		wallets[i].AddressType = strings.TrimSpace(wallets[i].AddressType)
		if wallets[i].XPub == "" {
			return nil, fmt.Errorf("xpub at position %d is empty", i+1)
		}
		if wallets[i].AddressType == "" {
			return nil, fmt.Errorf("address-type for wallet %d is required", i+1)
		}
	}
	return wallets, nil
}

func newXPubCommand(v *viper.Viper) *cobra.Command {
	command := &cobra.Command{
		Use:   "xpub [XPUB...]",
		Short: "Discover and classify UTXOs below one or more account xpubs",
		Long: `Derive /0/i receive and /1/i change addresses below every supplied xpub,
stopping after the gap limit of unused addresses on each branch. All xpubs in an
invocation share the selected network; results identify wallets by argument or
configuration order (1, 2, ...). Positional xpubs share --address-type, while
configured xpubs each declare their own address-type. At least one Esplora URL is
required because an xpub alone contains no blockchain history. Only xpub/tpub keys are
accepted. Supply xpubs as arguments or as an ordered "xpubs" list in Viper
configuration.`,
		Args: cobra.MinimumNArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			wallets, err := configuredXPubs(v, args)
			if err != nil {
				return err
			}
			if err := validateOutput(v.GetString("output")); err != nil {
				return err
			}
			rawURLs := configuredEsploraURLs(v)
			if len(rawURLs) == 0 {
				return fmt.Errorf("xpub scans require --esplora-url or esplora-urls config (prefer your own server for privacy)")
			}
			if v.GetUint32("gap-limit") == 0 {
				return fmt.Errorf("gap-limit must be greater than zero")
			}
			if v.GetUint32("max-index") == 0 {
				return fmt.Errorf("max-index must be greater than zero")
			}
			params, err := audit.NetworkParams(v.GetString("network"))
			if err != nil {
				return err
			}
			client, err := audit.NewEsploraPool(rawURLs, v.GetDuration("timeout"))
			if err != nil {
				return err
			}
			if path := v.GetString("resume-cache"); path != "" {
				if err := client.EnableResumeCache(path); err != nil {
					return err
				}
			}

			progress := newScanProgress(cmd.ErrOrStderr(), v.GetBool("progress"), len(wallets))
			client.OnRetry(progress.Retry)
			client.OnFailover(func(_, to string) { progress.Endpoint(to) })

			results := make([]audit.Result, 0)
			for wallet, configured := range wallets {
				walletStart := len(results)
				deriver, err := audit.NewDeriver(configured.XPub, configured.AddressType, params)
				if err != nil {
					return fmt.Errorf("wallet %d: %w", wallet+1, err)
				}
				for branch := uint32(0); branch <= 1; branch++ {
					unused := uint32(0)
					reachedGapLimit := false
					for index := uint32(0); index < v.GetUint32("max-index"); index++ {
						progress.Address(wallet+1, branch, index)
						address, err := deriver.Address(branch, index)
						if err != nil {
							return fmt.Errorf("wallet %d: %w", wallet+1, err)
						}
						history, err := client.AddressHistory(cmd.Context(), address)
						if err != nil {
							return fmt.Errorf("wallet %d: check /%d/%d: %w", wallet+1, branch, index, err)
						}
						if !history.Used {
							unused++
							if unused >= v.GetUint32("gap-limit") {
								reachedGapLimit = true
								break
							}
							continue
						}
						unused = 0
						coins, err := client.UTXOs(cmd.Context(), address)
						if err != nil {
							return fmt.Errorf("wallet %d: list UTXOs for /%d/%d: %w", wallet+1, branch, index, err)
						}
						for _, coin := range coins {
							coin.Wallet = wallet + 1
							coin.Derivation = fmt.Sprintf("/%d/%d", branch, index)
							scriptType, err := audit.DetectScriptType(coin.Address, "", params)
							if err != nil {
								return err
							}
							previous := history.PreviouslySpent
							results = append(results, audit.Assess(coin, scriptType, &previous))
						}
					}
					if !reachedGapLimit {
						return fmt.Errorf("wallet %d: branch /%d did not reach the gap limit before max-index; increase --max-index", wallet+1, branch)
					}
				}
				progress.WalletDone(wallet+1, len(results)-walletStart)
			}
			if err := client.CompleteResumeCache(); err != nil {
				return err
			}
			progress.Done(len(results))
			return audit.WriteReport(cmd.OutOrStdout(), v.GetString("output"), results)
		},
	}
	command.Flags().String("address-type", "", "Address type for positional xpubs: p2pkh, p2sh-p2wpkh, p2wpkh, or p2tr (required with arguments)")
	command.Flags().Uint32("gap-limit", 20, "Stop after this many consecutive unused addresses per branch")
	command.Flags().Uint32("max-index", 1000, "Maximum addresses to inspect per branch")
	command.Flags().Bool("progress", true, "Print address and retry progress to stderr")
	command.Flags().String("resume-cache", ".cache/esplora-responses.json", "Resume cache path; empty disables response reuse")
	bindFlags(v, command.Flags(), "address-type", "gap-limit", "max-index", "progress", "resume-cache")
	return command
}
