// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"os"

	"github.com/willpxxr/bitcoin-pq-exposure/cmd"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	root := cmd.NewRootCommand(version, commit, date)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
