// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestXPubCommandReadsKeysFromViperConfig(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	}))
	defer server.Close()

	config := fmt.Sprintf(`network: mainnet
output: json
esplora-url: %q
gap-limit: 1
max-index: 1
xpubs:
  - xpub: %q
    address-type: p2tr
  - xpub: %q
    address-type: p2wpkh
`, server.URL, testFirstXPub, testSecondXPub)
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	// Viper config may live outside the process working directory.
	root := NewRootCommand("test", "test", "test")
	var output bytes.Buffer
	var progress bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&progress)
	root.SetArgs([]string{"--config", configPath, "xpub"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var result struct {
		Summary struct {
			Total int `json:"total"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Summary.Total != 0 {
		t.Fatalf("total = %d, want 0", result.Summary.Total)
	}
	if requests.Load() != 4 { // receive and change lookups for each configured xpub
		t.Fatalf("Esplora requests = %d, want 4", requests.Load())
	}
	for _, expected := range []string{"wallet 1/2", "wallet 2/2", "/0/0", "/1/0", "scan complete"} {
		if !strings.Contains(progress.String(), expected) {
			t.Errorf("progress output does not contain %q: %s", expected, progress.String())
		}
	}
}
