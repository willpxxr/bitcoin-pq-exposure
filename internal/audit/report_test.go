// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestJSONReportSummary(t *testing.T) {
	t.Parallel()
	results := []Result{{Exposure: ExposureExposed}, {Exposure: ExposureHashHidden}, {Exposure: ExposureUnknown}}
	var output bytes.Buffer
	if err := WriteReport(&output, "json", results); err != nil {
		t.Fatal(err)
	}
	var decoded report
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Summary.Total != 3 || decoded.Summary.Exposed != 1 || decoded.Summary.HashHidden != 1 || decoded.Summary.Unknown != 1 {
		t.Fatalf("unexpected summary: %#v", decoded.Summary)
	}
}
