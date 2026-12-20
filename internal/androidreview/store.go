// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/alibaba/open-code-review/internal/model"
)

type unit struct {
	scope       model.AndroidScope
	assessments map[model.AndroidDomain]model.AndroidAssessment
	findings    map[string]model.AndroidFinding
	retractions map[string]model.AndroidRetraction
	completed   bool
	reason      string
}

type Store struct {
	mu      sync.Mutex
	catalog Catalog
	units   map[string]*unit
}

func NewStore(c Catalog) *Store {
	c.Patterns = slices.Clone(c.Patterns)
	return &Store{catalog: c, units: make(map[string]*unit)}
}

func cloneFinding(f model.AndroidFinding) model.AndroidFinding {
	f.Evidence = slices.Clone(f.Evidence)
	f.MissingEvidence = slices.Clone(f.MissingEvidence)
	f.RelatedPatterns = slices.Clone(f.RelatedPatterns)
	return f
}

func sameScope(a, b model.AndroidScope) bool {
	if a.UnitID != b.UnitID || len(a.Targets) != len(b.Targets) {
		return false
	}
	counts := map[model.AndroidTarget]int{}
	for _, t := range a.Targets {
		counts[t]++
	}
	for _, t := range b.Targets {
		counts[t]--
		if counts[t] < 0 {
			return false
		}
	}
	return true
}

func (s *Store) RegisterScope(scope model.AndroidScope) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !nonempty(scope.UnitID) || len(scope.Targets) == 0 {
		return fmt.Errorf("unit ID and targets required")
	}
	seen := map[model.AndroidTarget]bool{}
	for _, t := range scope.Targets {
		if !safePath(t.Path) || !nonempty(t.Status) || seen[t] {
			return fmt.Errorf("invalid or repeated target")
		}
		seen[t] = true
	}
	if existing := s.units[scope.UnitID]; existing != nil {
		if sameScope(existing.scope, scope) {
			return nil
		}
		return fmt.Errorf("unit already registered with different targets")
	}
	for _, existing := range s.units {
		for _, target := range existing.scope.Targets {
			if seen[target] {
				return fmt.Errorf("target already belongs to another unit")
			}
		}
	}
	scope.Targets = slices.Clone(scope.Targets)
	s.units[scope.UnitID] = &unit{scope: scope, assessments: make(map[model.AndroidDomain]model.AndroidAssessment), findings: make(map[string]model.AndroidFinding), retractions: make(map[string]model.AndroidRetraction)}
	return nil
}

func (s *Store) Submit(scope model.AndroidScope, a model.AndroidAssessment, checker EvidenceChecker) ([]model.LlmComment, error) {
	checked, err := ValidateAssessment(s.catalog, scope, a, checker)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.units[scope.UnitID]
	if u == nil || !sameScope(u.scope, scope) {
		return nil, fmt.Errorf("assessment does not match registered unit")
	}
	retracting := make(map[string]bool)
	for _, r := range checked.Retractions {
		f, ok := u.findings[r.FindingID]
		if !ok || f.Domain != string(checked.Domain) {
			return nil, fmt.Errorf("retraction must refer to an active finding in this domain")
		}
		retracting[r.FindingID] = true
	}
	for _, f := range checked.Findings {
		if retracting[f.ID] {
			return nil, fmt.Errorf("cannot submit and retract the same finding")
		}
		if _, ok := u.retractions[f.ID]; ok {
			return nil, fmt.Errorf("retracted finding cannot be silently reinstated")
		}
	}
	if checked.Disposition != "findings" {
		for id, f := range u.findings {
			if f.Domain == string(checked.Domain) && !retracting[id] {
				return nil, fmt.Errorf("an assessment cannot silently withdraw earlier findings")
			}
		}
	}
	for _, r := range checked.Retractions {
		delete(u.findings, r.FindingID)
		u.retractions[r.FindingID] = r
	}

	var newConfirmed []model.LlmComment
	for _, f := range checked.Findings {
		old, exists := u.findings[f.ID]
		if exists && old.Status == "confirmed_defect" {
			continue
		}
		u.findings[f.ID] = f
		if f.Status == "confirmed_defect" {
			copy := cloneFinding(f)
			content := fmt.Sprintf("%s (%s). Trigger: %s. Expected: %s. Actual: %s. Impact: %s. Basis: %s. Countercheck: %s", f.Title, f.PatternID, f.Trigger, f.Expected, f.Actual, f.Impact, f.RuleBasis, f.Countercheck)
			newConfirmed = append(newConfirmed, model.LlmComment{Path: f.Path, Content: content, ExistingCode: f.ExistingCode, Category: "bug", Severity: f.Severity, Android: &copy})
		}
	}
	checked.Findings = nil
	checked.Retractions = nil
	u.assessments[checked.Domain] = checked
	return newConfirmed, nil
}

