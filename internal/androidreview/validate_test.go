// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

const notePath = "app/src/main/java/NoteViewModel.kt"
const anchor = "editor.clear()"

type fixtureChecker struct{}

func (fixtureChecker) CheckAnchor(target model.AndroidTarget, snippet string) error {
	if target.Path != notePath || snippet != anchor {
		return errors.New("anchor absent")
	}
	return nil
}
func (fixtureChecker) CheckEvidence(e model.AndroidEvidence) error {
	if (e.Path != notePath && e.Path != "app/Repository.kt") || e.Snippet == "forged" {
		return errors.New("unreadable evidence")
	}
	return nil
}
func fixtureScope() model.AndroidScope {
	return model.AndroidScope{UnitID: "notes", Targets: []model.AndroidTarget{{Path: notePath, Status: "MODIFIED"}}}
}
func fixtureAssessment() model.AndroidAssessment {
	return model.AndroidAssessment{UnitID: "notes", Domain: model.DomainDataLoss, Disposition: "findings", Rationale: "Save failure path", Findings: []model.AndroidFinding{{PatternID: "DL-01", Domain: "data_loss", Status: "confirmed_defect", Path: notePath, ExistingCode: anchor, Title: "Draft discarded on failure", Trigger: "Repository write throws", Expected: "Keep the editable draft", Actual: "Failure path clears the editor", Impact: "User text lost", RuleBasis: "Save API error must not acknowledge success", Countercheck: "No persisted draft or retry path", Severity: "high", Evidence: []model.AndroidEvidence{{Path: notePath, Side: "new", Snippet: anchor, Explanation: "Unconditional clearing"}}}}}
}
func TestValidateAssessmentMatrix(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		edit   func(*model.AndroidAssessment)
		want   string
		reject bool
	}{
		{"confirmed", func(a *model.AndroidAssessment) {}, "confirmed_defect", false},
		{"missing expected", func(a *model.AndroidAssessment) { a.Findings[0].Expected = "" }, "pending_risk", false},
		{"missing countercheck", func(a *model.AndroidAssessment) { a.Findings[0].Countercheck = "" }, "pending_risk", false},
		{"wrong domain", func(a *model.AndroidAssessment) { a.Domain = "other" }, "", true},
		{"wrong pattern", func(a *model.AndroidAssessment) { a.Findings[0].PatternID = "LC-01" }, "", true},
		{"out of scope", func(a *model.AndroidAssessment) { a.Findings[0].Path = "other.kt" }, "", true},
		{"forged anchor", func(a *model.AndroidAssessment) { a.Findings[0].ExistingCode = "nope()" }, "", true},
		{"forged evidence", func(a *model.AndroidAssessment) { a.Findings[0].Evidence[0].Snippet = "forged" }, "", true},
		{"path traversal", func(a *model.AndroidAssessment) { a.Findings[0].Evidence[0].Path = "../private" }, "", true},
		{"invalid side", func(a *model.AndroidAssessment) { a.Findings[0].Evidence[0].Side = "latest" }, "", true},
		{"no trigger", func(a *model.AndroidAssessment) { a.Findings[0].Trigger = "" }, "", true},
		{"too long", func(a *model.AndroidAssessment) { a.Findings[0].Title = strings.Repeat("x", 8193) }, "", true},
		{"invalid no issue", func(a *model.AndroidAssessment) { a.Disposition = "no_issue"; a.Findings = nil; a.Rationale = "" }, "", true},
		{"incomplete", func(a *model.AndroidAssessment) {
			a.Disposition = "incomplete"
			a.Findings = nil
			a.Rationale = "Tool unavailable"
		}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := fixtureAssessment()
			tc.edit(&a)
			got, err := ValidateAssessment(c, fixtureScope(), a, fixtureChecker{})
			if tc.reject {
				if err == nil {
					t.Fatal("expected invalid input rejection")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.want != "" {
				if len(got.Findings) != 1 || got.Findings[0].Status != tc.want {
					t.Fatalf("want %s, got %+v", tc.want, got)
				}
				if tc.want == "pending_risk" && (len(got.Findings[0].MissingEvidence) == 0 || got.Findings[0].NextCheck == "") {
					t.Fatal("downgraded risk must explain missing evidence and next check")
				}
			}
		})
	}
	raw, err := json.Marshal(model.LlmComment{Path: notePath, Content: "legacy"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "\"android\"") {
		t.Fatal("legacy output changed")
	}
}
