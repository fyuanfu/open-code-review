// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/alibaba/open-code-review/internal/model"
)

// Fingerprint includes actual selected patches rather than only their churn.
func Fingerprint(targets []model.Diff) string {
	records := make([]string, 0, len(targets))
	for _, target := range targets {
		// Diff consists solely of JSON-compatible types.
		encoded, _ := json.Marshal(target)
		records = append(records, string(encoded))
	}
	sort.Strings(records)
	encoded, _ := json.Marshal(records)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
