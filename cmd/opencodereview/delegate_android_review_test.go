// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func androidPreviewForTest(t *testing.T, opts delegateOptions) delegateAndroidPreview {
	t.Helper()
	var p delegatePreviewJSON
	out := captureDelegateStdout(t, func() {
		if err := executeDelegatePreview(opts); err != nil {
			t.Fatal(err)
		}
	})
	if err := json.Unmarshal(out, &p); err != nil {
		t.Fatal(err, string(out))
	}
	if p.AndroidReview == nil {
		t.Fatal("missing Android preview")
	}
	return *p.AndroidReview
}

func androidEnvelope(p delegateAndroidPreview) model.AndroidDelegatedResult {
	r := model.AndroidDelegatedResult{SchemaVersion: 1, CatalogVersion: p.CatalogVersion, InputFingerprint: p.InputFingerprint}
	for _, scope := range p.Units {
		r.Units = append(r.Units, model.AndroidUnitResult{Scope: scope, Completed: true})
		for _, d := range []model.AndroidDomain{model.DomainLifecycle, model.DomainStateConsistency, model.DomainDataLoss} {
			r.Assessments = append(r.Assessments, model.AndroidAssessment{UnitID: scope.UnitID, Domain: d, Disposition: "no_issue", Rationale: "Inspected relevant paths"})
		}
	}
	return r
}

func validateAndroidForTest(t *testing.T, opts delegateOptions, r model.AndroidDelegatedResult) (delegateAndroidResult, error) {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	var result delegateAndroidResult
	var runErr error
	out := captureDelegateStdout(t, func() { runErr = executeDelegateAndroidValidate(opts, path) })
	if len(out) > 0 {
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatal(err, string(out))
		}
	}
	return result, runErr
}

func TestDelegateAndroidValidation(t *testing.T) {
	home := freshOCRHome(t)
	dir := initTestGitRepo(t)
	writeRulesCheckTestFile(t, dir, "Editor.kt", "class Editor { fun close() = clear() }\n")
	opts := delegateOptions{repoDir: dir, format: "json", androidReview: true}
	p := androidPreviewForTest(t, opts)
	if len(p.Units) != 1 || p.Units[0].Targets[0].Path != "Editor.kt" {
		t.Fatalf("scope: %+v", p)
	}
	r := androidEnvelope(p)
	got, err := validateAndroidForTest(t, opts, r)
	if err != nil || got.AndroidReview.Status != "complete" || got.AndroidReview.Counts.CompletedDomains != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	r.Assessments = r.Assessments[:2]
	got, err = validateAndroidForTest(t, opts, r)
	if err == nil || got.AndroidReview.Status != "partial" || got.AndroidReview.Counts.CompletedDomains != 0 {
		t.Fatalf("missing domain: %+v %v", got, err)
	}
	r = androidEnvelope(p)
	r.Assessments = append(r.Assessments, r.Assessments[0])
	if _, err := validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("duplicate domain accepted")
	}
	r = androidEnvelope(p)
	r.Units[0].Scope.Targets[0].Status = "deleted"
	if _, err := validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("invalid scope accepted")
	}
	assertNoSessionStore(t, home)
}

func TestDelegateAndroidInputDrift(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	writeRulesCheckTestFile(t, dir, "Editor.kt", "class Editor { val a = 1 }\n")
	opts := delegateOptions{repoDir: dir, format: "json", androidReview: true}
	p := androidPreviewForTest(t, opts)
	writeRulesCheckTestFile(t, dir, "Editor.kt", "class Editor { val a = 2 }\n")
	if _, err := validateAndroidForTest(t, opts, androidEnvelope(p)); err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("drift: %v", err)
	}
	gitCommitFile(t, dir, "Editor.kt", "class Editor { val a = 2 }\n", "editor")
	opts.commit = "HEAD"
	p = androidPreviewForTest(t, opts)
	gitCommitFile(t, dir, "Editor.kt", "class Editor { val a = 3 }\n", "move")
	if _, err := validateAndroidForTest(t, opts, androidEnvelope(p)); err == nil {
		t.Fatal("moving HEAD accepted")
	}
	opts.commit = p.ResolvedHead
	if got, err := validateAndroidForTest(t, opts, androidEnvelope(p)); err != nil || got.AndroidReview.Status != "complete" {
		t.Fatalf("pinned: %+v %v", got, err)
	}
}

