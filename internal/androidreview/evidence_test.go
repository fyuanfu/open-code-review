// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"context"
	"errors"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestAndroidEvidenceAnchors(t *testing.T) {
	d := model.Diff{OldPath: "Note.kt", NewPath: "Note.kt", Diff: "@@ -8,3 +8,3 @@\n before()\n-old()\n+clear()\n after()\n"}
	for _, tc := range []struct {
		snippet string
		ok      bool
		start   int
	}{{"clear()", true, 9}, {"before()\nclear()", true, 8}, {"old()", false, 0}, {"before()", false, 0}, {"fake()", false, 0}} {
		start, _, err := LocateChangedAnchor(d, tc.snippet)
		if (err == nil) != tc.ok || start != tc.start {
			t.Errorf("%q: %d %v", tc.snippet, start, err)
		}
	}
	d.Diff += "@@ -28,1 +28,1 @@\n-old()\n+clear()"
	if _, _, err := LocateChangedAnchor(d, "clear()"); err == nil {
		t.Fatal("ambiguous changed anchor accepted")
	}
}

func TestAndroidEvidenceReferences(t *testing.T) {
	c := NewEvidenceChecker(context.Background(), nil, func(_ context.Context, side, path string) (string, error) {
		if path != "Note.kt" {
			return "", errors.New("excluded")
		}
		if side == "old" {
			return "before()\nold()\nafter()\n", nil
		}
		return "before()\nclear()\nafter()\n", nil
	})
	for _, tc := range []struct {
		e  model.AndroidEvidence
		ok bool
	}{
		{model.AndroidEvidence{Path: "Note.kt", Side: "old", Snippet: "old()", StartLine: 2, EndLine: 2}, true},
		{model.AndroidEvidence{Path: "Note.kt", Side: "new", Snippet: "old()"}, false},
		{model.AndroidEvidence{Path: "Note.kt", Side: "new", Snippet: "clear()", StartLine: 1, EndLine: 1}, false},
		{model.AndroidEvidence{Path: "Note.kt", Side: "new", StartLine: 3, EndLine: 4}, false},
		{model.AndroidEvidence{Path: "secret", Side: "new", Snippet: "clear()"}, false},
	} {
		if err := c.CheckEvidence(tc.e); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc.e, err)
		}
	}
}
