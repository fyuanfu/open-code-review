// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestStoreLifecycle(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(catalog)
	scope := fixtureScope()
	if err := s.RegisterScope(scope); err != nil {
		t.Fatal(err)
	}
	pending := fixtureAssessment()
	pending.Findings[0].Status = "pending_risk"
	pending.Findings[0].MissingEvidence = []string{"Unknown recovery state"}
	pending.Findings[0].NextCheck = "Read recovery path"
	comments, err := s.Submit(scope, pending, fixtureChecker{})
	if err != nil || len(comments) != 0 {
		t.Fatalf("pending flowed into comments: %v %v", comments, err)
	}
	comments, err = s.Submit(scope, fixtureAssessment(), fixtureChecker{})
	if err != nil || len(comments) != 1 {
		t.Fatalf("upgrade not accepted exactly once: %v %v", comments, err)
	}
	dup, err := s.Submit(scope, fixtureAssessment(), fixtureChecker{})
	if err != nil || len(dup) != 0 {
		t.Fatalf("duplicate: %v %v", dup, err)
	}
	s.MarkUnitCompleted("notes", true, "")
	if _, r := s.Report(comments, nil); r.Status != "partial" || r.Counts.PendingRisks != 1 || r.Counts.ConfirmedDefects != 0 {
		t.Fatalf("line zero not downgraded: %+v", r)
	}
	comments[0].StartLine = 12
	comments[0].EndLine = 12
	if _, r := s.Report(comments, nil); r.Counts.ConfirmedDefects != 1 || r.Counts.PendingRisks != 0 || r.Counts.TotalDomains != 3 || r.Counts.CompletedDomains != 1 {
		t.Fatalf("incorrect counts: %+v", r)
	}
	if _, r := s.Report(nil, nil); r.Counts.FilteredOut != 1 {
		t.Fatalf("removed finding not reported: %+v", r)
	}
	for _, domain := range []model.AndroidDomain{model.DomainLifecycle, model.DomainStateConsistency} {
		if _, err := s.Submit(scope, model.AndroidAssessment{UnitID: "notes", Domain: domain, Disposition: "no_issue", Rationale: "Reviewed other state paths"}, fixtureChecker{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, r := s.Report(comments, nil); r.Status != "complete" || r.Counts.CompletedDomains != 3 {
		t.Fatalf("coverage did not complete: %+v", r)
	}
}

func TestStoreIsolationAndDeterminism(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(c)
	scope := fixtureScope()
	if err := s.RegisterScope(scope); err != nil {
		t.Fatal(err)
	}
	a := fixtureAssessment()
	a.Findings = append(a.Findings, fixtureAssessment().Findings[0])
	a.Findings[1].Trigger = "Disk full during retry"
	comments, err := s.Submit(scope, a, fixtureChecker{})
	if err != nil || len(comments) != 2 || comments[0].Android.ID == comments[1].Android.ID {
		t.Fatalf("distinct triggers must not merge: %v %v", comments, err)
	}
	for i := range comments {
		comments[i].StartLine = 1
		comments[i].EndLine = 1
	}
	invalid := fixtureAssessment()
	invalid.Findings[0].ExistingCode = "forged"
	if _, err := s.Submit(scope, invalid, fixtureChecker{}); err == nil {
		t.Fatal("invalid submission accepted")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("scope-%d", i)
			scope := model.AndroidScope{UnitID: id, Targets: []model.AndroidTarget{{Path: fmt.Sprintf("File%d.kt", i), Status: "MODIFIED"}}}
			if err := s.RegisterScope(scope); err != nil {
				t.Error(err)
				return
			}
			_, err := s.Submit(scope, model.AndroidAssessment{UnitID: id, Domain: model.DomainLifecycle, Disposition: "no_issue", Rationale: "Ownership inspected"}, fixtureChecker{})
			if err != nil {
				t.Error(err)
			}
			s.MarkUnitCompleted(id, true, "")
		}(i)
	}
	wg.Wait()
	_, first := s.Report(comments, nil)
	_, second := s.Report(comments, nil)
	if !reflect.DeepEqual(first, second) || first.Counts.ConfirmedDefects != 2 || first.Counts.TotalDomains != 27 {
		t.Fatalf("report unstable or lost evidence: %+v", first)
	}
	first.Units[0].Scope.Targets[0].Path = "mutated"
	comments[0].Android.Evidence[0].Explanation = "mutated"
	passed, third := s.Report(comments, nil)
	if !reflect.DeepEqual(second, third) || passed[0].Android.Evidence[0].Explanation == "mutated" {
		t.Fatal("external mutation corrupted store")
	}
}

func TestStoreExplicitRetraction(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	scope := fixtureScope()
	s := NewStore(c)
	if err := s.RegisterScope(scope); err != nil {
		t.Fatal(err)
	}
	comments, err := s.Submit(scope, fixtureAssessment(), fixtureChecker{})
	if err != nil || len(comments) != 1 {
		t.Fatalf("%v %v", comments, err)
	}
	comments[0].StartLine, comments[0].EndLine = 1, 1
	a := model.AndroidAssessment{UnitID: scope.UnitID, Domain: model.DomainDataLoss, Disposition: "no_issue", Rationale: "Recovery preserves the draft"}
	if _, err := s.Submit(scope, a, fixtureChecker{}); err == nil {
		t.Fatal("silent withdrawal accepted")
	}
	a.Retractions = []model.AndroidRetraction{{FindingID: comments[0].Android.ID, Reason: "Recovery preserves an independent draft", Evidence: []model.AndroidEvidence{{Path: "app/Repository.kt", Side: "new", Snippet: "backup()", Explanation: "draft recovery"}}}}
	a.Retractions[0].Evidence[0].Snippet = "forged"
	if _, err := s.Submit(scope, a, fixtureChecker{}); err == nil {
		t.Fatal("forged counterevidence accepted")
	}
	a.Retractions[0].Evidence[0].Snippet = "backup()"
	if _, err := s.Submit(scope, a, fixtureChecker{}); err != nil {
		t.Fatal(err)
	}
	passed, r := s.Report(comments, nil)
	if len(passed) != 0 || r.Counts.ConfirmedDefects != 0 || len(r.Retractions) != 1 || r.Retractions[0].FindingID != comments[0].Android.ID {
		t.Fatalf("%+v %+v", passed, r)
	}
}
