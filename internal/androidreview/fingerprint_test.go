// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestFingerprint(t *testing.T) {
	a := model.Diff{NewPath: "Note.kt", Diff: "-old\n+new", Insertions: 1, Deletions: 1}
	b := model.Diff{OldPath: "Other.kt", NewPath: "Other.kt", IsDeleted: true, Diff: "-gone"}
	initial := Fingerprint([]model.Diff{a, b})
	if initial != Fingerprint([]model.Diff{b, a}) {
		t.Fatal("order changed fingerprint")
	}
	a.Diff = "-old\n+bad"
	if initial == Fingerprint([]model.Diff{a, b}) {
		t.Fatal("same counts but changed content escaped fingerprint")
	}
	if Fingerprint([]model.Diff{{NewPath: "Other.kt", IsNew: true, Diff: "+line"}}) == Fingerprint([]model.Diff{{OldPath: "Other.kt", NewPath: "Other.kt", IsDeleted: true, Diff: "+line"}}) {
		t.Fatal("different identity collided")
	}
	if Fingerprint(nil) != Fingerprint([]model.Diff{}) {
		t.Fatal("empty selection unstable")
	}
}
