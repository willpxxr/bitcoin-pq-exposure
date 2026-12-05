// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package cmd

import (
	"fmt"
	"io"
	"time"
)

type scanProgress struct {
	writer  io.Writer
	wallets int
}

func newScanProgress(writer io.Writer, enabled bool, wallets int) scanProgress {
	if !enabled {
		writer = io.Discard
	}
	return scanProgress{writer: writer, wallets: wallets}
}

func (p scanProgress) Address(wallet int, branch, index uint32) {
	chain := "receive"
	if branch == 1 {
		chain = "change"
	}
	fmt.Fprintf(p.writer, "wallet %d/%d: scanning %s address /%d/%d\n", wallet, p.wallets, chain, branch, index)
}

func (p scanProgress) Retry(wait time.Duration, attempt int) {
	fmt.Fprintf(p.writer, "  retrying after %s (attempt %d)\n", wait.Round(time.Second), attempt)
}

func (p scanProgress) Endpoint(host string) {
	fmt.Fprintf(p.writer, "  switching Esplora endpoint: %s\n", host)
}

func (p scanProgress) WalletDone(wallet, results int) {
	fmt.Fprintf(p.writer, "wallet %d/%d: complete (%d UTXOs)\n", wallet, p.wallets, results)
}

func (p scanProgress) Done(results int) {
	fmt.Fprintf(p.writer, "scan complete: %d UTXOs\n", results)
}
