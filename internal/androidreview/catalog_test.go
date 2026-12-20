// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"strings"
	"testing"
)

func TestCatalogV1(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != "android-risk-v1" {
		t.Fatalf("catalog version: %q", c.Version)
	}
	want := map[string]bool{"LC-01": true, "LC-02": true, "LC-03": true, "LC-04": true, "ST-01": true, "ST-02": true, "ST-03": true, "ST-04": true, "DL-01": true, "DL-02": true, "DL-03": true, "DL-04": true}
	for _, p := range c.Patterns {
		if !want[p.ID] {
			t.Fatalf("unexpected or repeated pattern: %q", p.ID)
		}
		delete(want, p.ID)
		for _, value := range []string{p.Title, p.Applicability, p.Signal, p.Investigation, p.Rule, p.Counterexample, p.PendingCondition, p.Source} {
			if strings.TrimSpace(value) == "" {
				t.Fatalf("incomplete knowledge for %s", p.ID)
			}
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing patterns: %v", want)
	}
	if !strings.Contains(c.RenderGuidance(), "DL-01") || !strings.Contains(c.RenderGuidance(), "counterexample") {
		t.Fatal("guidance must contain risk rules and false-positive controls")
	}
}