func TestDelegateAndroidOptIn(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	writeRulesCheckTestFile(t, dir, "Editor.kt", "class Editor {}\n")
	opts := delegateOptions{repoDir: dir, format: "json"}
	generic := captureDelegateStdout(t, func() {
		if err := executeDelegatePreview(opts); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Contains(string(generic), "android_review") {
		t.Fatal("opt-out preview changed")
	}
	original := captureDelegateStdout(t, func() {
		if err := executeDelegateRule(opts, []string{"Editor.kt"}); err != nil {
			t.Fatal(err)
		}
	})
	opts.androidReview = true
	raw := captureDelegateStdout(t, func() {
		if err := executeDelegateRule(opts, []string{"Editor.kt"}); err != nil {
			t.Fatal(err)
		}
	})
	var a, b delegateRulesJSON
	if err := json.Unmarshal(original, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if a.AndroidReview != nil || b.AndroidReview == nil || digestJSON(a.Groups) != digestJSON(b.Groups) || !strings.Contains(b.AndroidReview.Guidance, "LC-01") {
		t.Fatalf("rules changed: %+v", b)
	}
	opts.format = "text"
	for _, run := range []func() error{func() error { return executeDelegatePreview(opts) }, func() error { return executeDelegateRule(opts, []string{"Editor.kt"}) }} {
		raw := captureDelegateStdout(t, func() {
			if err := run(); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(string(raw), "## Android review") {
			t.Fatal("missing text appendix")
		}
	}
}

func TestDelegateAndroidFindingValidation(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	line := "class Editor { fun callback() = render() }"
	writeRulesCheckTestFile(t, dir, "Editor.kt", line+"\n")
	opts := delegateOptions{repoDir: dir, format: "json", androidReview: true}
	r := androidEnvelope(androidPreviewForTest(t, opts))
	a := &r.Assessments[0]
	a.Disposition = "findings"
	f := model.AndroidFinding{PatternID: "LC-01", Domain: "lifecycle", Status: "confirmed_defect", Path: "Editor.kt", ExistingCode: line, Title: "Callback after destruction", Trigger: "owner destroyed before callback", Impact: "stale UI", Expected: "skip callback", Actual: "render invoked", RuleBasis: "owner validity", Countercheck: "no cancellation shown", Severity: "high", Evidence: []model.AndroidEvidence{{Path: "Editor.kt", Side: "new", Snippet: line, StartLine: 1, EndLine: 1, Explanation: "callback"}}}
	a.Findings = []model.AndroidFinding{f}
	got, err := validateAndroidForTest(t, opts, r)
	if err != nil || len(got.Comments) != 1 || got.AndroidReview.Counts.ConfirmedDefects != 1 || got.Comments[0].StartLine != 1 {
		t.Fatalf("confirmed %+v %v", got, err)
	}
	a.Findings[0].Countercheck = ""
	got, err = validateAndroidForTest(t, opts, r)
	if err != nil || len(got.Comments) != 0 || got.AndroidReview.Counts.PendingRisks != 1 {
		t.Fatalf("pending %+v %v", got, err)
	}
	a.Findings[0] = f
	a.Findings[0].ExistingCode = "fake"
	if _, err = validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("forged anchor accepted")
	}
	a.Findings[0] = f
	a.Findings[0].Evidence[0].Snippet = "fake"
	if _, err = validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("forged source accepted")
	}
	a.Findings[0].Evidence[0].Snippet = line
	a.Findings[0].PatternID = "ST-01"
	if _, err = validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("wrong pattern accepted")
	}
	a.Findings[0] = f
	a.Domain = "unknown"
	if _, err = validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("unknown domain accepted")
	}
}

func TestDelegateAndroidExclusionsAndLimits(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	writeRulesCheckTestFile(t, dir, ".env", "SECRET=example\n")
	writeRulesCheckTestFile(t, dir, "Editor.kt", "class Editor {}\n")
	opts := delegateOptions{repoDir: dir, format: "json", androidReview: true, excludes: "Editor.kt"}
	p := androidPreviewForTest(t, opts)
	if len(p.Units) != 0 {
		t.Fatalf("excluded scope %+v", p)
	}
	got, err := validateAndroidForTest(t, opts, androidEnvelope(p))
	if err != nil || got.AndroidReview.Status != "complete" || got.AndroidReview.Counts.TotalDomains != 0 || !slices.Contains(got.AndroidReview.Limitations, "no_files") {
		t.Fatalf("no files %+v %v", got, err)
	}
	path := filepath.Join(t.TempDir(), "huge.json")
	if err := os.WriteFile(path, make([]byte, 4*1024*1024+1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := executeDelegateAndroidValidate(opts, path); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("size limit %v", err)
	}
	opts.androidReview = false
	if err := executeDelegateAndroidValidate(opts, path); err == nil {
		t.Fatal("missing opt-in accepted")
	}
}

func TestDelegateAndroidDeletedRecreatedPath(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	gitCommitFile(t, dir, "Editor.kt", "class OldEditor {}\n", "old")
	gitIn(t, dir, "rm", "Editor.kt")
	writeRulesCheckTestFile(t, dir, "Editor.kt", "class NewEditor {}\n")
	opts := delegateOptions{repoDir: dir, format: "json", androidReview: true}
	p := androidPreviewForTest(t, opts)
	if len(p.Units) != 1 || p.Units[0].Targets[0] != (model.AndroidTarget{Path: "Editor.kt", Status: "added"}) {
		t.Fatalf("scope %+v", p)
	}
	got, err := validateAndroidForTest(t, opts, androidEnvelope(p))
	if err != nil || got.AndroidReview.Counts.TotalDomains != 3 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestDelegateAndroidRangeDrift(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	gitCommitFile(t, dir, "Editor.kt", "class Editor { val x = 1 }\n", "base")
	gitCommitFile(t, dir, "Editor.kt", "class Editor { val x = 2 }\n", "head")
	opts := delegateOptions{repoDir: dir, from: "HEAD~1", to: "HEAD", format: "json", androidReview: true}
	p := androidPreviewForTest(t, opts)
	r := androidEnvelope(p)
	gitIn(t, dir, "commit", "--allow-empty", "-m", "move head")
	if _, err := validateAndroidForTest(t, opts, r); err == nil {
		t.Fatal("moving range accepted")
	}
	opts.from, opts.to = p.ResolvedBase, p.ResolvedHead
	if got, err := validateAndroidForTest(t, opts, r); err != nil || got.AndroidReview.Status != "complete" {
		t.Fatalf("pinned range %+v %v", got, err)
	}
	r.Units = nil
	r.Assessments = nil
	if got, err := validateAndroidForTest(t, opts, r); err == nil || got.AndroidReview.Status != "partial" {
		t.Fatalf("missing scope %+v %v", got, err)
	}
}

func TestDelegateAndroidEvidenceExclusion(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	line := "class Editor { fun callback() = render() }"
	gitCommitFile(t, dir, ".env", "SECRET=example\n", "secret fixture")
	gitCommitFile(t, dir, "Hidden.kt", "class Hidden {}\n", "excluded fixture")
	writeRulesCheckTestFile(t, dir, "Editor.kt", line+"\n")
	opts := delegateOptions{repoDir: dir, format: "json", androidReview: true, excludes: "Hidden.kt"}
	r := androidEnvelope(androidPreviewForTest(t, opts))
	a := &r.Assessments[0]
	a.Disposition = "findings"
	f := model.AndroidFinding{PatternID: "LC-01", Domain: "lifecycle", Status: "pending_risk", Path: "Editor.kt", ExistingCode: line, Title: "Callback risk", Trigger: "owner destroyed", Impact: "stale UI", Severity: "high", MissingEvidence: []string{"cancellation"}, NextCheck: "inspect owner"}
	for _, path := range []string{".env", "Hidden.kt", ".git/config"} {
		f.Evidence = []model.AndroidEvidence{{Path: path, Side: "new", StartLine: 1, Explanation: "context"}}
		a.Findings = []model.AndroidFinding{f}
		if _, err := validateAndroidForTest(t, opts, r); err == nil {
			t.Fatalf("excluded path accepted: %s", path)
		}
	}
	if err := os.Symlink(filepath.Join(dir, ".env"), filepath.Join(dir, "Alias.kt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	r = androidEnvelope(androidPreviewForTest(t, opts))
	for i := range r.Assessments {
		scope := r.Assessments[i].UnitID
		if scope != digestJSON(model.AndroidTarget{Path: "Editor.kt", Status: "added"}) || r.Assessments[i].Domain != model.DomainLifecycle {
			continue
		}
		r.Assessments[i].Disposition = "findings"
		f.Evidence = []model.AndroidEvidence{{Path: "Alias.kt", Side: "new", StartLine: 1, Explanation: "context"}}
		r.Assessments[i].Findings = []model.AndroidFinding{f}
		if _, err := validateAndroidForTest(t, opts, r); err == nil {
			t.Fatal("symlink alias accepted")
		}
		return
	}
	t.Fatal("editor scope missing")
}
