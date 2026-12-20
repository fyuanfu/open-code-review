// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

const (
	MaxFindings            = 20
	MaxEvidence            = 16
	MaxTextBytes           = 8192
	MaxSnippetBytes        = 2048
	MaxDelegatedInputBytes = 4 * 1024 * 1024
)

type EvidenceChecker interface {
	CheckAnchor(target model.AndroidTarget, snippet string) error
	CheckEvidence(e model.AndroidEvidence) error
}

func nonempty(v string) bool { return strings.TrimSpace(v) != "" }
func safePath(v string) bool {
	return nonempty(v) && path.Clean(v) == v && !strings.HasPrefix(v, "/") && v != "." && v != ".." && !strings.HasPrefix(v, "../") && !strings.ContainsAny(v, "\\:\x00\n\r")
}
func validText(values ...string) bool {
	for _, v := range values {
		if len(v) > MaxTextBytes {
			return false
		}
	}
	return true
}
func scopeTarget(scope model.AndroidScope, name string) (model.AndroidTarget, error) {
	if !safePath(name) {
		return model.AndroidTarget{}, fmt.Errorf("invalid target path")
	}
	var found model.AndroidTarget
	n := 0
	for _, t := range scope.Targets {
		if t.Path == name {
			found = t
			n++
		}
	}
	if n != 1 {
		return model.AndroidTarget{}, fmt.Errorf("target must belong unambiguously to review unit")
	}
	return found, nil
}