func (s *Store) MarkUnitCompleted(unitID string, completed bool, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.units[unitID]; u != nil {
		u.completed = completed
		u.reason = reason
	}
}

func (s *Store) Report(surviving []model.LlmComment, limitations []string) ([]model.LlmComment, model.AndroidReviewReport) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := model.AndroidReviewReport{Version: 1, Enabled: true, Status: "complete", CatalogVersion: s.catalog.Version, Units: []model.AndroidUnitResult{}, PendingRisks: []model.AndroidFinding{}, Limitations: append([]string{}, limitations...)}
	confirmed := make(map[string]model.AndroidFinding)
	retracted := make(map[string]bool)
	for _, u := range s.units {
		for id, r0 := range u.retractions {
			retracted[id] = true
			r0.Evidence = slices.Clone(r0.Evidence)
			r.Retractions = append(r.Retractions, r0)
		}
		for id, f := range u.findings {
			if f.Status == "confirmed_defect" {
				confirmed[id] = f
			}
		}
	}
	byID := make(map[string]model.LlmComment)
	passed := make([]model.LlmComment, 0, len(surviving))
	for _, cm := range surviving {
		if cm.Android == nil {
			passed = append(passed, cm)
			continue
		}
		f, ok := confirmed[cm.Android.ID]
		if !ok {
			if retracted[cm.Android.ID] {
				continue
			}
			r.Limitations = append(r.Limitations, "unregistered Android finding omitted")
			continue
		}
		if previous, exists := byID[f.ID]; exists && previous.StartLine > 0 && previous.EndLine >= previous.StartLine && previous.Path == f.Path {
			continue
		}
		byID[f.ID] = cm
		if cm.StartLine <= 0 || cm.EndLine < cm.StartLine || cm.Path != f.Path {
			continue
		}
		f = cloneFinding(f)
		cm.Android = &f
		passed = append(passed, cm)
	}
	keys := make([]string, 0, len(s.units))
	for k := range s.units {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	seen := map[string]bool{}
	for _, k := range keys {
		u := s.units[k]
		scope := u.scope
		scope.Targets = slices.Clone(scope.Targets)
		ur := model.AndroidUnitResult{Scope: scope, Completed: u.completed, Reason: u.reason, Domains: []model.AndroidDomainResult{}}
		for _, domain := range domains() {
			r.Counts.TotalDomains++
			a, ok := u.assessments[domain]
			d := model.AndroidDomainResult{Domain: domain, Disposition: "incomplete", Rationale: "Assessment not submitted", FindingIDs: []string{}}
			if ok {
				d.Disposition = a.Disposition
				d.Rationale = a.Rationale
			}
			if u.completed && ok && a.Disposition != "incomplete" {
				r.Counts.CompletedDomains++
			} else {
				r.Status = "partial"
			}
			for id, f := range u.findings {
				if f.Domain == string(domain) {
					d.FindingIDs = append(d.FindingIDs, id)
				}
			}
			sort.Strings(d.FindingIDs)
			for _, id := range d.FindingIDs {
				if seen[id] {
					continue
				}
				seen[id] = true
				f := u.findings[id]
				switch f.Status {
				case "pending_risk":
					r.PendingRisks = append(r.PendingRisks, cloneFinding(f))
				case "confirmed_defect":
					cm, ok := byID[id]
					if !ok {
						r.Counts.FilteredOut++
						r.Limitations = append(r.Limitations, "finding "+id+" removed by comment pipeline")
						continue
					}
					if cm.StartLine <= 0 || cm.EndLine < cm.StartLine || cm.Path != f.Path {
						f.Status = "pending_risk"
						f.MissingEvidence = append(append([]string{}, f.MissingEvidence...), "resolved changed-code location")
						f.NextCheck = "Verify the exact location on the reviewed target"
						r.PendingRisks = append(r.PendingRisks, cloneFinding(f))
						continue
					}
					r.Counts.ConfirmedDefects++
				}
			}
			ur.Domains = append(ur.Domains, d)
		}
		r.Units = append(r.Units, ur)
	}
	if len(keys) == 0 {
		r.Limitations = append(r.Limitations, "no_files")
	}
	sort.Slice(r.PendingRisks, func(i, j int) bool { return r.PendingRisks[i].ID < r.PendingRisks[j].ID })
	sort.Slice(r.Retractions, func(i, j int) bool { return r.Retractions[i].FindingID < r.Retractions[j].FindingID })
	sort.Strings(r.Limitations)
	r.Counts.PendingRisks = len(r.PendingRisks)
	return passed, r
}

func (s *Store) MissingDomains(unitID string) []model.AndroidDomain {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.units[unitID]
	var missing []model.AndroidDomain
	for _, domain := range domains() {
		if u == nil {
			missing = append(missing, domain)
			continue
		}
		a, ok := u.assessments[domain]
		if !ok || a.Disposition == "incomplete" {
			missing = append(missing, domain)
		}
	}
	return missing
}
