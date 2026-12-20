// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestAndroidNativeOutputContract(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "Note.kt", "fun save() {\n    keep()\n}\n", "base")
	gitCommitFile(t, repo, "Note.kt", "fun save() {\n    clear()\n}\n", "change")
	startFakeLLM(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		var contents []map[string]any
		if !strings.Contains(string(raw), "\"submit_android_assessment\"") {
			contents = []map[string]any{{"type": "text", "text": "investigate save"}}
		} else if strings.Contains(string(raw), "\"tool_result\"") {
			contents = []map[string]any{{"type": "tool_use", "id": "done", "name": "task_done", "input": map[string]string{"state": "DONE"}}}
		} else {
			finding := model.AndroidFinding{PatternID: "DL-01", Domain: "data_loss", Status: "confirmed_defect", Path: "Note.kt", ExistingCode: "clear()", Title: "Draft lost", Trigger: "save failure", Expected: "draft retained", Actual: "cleared", Impact: "lost draft", RuleBasis: "recovery contract", Countercheck: "no durable copy", Severity: "high", Evidence: []model.AndroidEvidence{{Path: "Note.kt", Side: "new", Snippet: "clear()", Explanation: "clear called"}}}
			for i, dom := range []model.AndroidDomain{model.DomainLifecycle, model.DomainStateConsistency, model.DomainDataLoss} {
				a := model.AndroidAssessment{Domain: dom, Disposition: "no_issue", Rationale: "reviewed"}
				if dom == model.DomainDataLoss {
					a.Disposition = "findings"
					a.Findings = []model.AndroidFinding{finding}
				}
				// Model supplies no scope; the runner binds the real group.
				b, _ := json.Marshal(a)
				var input map[string]any
				_ = json.Unmarshal(b, &input)
				delete(input, "unit_id")
				contents = append(contents, map[string]any{"type": "tool_use", "id": string(rune('a' + i)), "name": "submit_android_assessment", "input": input})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fake", "type": "message", "role": "assistant", "model": "claude-test", "content": contents, "stop_reason": "tool_use", "usage": map[string]int{"input_tokens": 20, "output_tokens": 10}})
	}))
	output, stderr, err := runReviewCapturingBoth(t, repo, "json", "--android-review", "--effort", "low", "--no-filter", "--concurrency", "1")
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, stderr, output)
	}
	var got jsonOutput
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatal(err)
	}
	if got.AndroidReview == nil || got.AndroidReview.Status != "complete" || got.AndroidReview.Counts.CompletedDomains != 3 || got.AndroidReview.Counts.ConfirmedDefects != 1 || len(got.Comments) != 1 || got.Comments[0].StartLine != 2 {
		t.Fatalf("%s", output)
	}
	if got.SessionID != "" {
		_, _, err = runReviewCapturingBoth(t, repo, "json", "--resume", got.SessionID)
		if err == nil || !strings.Contains(err.Error(), "Android review sessions cannot be resumed") {
			t.Fatalf("resume: %v", err)
		}
	}
}

func TestAndroidNativePartialOutput(t *testing.T) {
	repo := retryTestRepo(t)
	startFakeLLM(t, newFakeLLM())
	outputPath := filepath.Join(t.TempDir(), "partial.json")
	_, _, err := runReviewCapturingBoth(t, repo, "json", "--android-review", "--no-filter", "--effort", "low", "--max-tokens-budget", "1", "--output", outputPath)
	if err == nil {
		t.Fatal("partial review returned success")
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var got jsonOutput
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.AndroidReview == nil || got.AndroidReview.Status != "partial" || got.AndroidReview.Counts.TotalDomains == 0 {
		t.Fatalf("%s", data)
	}
}

func TestAndroidEvidenceSealedSides(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "Note.kt", "fun note() { old() }\n", "base")
	file := filepath.Join(repo, "Note.kt")
	if err := os.WriteFile(file, []byte("fun note() { captured() }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cc, err := loadCommonContext(repo, "", "", 0, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	setup, err := prepareReviewCodeTools(t.Context(), cc, reviewOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer setup.snapshot.Close()
	if err := os.WriteFile(file, []byte("fun note() { later() }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ side, want string }{{"old", "old()"}, {"new", "captured()"}} {
		raw, err := setup.access.ReadEvidence(t.Context(), tc.side, "Note.kt")
		if err != nil || !strings.Contains(raw, tc.want) || strings.Contains(raw, "later()") {
			t.Fatalf("%s: %q %v", tc.side, raw, err)
		}
	}
}

func TestAndroidTextPendingAndIncomplete(t *testing.T) {
	report := &model.AndroidReviewReport{Enabled: true, Status: "partial", CatalogVersion: "android-risk-v1", Counts: model.AndroidCounts{PendingRisks: 1, TotalDomains: 3, CompletedDomains: 1}, PendingRisks: []model.AndroidFinding{{PatternID: "DL-01", Title: "Pending draft risk", Path: "Note.kt", Trigger: "Save failure", Impact: "Draft may be lost", MissingEvidence: []string{"recovery policy"}, NextCheck: "Inspect recovery policy"}}}
	var out bytes.Buffer
	outputTextWithWarnings(nil, nil, nil, &out, report)
	outputAndroidText(&out, report)
	for _, want := range []string{"Pending draft risk", "Domain coverage: 1/3", "Inspect recovery policy", "Android risk review"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q missing: %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Looks good to me") {
		t.Fatal("misleading clean verdict")
	}
}
