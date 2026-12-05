// Copyright (c) 2026 Will Parr
// SPDX-License-Identifier: MIT

package audit

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// LoadUTXOs reads a CSV document or a JSON array/object containing a "utxos"
// array. Field names are matched case-insensitively and ignore underscores,
// dashes, and spaces.
func LoadUTXOs(r io.Reader) ([]UTXO, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read UTXO export: %w", err)
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, fmt.Errorf("UTXO export is empty")
	}

	var records []map[string]any
	if data[0] == '[' || data[0] == '{' {
		records, err = jsonRecords(data)
	} else {
		records, err = csvRecords(data)
	}
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("UTXO export contains no records")
	}

	result := make([]UTXO, 0, len(records))
	for i, record := range records {
		coin, err := utxoFromRecord(record)
		if err != nil {
			return nil, fmt.Errorf("UTXO record %d: %w", i+1, err)
		}
		if coin.Address == "" && coin.ScriptHex == "" {
			return nil, fmt.Errorf("UTXO record %d needs address or scriptPubKey", i+1)
		}
		result = append(result, coin)
	}
	return result, nil
}

func csvRecords(data []byte) ([]map[string]any, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse CSV UTXO export: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("CSV UTXO export needs a header and at least one row")
	}
	records := make([]map[string]any, 0, len(rows)-1)
	for _, row := range rows[1:] {
		record := make(map[string]any, len(row))
		for i, value := range row {
			record[normalizeField(rows[0][i])] = strings.TrimSpace(value)
		}
		records = append(records, record)
	}
	return records, nil
}

func jsonRecords(data []byte) ([]map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse JSON UTXO export: %w", err)
	}
	if decoder.More() {
		return nil, fmt.Errorf("multiple JSON documents are not supported")
	}

	if object, ok := document.(map[string]any); ok {
		found := false
		for key, value := range object {
			if normalizeField(key) == "utxos" {
				document = value
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("JSON object must contain a utxos array")
		}
	}
	array, ok := document.([]any)
	if !ok {
		return nil, fmt.Errorf("JSON UTXO export must be an array")
	}
	records := make([]map[string]any, 0, len(array))
	for i, item := range array {
		object, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("JSON UTXO record %d is not an object", i+1)
		}
		normalized := make(map[string]any, len(object))
		for key, value := range object {
			normalized[normalizeField(key)] = value
		}
		records = append(records, normalized)
	}
	return records, nil
}

func utxoFromRecord(record map[string]any) (UTXO, error) {
	var coin UTXO
	var err error
	if coin.Address, err = recordString(record, "address"); err != nil {
		return coin, err
	}
	if coin.TxID, err = recordString(record, "txid", "transactionid", "hash"); err != nil {
		return coin, err
	}
	if coin.Value, err = recordString(record, "value", "amount"); err != nil {
		return coin, err
	}
	if coin.ScriptHex, err = recordString(record, "scriptpubkey", "scriptpubkeyhex", "scripthex", "script"); err != nil {
		return coin, err
	}
	value, ok := firstField(record, "vout", "outputindex", "index")
	if !ok || value == nil || value == "" {
		return coin, nil
	}
	var number uint64
	switch v := value.(type) {
	case json.Number:
		number, err = strconv.ParseUint(v.String(), 10, 32)
	case float64:
		if v < 0 || v != float64(uint64(v)) {
			return coin, fmt.Errorf("vout must be an unsigned integer")
		}
		number = uint64(v)
	case string:
		number, err = strconv.ParseUint(strings.TrimSpace(v), 10, 32)
	default:
		return coin, fmt.Errorf("vout must be an unsigned integer")
	}
	if err != nil {
		return coin, fmt.Errorf("invalid vout: %w", err)
	}
	vout := uint32(number)
	coin.Vout = &vout
	return coin, nil
}

func recordString(record map[string]any, names ...string) (string, error) {
	value, ok := firstField(record, names...)
	if !ok || value == nil {
		return "", nil
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v), nil
	case json.Number:
		return v.String(), nil
	default:
		return "", fmt.Errorf("%s must be a string or number", names[0])
	}
}

func firstField(record map[string]any, names ...string) (any, bool) {
	for _, name := range names {
		value, ok := record[name]
		if ok {
			return value, true
		}
	}
	return nil, false
}

func normalizeField(value string) string {
	replacer := strings.NewReplacer("_", "", "-", "", " ", "", ".", "")
	return strings.ToLower(replacer.Replace(strings.TrimSpace(value)))
}