// FindingID keeps distinct triggers separate even when they share a code anchor.
func FindingID(f model.AndroidFinding) string {
	raw, _ := json.Marshal([]string{f.Path, f.PatternID, strings.TrimSpace(strings.ReplaceAll(f.ExistingCode, "\r\n", "\n")), strings.Join(strings.Fields(f.Trigger), " ")})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func ValidateAssessment(c Catalog, scope model.AndroidScope, a model.AndroidAssessment, checker EvidenceChecker) (model.AndroidAssessment, error) {
	if !nonempty(scope.UnitID) || a.UnitID != scope.UnitID || !validDomain(a.Domain) {
		return model.AndroidAssessment{}, fmt.Errorf("invalid unit or domain")
	}
	if !nonempty(a.Rationale) || !validText(a.Rationale, a.UnitID) {
		return model.AndroidAssessment{}, fmt.Errorf("rationale required within text limit")
	}
	if len(a.Retractions) > MaxFindings {
		return model.AndroidAssessment{}, fmt.Errorf("retraction count exceeds limit")
	}
	validatedRetractions := make([]model.AndroidRetraction, 0, len(a.Retractions))
	seenRetractions := map[string]bool{}
	for _, r := range a.Retractions {
		if checker == nil || !nonempty(r.FindingID) || !nonempty(r.Reason) || !validText(r.FindingID, r.Reason) || len(r.Evidence) == 0 || len(r.Evidence) > MaxEvidence || seenRetractions[r.FindingID] {
			return model.AndroidAssessment{}, fmt.Errorf("invalid retraction: finding ID, reason and source counterevidence required")
		}
		for _, e := range r.Evidence {
			if err := validateEvidence(e, checker); err != nil {
				return model.AndroidAssessment{}, err
			}
		}
		r.Evidence = append([]model.AndroidEvidence(nil), r.Evidence...)
		validatedRetractions = append(validatedRetractions, r)
		seenRetractions[r.FindingID] = true
	}
	a.Retractions = validatedRetractions
	switch a.Disposition {
	case "not_applicable", "no_issue", "incomplete":
		if len(a.Findings) != 0 {
			return model.AndroidAssessment{}, fmt.Errorf("%s cannot include findings", a.Disposition)
		}
		return a, nil
	case "findings":
		if len(a.Findings) == 0 || len(a.Findings) > MaxFindings {
			return model.AndroidAssessment{}, fmt.Errorf("findings count outside allowed range")
		}
	default:
		return model.AndroidAssessment{}, fmt.Errorf("invalid disposition")
	}
	if checker == nil {
		return model.AndroidAssessment{}, fmt.Errorf("evidence checker required")
	}
	result := a
	result.Findings = make([]model.AndroidFinding, 0, len(a.Findings))
	for _, f := range a.Findings {
		checked, err := validateFinding(c, scope, a.Domain, f, checker)
		if err != nil {
			return model.AndroidAssessment{}, err
		}
		result.Findings = append(result.Findings, checked)
	}
	return result, nil
}

func validateFinding(c Catalog, scope model.AndroidScope, domain model.AndroidDomain, f model.AndroidFinding, checker EvidenceChecker) (model.AndroidFinding, error) {
	p, ok := c.pattern(f.PatternID)
	if !ok || p.Domain != domain || f.Domain != string(domain) {
		return model.AndroidFinding{}, fmt.Errorf("unknown or mismatched pattern/domain")
	}
	if f.Status != "confirmed_defect" && f.Status != "pending_risk" {
		return model.AndroidFinding{}, fmt.Errorf("invalid finding status")
	}
	if !nonempty(f.Title) || !nonempty(f.Trigger) || !nonempty(f.Impact) || !nonempty(f.ExistingCode) {
		return model.AndroidFinding{}, fmt.Errorf("concrete title, trigger, impact and anchor required")
	}
	if !validText(f.Title, f.Trigger, f.Expected, f.Actual, f.Impact, f.RuleBasis, f.Countercheck, f.NextCheck, f.ExistingCode) {
		return model.AndroidFinding{}, fmt.Errorf("finding text exceeds limit")
	}
	switch f.Severity {
	case "critical", "high", "medium", "low":
	default:
		return model.AndroidFinding{}, fmt.Errorf("invalid severity")
	}
	t, err := scopeTarget(scope, f.Path)
	if err != nil {
		return model.AndroidFinding{}, err
	}
	if strings.EqualFold(t.Status, "deleted") {
		return model.AndroidFinding{}, fmt.Errorf("deleted-only target cannot anchor finding")
	}
	if err := checker.CheckAnchor(t, f.ExistingCode); err != nil {
		return model.AndroidFinding{}, fmt.Errorf("invalid changed-code anchor: %w", err)
	}
	if len(f.Evidence) > MaxEvidence || len(f.MissingEvidence) > MaxEvidence || len(f.RelatedPatterns) > MaxEvidence {
		return model.AndroidFinding{}, fmt.Errorf("evidence or related pattern count exceeds limit")
	}
	for _, e := range f.Evidence {
		if err := validateEvidence(e, checker); err != nil {
			return model.AndroidFinding{}, err
		}
	}
	for _, id := range f.RelatedPatterns {
		if _, ok := c.pattern(id); !ok || id == f.PatternID {
			return model.AndroidFinding{}, fmt.Errorf("invalid related pattern")
		}
	}
	for _, m := range f.MissingEvidence {
		if !nonempty(m) || !validText(m) {
			return model.AndroidFinding{}, fmt.Errorf("invalid missing evidence")
		}
	}
	f.Evidence = append([]model.AndroidEvidence(nil), f.Evidence...)
	f.MissingEvidence = append([]string{}, f.MissingEvidence...)
	f.RelatedPatterns = append([]string(nil), f.RelatedPatterns...)
	if f.Status == "confirmed_defect" {
		gaps := []struct{ value, label string }{{f.Expected, "expected behavior"}, {f.Actual, "actual execution path"}, {f.RuleBasis, "rule basis"}, {f.Countercheck, "counterexample investigation"}}
		for _, g := range gaps {
			if !nonempty(g.value) {
				f.MissingEvidence = append(f.MissingEvidence, g.label)
			}
		}
		if len(f.Evidence) == 0 {
			f.MissingEvidence = append(f.MissingEvidence, "source references")
		}
		if len(f.MissingEvidence) > 0 {
			f.Status = "pending_risk"
			if !nonempty(f.NextCheck) {
				f.NextCheck = "Investigate missing evidence: " + strings.Join(f.MissingEvidence, ", ")
			}
		}
	}
	if f.Status == "pending_risk" && (len(f.MissingEvidence) == 0 || len(f.MissingEvidence) > MaxEvidence || !nonempty(f.NextCheck) || !validText(f.NextCheck)) {
		return model.AndroidFinding{}, fmt.Errorf("pending risk requires missing evidence and a next check")
	}
	f.ID = FindingID(f)
	return f, nil
}

func validateEvidence(e model.AndroidEvidence, checker EvidenceChecker) error {
	if !safePath(e.Path) || (e.Side != "old" && e.Side != "new") || !nonempty(e.Explanation) || !validText(e.Explanation) || len(e.Snippet) > MaxSnippetBytes || (!nonempty(e.Snippet) && e.StartLine < 1) || e.StartLine < 0 || e.EndLine < 0 || (e.EndLine > 0 && e.EndLine < e.StartLine) {
		return fmt.Errorf("invalid evidence reference")
	}
	if err := checker.CheckEvidence(e); err != nil {
		return fmt.Errorf("invalid evidence: %w", err)
	}
	return nil
}
