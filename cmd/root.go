// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// NewRootCommand constructs the CLI and its Viper configuration bindings.
func NewRootCommand(version, commit, date string) *cobra.Command {
	v := viper.New()
	var configFile string

	root := &cobra.Command{
		Use:           "bitcoin-pq-exposure",
		Short:         "Audit Bitcoin UTXOs for long-exposure quantum risk",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Long: `Classify Bitcoin UTXOs by whether their public keys are already exposed.

This is a long-exposure audit, not a claim that any current output type is fully
post-quantum. Hash-hidden keys become exposed when spent. Blockchain queries are
only made when esplora-url or esplora-urls is explicitly configured.`,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if configFile != "" {
				v.SetConfigFile(configFile)
			} else {
				v.SetConfigName("bitcoin-pq-exposure")
				v.SetConfigType("yaml")
				v.AddConfigPath(".")
			}
			if err := v.ReadInConfig(); err != nil {
				var notFound viper.ConfigFileNotFoundError
				if configFile != "" || !errors.As(err, &notFound) {
					return fmt.Errorf("read config: %w", err)
				}
			}
			return nil
		},
	}
	root.SetVersionTemplate(fmt.Sprintf("{{.Name}} %s (commit %s, built %s)\n", version, commit, date))

	v.SetEnvPrefix("BITCOIN_PQ_EXPOSURE")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()
	v.SetDefault("network", "mainnet")
	v.SetDefault("output", "table")
	v.SetDefault("timeout", "60s")

	root.PersistentFlags().StringVar(&configFile, "config", "", "YAML config file (default: ./bitcoin-pq-exposure.yaml)")
	root.PersistentFlags().String("network", "mainnet", "Bitcoin network: mainnet, testnet, signet, or regtest")
	root.PersistentFlags().String("esplora-url", "", "Esplora API base URL; queries disclose addresses to this server")
	root.PersistentFlags().StringP("output", "o", "table", "Output format: table or json")
	root.PersistentFlags().Duration("timeout", v.GetDuration("timeout"), "HTTP request timeout")
	bindFlags(v, root.PersistentFlags(), "network", "esplora-url", "output", "timeout")

	root.AddCommand(newUTXOsCommand(v), newXPubCommand(v))
	return root
}

func configuredEsploraURLs(v *viper.Viper) []string {
	urls := make([]string, 0)
	if primary := v.GetString("esplora-url"); primary != "" {
		urls = append(urls, primary)
	}
	return append(urls, v.GetStringSlice("esplora-urls")...)
}

func bindFlags(v *viper.Viper, flags *pflag.FlagSet, names ...string) {
	for _, name := range names {
		if err := v.BindPFlag(name, flags.Lookup(name)); err != nil {
			panic(fmt.Sprintf("bind flag %s: %v", name, err))
		}
	}
}
